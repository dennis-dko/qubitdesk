package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ListTickets answers one page of the tickets a listing finds for the caller,
// in the queues the caller reaches, and how many it finds altogether.
func (s *TicketApplicationService) ListTickets(
	ctx context.Context,
	caller *Principal,
	filter TicketListFilter,
) ([]*model.Ticket, uint, error) {
	var err error

	if filter.Limit, err = pageAsked(filter.Limit, filter.Page); err != nil {
		return nil, 0, err
	}

	narrowed, finds, err := s.listed(ctx, caller, filter)
	if err != nil || !finds {
		return []*model.Ticket{}, 0, err
	}

	return s.tickets.List(ctx, narrowed)
}

// Breakdown counts the tickets a listing finds by one of their fields - how
// many are in each queue, state, priority or type, or with each owner or
// responsible agent, those without one counted under 0 - for a chart of a
// saved search. It finds what the listing finds for the caller, and no more.
func (s *TicketApplicationService) Breakdown(
	ctx context.Context,
	caller *Principal,
	filter TicketListFilter,
	by repository.TicketBreakdown,
) (map[uint]uint, error) {
	if !slices.Contains(repository.TicketBreakdowns(), by) {
		return nil, apperror.InvalidFields("by")
	}

	narrowed, finds, err := s.listed(ctx, caller, filter)
	if err != nil || !finds {
		return map[uint]uint{}, err
	}

	return s.tickets.CountBy(ctx, narrowed, by)
}

// listed says a listing as the repository's filter, narrowed to the queues
// the caller reaches and the states it asks for, and whether it can find
// anything at all - a listing of unfinished tickets in states that are all
// finished cannot.
func (s *TicketApplicationService) listed(
	ctx context.Context,
	caller *Principal,
	filter TicketListFilter,
) (repository.TicketFilter, bool, error) {
	narrowed, err := s.searched(ctx, caller, filter)
	if err != nil || (filter.Unread && narrowed.UnreadBy == nil) {
		return repository.TicketFilter{}, false, err
	}

	queues, err := s.queuesAsked(ctx, caller, filter)
	if err != nil {
		return repository.TicketFilter{}, false, err
	}

	states := filter.StateIDs

	if filter.Unfinished {
		all, err := s.states.GetAll(ctx)
		if err != nil {
			return repository.TicketFilter{}, false, err
		}

		states = slices.DeleteFunc(unfinishedIn(all), func(id uint) bool {
			return len(filter.StateIDs) > 0 && !slices.Contains(filter.StateIDs, id)
		})

		if len(states) == 0 {
			return repository.TicketFilter{}, false, nil
		}
	}

	narrowed.QueueIDs, narrowed.StateIDs = queues, states

	return narrowed, true, nil
}

// queuesAsked are the queues a listing looks in: those the caller reaches, or
// where it names some or asks for the followed ones, the reached ones of those.
func (s *TicketApplicationService) queuesAsked(
	ctx context.Context,
	caller *Principal,
	filter TicketListFilter,
) ([]uint, error) {
	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	reached := reachedIn(caller, queues)
	if len(filter.QueueIDs) == 0 && !filter.Followed {
		return reached, nil
	}

	asked := slices.Clone(filter.QueueIDs)

	if reader := readerOf(caller); filter.Followed && reader != nil {
		followed, err := s.queues.FollowedBy(ctx, reader.UserID)
		if err != nil {
			return nil, err
		}

		asked = append(asked, followed...)
	}

	return slices.DeleteFunc(reached, func(id uint) bool { return !slices.Contains(asked, id) }), nil
}

// reachedIn are those of the queues the caller reaches at all.
func reachedIn(caller *Principal, queues []*model.Queue) []uint {
	var reached []uint

	for _, queue := range queues {
		if _, ok := Reach(caller, queue); ok {
			reached = append(reached, queue.ID)
		}
	}

	return reached
}

