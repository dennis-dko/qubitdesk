package service

import (
	"context"
	"regexp"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailFilterReferences are the tables a mail filter's choices name records in:
// a macro's, and the service levels a ticket can start under.
type MailFilterReferences struct {
	MacroReferences
	Levels repository.ServiceLevelRepository
}

// MailFilterApplicationService administers the mail filters and runs them on a
// message that arrives. Every choice is checked as a filter is saved - a record
// that is there and still offered, an account in use whose role may work on
// tickets - so that a filter which saves gives what it says. What was offered
// then and is not when a message arrives is left out by whoever opens the
// ticket, because a message is not to be lost to a filter gone stale.
type MailFilterApplicationService struct {
	filters repository.MailFilterRepository
	refs    MailFilterReferences
}

// NewMailFilterApplicationService reads the records a filter's choices name.
func NewMailFilterApplicationService(
	filters repository.MailFilterRepository,
	refs MailFilterReferences,
) *MailFilterApplicationService {
	return &MailFilterApplicationService{filters: filters, refs: refs}
}

// MailVerdict is what the filters make of a message: what they give it, and
// the names of those that took it, in the order they ran.
type MailVerdict struct {
	Set     model.MailFilterSet
	Matched []string
}

// mailHeaderName is the form of a header's name: printable characters without
// a colon, as RFC 5322 has it.
var mailHeaderName = regexp.MustCompile(`^[!-9;-~]+$`)

// List is every filter, in the order they run in.
func (s *MailFilterApplicationService) List(ctx context.Context) ([]*model.MailFilter, error) {
	filters, err := s.filters.List(ctx)
	if err != nil {
		return nil, err
	}

	model.SortMailFilters(filters)

	return filters, nil
}

func (s *MailFilterApplicationService) Get(ctx context.Context, id uint) (*model.MailFilter, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.filters.GetByID(ctx, id)
}

func (s *MailFilterApplicationService) Create(
	ctx context.Context,
	cmd command.MailFilterCommand,
) (*model.MailFilter, error) {
	var missing []string

	if cmd.Name == nil {
		missing = append(missing, "name")
	}

	if cmd.Conditions == nil {
		missing = append(missing, "conditions")
	}

	if len(missing) > 0 {
		return nil, apperror.InvalidFields(missing...)
	}

	filter := &model.MailFilter{Valid: true}
	if err := s.apply(ctx, filter, cmd); err != nil {
		return nil, err
	}

	return s.filters.Save(ctx, filter)
}

func (s *MailFilterApplicationService) Update(
	ctx context.Context,
	id uint,
	cmd command.MailFilterCommand,
) (*model.MailFilter, error) {
	filter, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.apply(ctx, filter, cmd); err != nil {
		return nil, err
	}

	return s.filters.Update(ctx, filter)
}

func (s *MailFilterApplicationService) Delete(ctx context.Context, id uint) error {
	if id == 0 {
		return apperror.InvalidFields("id")
	}

	return s.filters.Delete(ctx, id)
}

// ChoiceNames are the names of the contacts and organisations the filters
// choose, so that a filter says by itself whom it chooses; one that is gone has
// none, and is shown by its number.
func (s *MailFilterApplicationService) ChoiceNames(
	ctx context.Context,
	filters []*model.MailFilter,
) (contacts, organisations map[uint]string, err error) {
	contacts, organisations = map[uint]string{}, map[uint]string{}

	for _, filter := range filters {
		if id := filter.Set.ContactID; id != nil {
			if _, known := contacts[*id]; !known {
				contact, err := s.refs.Customers.Contacts.GetByID(ctx, *id)
				if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
					return nil, nil, err
				}

				contacts[*id] = ""
				if contact != nil {
					contacts[*id] = contact.Name
				}
			}
		}

		if id := filter.Set.OrganisationID; id != nil {
			if _, known := organisations[*id]; !known {
				organisation, err := s.refs.Customers.Organisations.GetByID(ctx, *id)
				if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
					return nil, nil, err
				}

				organisations[*id] = ""
				if organisation != nil {
					organisations[*id] = organisation.Name
				}
			}
		}
	}

	return contacts, organisations, nil
}