// unfinishedIn are those of the states that leave somebody something to do.
func unfinishedIn(states []*model.TicketState) []uint {
	var unfinished []uint

	for _, state := range states {
		if !slices.Contains(model.FinishedStateTypes(), state.Type) {
			unfinished = append(unfinished, state.ID)
		}
	}

	return unfinished
}

// searched checks what a listing asks for beyond the queues and states it
// reaches, and says it as the repository's filter: the days read in the
// caller's zone, the words one by one, and the moment overdue is judged at.
func (s *TicketApplicationService) searched(
	ctx context.Context,
	caller *Principal,
	filter TicketListFilter,
) (repository.TicketFilter, error) {
	narrowed := repository.TicketFilter{
		OwnerID: given(filter.OwnerID), PriorityIDs: filter.PriorityIDs, TypeIDs: filter.TypeIDs,
		ResponsibleID: given(filter.ResponsibleID), WatcherID: given(filter.WatcherID),
		WithoutOwner: filter.WithoutOwner, WithoutResponsible: filter.WithoutResponsible,
		Locked: filter.Locked, ServiceLevelID: given(filter.ServiceLevelID),
		Limit: filter.Limit, Page: filter.Page,
	}

	if filter.ContactID != 0 {
		narrowed.ContactIDs = []uint{filter.ContactID}
	}

	if filter.OrganisationID != 0 {
		narrowed.OrganisationIDs = []uint{filter.OrganisationID}
	}

	var err error

	if narrowed.Sort, err = s.sorted(ctx, caller, filter.Sort); err != nil {
		return narrowed, err
	}

	if filter.CoveringFor != 0 {
		covered, err := s.coveredBy(ctx, filter.CoveringFor)
		if err != nil {
			return narrowed, err
		}

		narrowed.HeldBy = &covered
	}

	if narrowed.Search, err = s.unhooked(ctx, filter.Search); err != nil {
		return narrowed, err
	}

	if narrowed.Text, err = s.searchedText(ctx, filter.Text); err != nil {
		return narrowed, err
	}

	zone := s.readerZone(ctx, caller)

	for _, span := range []struct {
		days    Days
		into    **repository.Span
		refused error
	}{
		{filter.Created, &narrowed.Created, apperror.InvalidFields("createdTo")},
		{filter.Changed, &narrowed.Changed, apperror.InvalidFields("changedTo")},
	} {
		if span.days.First != nil && span.days.Last != nil && span.days.Last.Before(*span.days.First) {
			return narrowed, span.refused
		}

		*span.into = spanOf(span.days, zone)
	}

	if filter.Overdue {
		now := s.now().UTC()
		narrowed.OverdueAt = &now
	}

	if filter.Unread {
		narrowed.UnreadBy = readerOf(caller)
	}

	return narrowed, nil
}

// searchedText is a text as the words tickets are searched for, nil where it has
// none; see searchedWords.
func (s *TicketApplicationService) searchedText(ctx context.Context, text string) (*repository.TicketText, error) {
	text, err := s.unhooked(ctx, text)
	if err != nil {
		return nil, err
	}

	words, err := searchedWords("text", text)
	if err != nil || len(words) == 0 {
		return nil, err
	}

	return &repository.TicketText{Words: words}, nil
}

// unhooked is a text tickets are looked for by, a ticket's number in it without
// the word before it - the installation's, or the one every installation starts
// with, which a mail sent before that was changed carries.
func (s *TicketApplicationService) unhooked(ctx context.Context, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil
	}

	hook, err := ticketHook(ctx, s.config)

	return unhooked(text, hook, defaultTicketHook), err
}

// coveredBy are the accounts away now that substitute covers for, each read
// where it keeps its days.
func (s *TicketApplicationService) coveredBy(ctx context.Context, substitute uint) ([]uint, error) {
	users, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	covered := make([]uint, 0)

	for id, covering := range model.AbsencesAt(users, s.now(), s.zone(ctx)) {
		if covering != nil && *covering == substitute {
			covered = append(covered, id)
		}
	}

	slices.Sort(covered)

	return covered, nil
}