// Verdict runs the filters still offered on a message, in the order of their
// names: each whose conditions all hold lays its set over what the earlier
// ones gave, and one that stops after a match ends the run.
func (s *MailFilterApplicationService) Verdict(ctx context.Context, message *model.InboundMail) (MailVerdict, error) {
	filters, err := s.List(ctx)
	if err != nil {
		return MailVerdict{}, err
	}

	var verdict MailVerdict

	for _, filter := range filters {
		if !filter.Valid || !filter.Matches(message) {
			continue
		}

		verdict.Set = verdict.Set.Over(filter.Set)
		verdict.Matched = append(verdict.Matched, filter.Name)

		if filter.StopAfterMatch {
			break
		}
	}

	return verdict, nil
}

// apply writes what cmd says onto filter and refuses the result if it could not
// be run as it says: a name another filter has, case aside, since names order
// the run; no condition, or a condition that tests nothing; a filter that gives
// nothing and stops nothing, which would do nothing; an Ignore beside other
// choices, which it would leave unused; and a choice not offered.
func (s *MailFilterApplicationService) apply(
	ctx context.Context,
	filter *model.MailFilter,
	cmd command.MailFilterCommand,
) error {
	for field, value := range map[*string]*string{&filter.Name: cmd.Name, &filter.Comment: cmd.Comment} {
		if value != nil {
			*field = strings.TrimSpace(*value)
		}
	}

	if !applyValidity(&filter.Valid, &filter.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	if cmd.StopAfterMatch != nil {
		filter.StopAfterMatch = *cmd.StopAfterMatch
	}

	if cmd.Conditions != nil {
		filter.Conditions = make([]model.MailCondition, 0, len(*cmd.Conditions))
		for _, c := range *cmd.Conditions {
			filter.Conditions = append(filter.Conditions, model.MailCondition{
				Header: strings.TrimSpace(c.Header), Pattern: strings.TrimSpace(c.Pattern),
				Address: c.Address, Negate: c.Negate,
			})
		}
	}

	if cmd.Set != nil {
		set := cmd.Set
		filter.Set = model.MailFilterSet{
			Ignore: set.Ignore, QueueID: set.QueueID, StateID: set.StateID, PendingMinutes: set.PendingMinutes,
			PriorityID: set.PriorityID, TypeID: set.TypeID, OwnerID: set.OwnerID, ResponsibleID: set.ResponsibleID,
			ContactID: set.ContactID, OrganisationID: set.OrganisationID, ServiceLevelID: set.ServiceLevelID,
		}
	}

	var invalid []string

	if filter.Name == "" || model.TooLong(filter.Name, model.MaxCatalogNameLength) {
		invalid = append(invalid, "name")
	}

	if model.TooLong(filter.Comment, model.MaxDescriptionLength) {
		invalid = append(invalid, "comment")
	}

	if len(filter.Conditions) == 0 || len(filter.Conditions) > model.MaxMailFilterConditions {
		invalid = append(invalid, "conditions")
	}

	if (filter.Set.Empty() && !filter.StopAfterMatch) || (filter.Set.Ignore && filter.Set != (model.MailFilterSet{Ignore: true})) {
		invalid = append(invalid, "set")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	for i, condition := range filter.Conditions {
		if err := conditionFault(i+1, condition); err != nil {
			return err
		}
	}

	if err := s.checkSet(ctx, filter.Set); err != nil {
		return err
	}

	return s.nameFree(ctx, filter)
}

// conditionFault refuses a condition that cannot test what it says: it needs a
// header's name, and something to look for - an expression that compiles, or
// an address.
func conditionFault(position int, condition model.MailCondition) error {
	if !mailHeaderName.MatchString(condition.Header) || model.TooLong(condition.Header, model.MaxMailHeaderNameLength) {
		return refusedCondition(position, "header")
	}

	if condition.Pattern == "" || model.TooLong(condition.Pattern, model.MaxMailPatternLength) {
		return refusedCondition(position, "pattern")
	}

	if condition.Address {
		if !validEmail(condition.Pattern) {
			return refusedCondition(position, "pattern")
		}

		return nil
	}

	if _, err := regexp.Compile("(?i)" + condition.Pattern); err != nil {
		return refusedCondition(position, "pattern")
	}

	return nil
}

// refusedCondition says which condition of a mail filter cannot test what it
// says, and which of its fields is why, as refusedStep says it of a macro's
// step.
func refusedCondition(position int, field string) error {
	return apperror.Invalidf("condition %d of the mail filter cannot hold %s", position, field).
		WithCode("mailConditionInvalid", position, field)
}

// checkSet refuses a choice that is not offered, naming its field: a record
// gone or retired, merged as a state, an account out of use or whose role may
// not work on tickets, and a wait that does not fit its state - a waiting
// state waits a while, and no other state waits at all.
func (s *MailFilterApplicationService) checkSet(ctx context.Context, set model.MailFilterSet) error {
	for _, choice := range []struct {
		id    *uint
		kind  model.MacroParameterKind
		field string
	}{
		{set.QueueID, model.ParameterQueue, "queueId"},
		{set.StateID, model.ParameterState, "stateId"},
		{set.PriorityID, model.ParameterPriority, "priorityId"},
		{set.TypeID, model.ParameterType, "typeId"},
		{set.ContactID, model.ParameterContact, "contactId"},
		{set.OrganisationID, model.ParameterOrganisation, "organisationId"},
	} {
		if choice.id == nil {
			continue
		}

		offered, err := s.refs.offered(ctx, choice.kind, *choice.id)
		if apperror.KindOf(err) != apperror.KindNotFound && err != nil {
			return err
		}

		if !offered {
			return apperror.InvalidFields(choice.field)
		}
	}

	// In the order the form asks for them, which a map would not keep.
	for _, agent := range []struct {
		id    *uint
		field string
	}{{set.OwnerID, "ownerId"}, {set.ResponsibleID, "responsibleId"}} {
		if agent.id == nil {
			continue
		}

		works, err := s.worksOnTickets(ctx, *agent.id)
		if err != nil {
			return err
		}

		if !works {
			return apperror.InvalidFields(agent.field)
		}
	}

	if set.ServiceLevelID != nil {
		level, err := s.refs.Levels.GetByID(ctx, *set.ServiceLevelID)
		if apperror.KindOf(err) != apperror.KindNotFound && err != nil {
			return err
		}

		if level == nil || !level.Valid {
			return apperror.InvalidFields("serviceLevelId")
		}
	}

	return s.waitFits(ctx, set)
}

// worksOnTickets says whether an account is in use and its role may work on
// tickets, as the automation's choices offer accounts.
func (s *MailFilterApplicationService) worksOnTickets(ctx context.Context, id uint) (bool, error) {
	offered, err := s.refs.offered(ctx, model.ParameterUser, id)
	if apperror.KindOf(err) == apperror.KindNotFound || (err == nil && !offered) {
		return false, nil
	}

	if err != nil || s.refs.Roles == nil {
		return offered, err
	}

	user, err := s.refs.Users.GetByID(ctx, id)
	if err != nil {
		return false, err
	}

	role, err := accountRole(ctx, s.refs.Roles, user)
	if err != nil || role == nil {
		return false, err
	}

	return role.Has(model.PermTicketWrite), nil
}

// waitFits refuses a wait the state does not take.
func (s *MailFilterApplicationService) waitFits(ctx context.Context, set model.MailFilterSet) error {
	if set.PendingMinutes < 0 || set.PendingMinutes > model.MaxServiceMinutes {
		return apperror.InvalidFields("pendingMinutes")
	}

	waits := false

	if set.StateID != nil {
		state, err := s.refs.Catalog.States.GetByID(ctx, *set.StateID)
		if err != nil {
			return err
		}

		waits = state.Type == model.StateTypePendingAuto || state.Type == model.StateTypePendingReminder
	}

	if waits != (set.PendingMinutes > 0) {
		return apperror.InvalidFields("pendingMinutes")
	}

	return nil
}

// nameFree refuses a name another filter has, case aside: the names order the
// run, and MySQL would refuse the same name in another case where SQLite and
// PostgreSQL would keep both.
func (s *MailFilterApplicationService) nameFree(ctx context.Context, filter *model.MailFilter) error {
	others, err := s.filters.List(ctx)
	if err != nil {
		return err
	}

	for _, other := range others {
		if other.ID != filter.ID && strings.EqualFold(other.Name, filter.Name) {
			return apperror.Conflictf("a mail filter named %q already exists", other.Name).
				WithCode("mailFilterNameTaken", other.Name)
		}
	}

	return nil
}
