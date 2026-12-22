package service

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/webpush"
)

// NotificationService sends the notifications: when something happens to a
// ticket it works out, for every notification set up for that event and that
// ticket, who is told, and keeps for each of them what the notification says,
// in their language.
//
// It is told of every change, the application's own included, because a ticket
// a job moved on is news to the agents around it as much as one a person moved;
// the automation is told of a person's changes only, for the reason
// TicketApplicationService.WithEvents gives.
type NotificationService struct {
	definitions repository.NotificationDefinitionRepository
	sent        repository.NotificationRepository
	tickets     repository.TicketRepository
	roles       repository.RoleRepository
	refs        MacroReferences
	zone        func(ctx context.Context) string
	now         func() time.Time
	push        Pusher
}

// Pusher pushes messages to the browsers an account subscribed, where the
// installation pushes at all; PushService is the one there is.
type Pusher interface {
	Push(ctx context.Context, userID uint, messages ...webpush.Message) error
}

// pushedAtOnce bounds how many notifications one look sends, the rest waiting
// for the next. Chosen rather than derived: a minute's worth on a busy desk.
const pushedAtOnce = 500

// notificationTag starts the tag a pushed notification carries, which the
// service worker reads to know whom to ask whether it still holds.
const notificationTag = "qubitdesk-notification-"

// NotificationSources are what a notification is worked out from: the
// notifications set up, the ones sent, the ticket and the roles that decide who
// reaches it, and the records its placeholders name.
type NotificationSources struct {
	Definitions repository.NotificationDefinitionRepository
	Sent        repository.NotificationRepository
	Tickets     repository.TicketRepository
	Roles       repository.RoleRepository
	Refs        MacroReferences
}

// NewNotificationService counts a day, for a notification sent once a day, in
// the zone zone names.
func NewNotificationService(sources NotificationSources, zone func(ctx context.Context) string) *NotificationService {
	return &NotificationService{
		definitions: sources.Definitions, sent: sources.Sent, tickets: sources.Tickets, roles: sources.Roles,
		refs: sources.Refs, zone: zone, now: time.Now,
	}
}

// WithPush pushes what the agents are told to the browsers they subscribed.
// Optional: without it a notification is kept for the screen and pushed
// nowhere.
func (s *NotificationService) WithPush(push Pusher) *NotificationService {
	s.push = push

	return s
}

// SendUnsent pushes the notifications that have not left yet, each as a
// message of its own, and says how many it sent. Each leaves once, pushed or
// not: a push is a courtesy beside the screen, and one that failed is not tried
// again a minute later about a moment that has passed. What failed is said.
func (s *NotificationService) SendUnsent(ctx context.Context) (int, error) {
	unsent, err := s.sent.Unsent(ctx, pushedAtOnce)
	if err != nil || len(unsent) == 0 {
		return 0, err
	}

	byUser := map[uint][]webpush.Message{}
	order := make([]uint, 0)
	ids := make([]uint, 0, len(unsent))

	for _, n := range unsent {
		if _, seen := byUser[n.UserID]; !seen {
			order = append(order, n.UserID)
		}

		byUser[n.UserID] = append(byUser[n.UserID], webpush.Message{
			Title: n.Subject, Body: n.Body, Tag: notificationTag + strconv.FormatUint(uint64(n.ID), 10),
			At: n.CreatedAt.UTC().Format(time.RFC3339), About: strconv.FormatUint(uint64(n.ID), 10),
		})
		ids = append(ids, n.ID)
	}

	var failed []error

	if s.push != nil {
		for _, userID := range order {
			if err := s.push.Push(ctx, userID, byUser[userID]...); err != nil {
				failed = append(failed, err)
			}
		}
	}

	if err := s.sent.MarkSent(ctx, ids); err != nil {
		return 0, err
	}

	return len(ids), errors.Join(failed...)
}

// Get is one of the caller's notifications; somebody else's is not found. The
// service worker asks for one this way to know whether a push that arrived late
// still holds.
func (s *NotificationService) Get(ctx context.Context, caller *Principal, id uint) (*model.Notification, error) {
	if caller == nil || caller.User == nil {
		return nil, apperror.NotFound("notification", strconv.FormatUint(uint64(id), 10))
	}

	return s.sent.Get(ctx, caller.User.ID, id)
}

// WithClock reads the time from now instead of the wall.
func (s *NotificationService) WithClock(now func() time.Time) *NotificationService {
	s.now = now

	return s
}

// OnTicketEvents sends what the events a change raised on a ticket call for. by
// is the account that made the change, which is not told about its own doing,
// or nought for the application; article is the one the change wrote, nil for
// one that wrote none, which a notification naming articles is not told of.
func (s *NotificationService) OnTicketEvents(
	ctx context.Context,
	ticketID uint,
	events []model.TicketEvent,
	by uint,
	article *model.Article,
) error {
	definitions, err := s.definitions.GetAll(ctx)
	if err != nil {
		return err
	}

	definitions = slices.DeleteFunc(definitions, func(d *model.NotificationDefinition) bool {
		return !d.Valid || !d.Articles.Matches(article) || !slices.ContainsFunc(events, func(event model.TicketEvent) bool {
			return slices.Contains(d.Events, event)
		})
	})
	if len(definitions) == 0 {
		return nil
	}

	ticket, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return err
	}

	around, err := s.around(ctx, ticket)
	if err != nil {
		return err
	}

	now := s.now().UTC()
	notifications := make([]model.Notification, 0)

	for _, definition := range definitions {
		filter, err := resolvedFilter(ctx, s.refs.Catalog.States, s.refs.Fields, definition.Filter)
		if err != nil {
			return err
		}

		if !filter.Matches(ticket, now) {
			continue
		}

		told, err := s.toldBy(ctx, definition, ticket, around, by, now)
		if err != nil {
			return err
		}

		var mailOff []uint
		if definition.ByMail && definition.Optional {
			if mailOff, err = s.sent.MailOffBy(ctx, definition.ID); err != nil {
				return err
			}
		}

		for _, recipient := range told {
			user := recipient.user
			message := definition.MessageFor(user.Language)
			words := around.words(user.Language)
			body := fillTags(message.Body, words)

			if recipient.coveringFor != "" {
				body = i18n.For(user.Language).Text("substitute.coveringFor", "You are covering for {0}.",
					recipient.coveringFor) + "\n\n" + body
			}

			notified := model.Notification{
				UserID: user.ID, TicketID: ticket.ID, DefinitionID: definition.ID,
				Subject: shortened(fillTags(message.Subject, words), model.MaxTicketTitleLength),
				Body:    body, CreatedAt: now,
			}

			if definition.ByMail && !slices.Contains(mailOff, user.ID) {
				notified.MailTo = user.Email
			}

			notifications = append(notifications, notified)
		}
	}

	return s.sent.Add(ctx, notifications)
}

// Mine is the caller's latest notifications, the latest first, and how many of
// all of theirs they have not read. A request with no account behind it - where
// authentication is off - has been told nothing.
func (s *NotificationService) Mine(ctx context.Context, caller *Principal) ([]model.Notification, int, error) {
	if caller == nil || caller.User == nil {
		return []model.Notification{}, 0, nil
	}

	return s.sent.ForUser(ctx, caller.User.ID, model.MaxNotificationsListed)
}

// MarkRead marks one of the caller's notifications read. Somebody else's is
// not found, as any record the caller may not see.
func (s *NotificationService) MarkRead(ctx context.Context, caller *Principal, id uint) error {
	theirs := false

	if caller != nil && caller.User != nil {
		var err error
		if theirs, err = s.sent.MarkRead(ctx, caller.User.ID, id, s.now().UTC()); err != nil {
			return err
		}
	}

	if !theirs {
		return apperror.NotFound("notification", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

// MarkAllRead marks every notification of the caller's read.
func (s *NotificationService) MarkAllRead(ctx context.Context, caller *Principal) error {
	if caller == nil || caller.User == nil {
		return nil
	}

	return s.sent.MarkAllRead(ctx, caller.User.ID, s.now().UTC())
}

// NotificationChoices is what an agent may choose about what they are told: the
// notifications that let them switch them off, with the ones they did, and the
// queues they reach, with the ones they chose as theirs.
type NotificationChoices struct {
	Optional    []*model.NotificationDefinition
	SwitchedOff []uint
	MailOff     []uint
	Queues      []*model.Queue
	Followed    []uint
}

// Choices is what the caller may choose about what they are told, and what they
// chose.
func (s *NotificationService) Choices(ctx context.Context, caller *Principal) (NotificationChoices, error) {
	choices := NotificationChoices{
		Optional: []*model.NotificationDefinition{}, SwitchedOff: []uint{}, MailOff: []uint{}, Queues: []*model.Queue{},
		Followed: []uint{},
	}

	if caller == nil || caller.User == nil {
		return choices, nil
	}

	optional, queues, err := s.choosable(ctx, caller)
	if err != nil {
		return choices, err
	}

	choices.Optional, choices.Queues = optional, queues

	if choices.SwitchedOff, err = s.sent.SwitchedOff(ctx, caller.User.ID); err != nil {
		return choices, err
	}

	if choices.MailOff, err = s.sent.MailOff(ctx, caller.User.ID); err != nil {
		return choices, err
	}

	if choices.Followed, err = s.refs.Queues.FollowedBy(ctx, caller.User.ID); err != nil {
		return choices, err
	}

	return choices, nil
}

// NotificationChosen is what an agent chose about what they are told: the
// notifications they switched off whole, those they take on the screen and
// switched off by mail, and the queues they follow.
type NotificationChosen struct {
	SwitchedOff []uint
	MailOff     []uint
	Followed    []uint
}

// Choose keeps what the caller chose: the notifications they switched off
// whole or by mail alone - only one that lets them and is sent at all, and by
// mail only one that goes by mail - and the queues they chose as theirs, only
// among the ones they reach. Each takes the place of what they had, and a
// notification switched off whole is off by mail with it.
func (s *NotificationService) Choose(ctx context.Context, caller *Principal, chosen NotificationChosen) error {
	switchedOff, followed := chosen.SwitchedOff, chosen.Followed

	if caller == nil || caller.User == nil {
		return nil
	}

	optional, queues, err := s.choosable(ctx, caller)
	if err != nil {
		return err
	}

	var invalid []string

	if slices.ContainsFunc(switchedOff, func(id uint) bool {
		return !slices.ContainsFunc(optional, func(d *model.NotificationDefinition) bool { return d.ID == id })
	}) {
		invalid = append(invalid, "switchedOff")
	}

	if slices.ContainsFunc(chosen.MailOff, func(id uint) bool {
		return !slices.ContainsFunc(optional, func(d *model.NotificationDefinition) bool { return d.ID == id && d.ByMail })
	}) {
		invalid = append(invalid, "mailOff")
	}

	if slices.ContainsFunc(followed, func(id uint) bool {
		return !slices.ContainsFunc(queues, func(q *model.Queue) bool { return q.ID == id })
	}) {
		invalid = append(invalid, "followed")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	if err := s.sent.SetSwitchedOff(ctx, caller.User.ID, distinct(switchedOff)); err != nil {
		return err
	}

	if err := s.sent.SetMailOff(ctx, caller.User.ID, distinct(chosen.MailOff)); err != nil {
		return err
	}

	return s.refs.Queues.SetFollowed(ctx, caller.User.ID, distinct(followed))
}

// choosable are the notifications an agent may switch off - those sent that let
// them - and the queues they may choose, the ones their role reaches.
func (s *NotificationService) choosable(
	ctx context.Context,
	caller *Principal,
) ([]*model.NotificationDefinition, []*model.Queue, error) {
	definitions, err := s.definitions.GetAll(ctx)
	if err != nil {
		return nil, nil, err
	}

	optional := slices.DeleteFunc(definitions, func(d *model.NotificationDefinition) bool { return !d.Valid || !d.Optional })

	queues, err := s.refs.Queues.GetAll(ctx)
	if err != nil {
		return nil, nil, err
	}

	reached := slices.DeleteFunc(queues, func(queue *model.Queue) bool {
		_, ok := Reach(caller, queue)

		return !ok
	})

	return optional, reached, nil
}

// recipientTold is an account a notification tells, and the absent colleague it
// is told for - by name, as the message will say it - or nothing where it is
// told in its own right.
type recipientTold struct {
	user        *model.User
	coveringFor string
}

// toldBy is who a notification tells about a ticket: the recipients it names,
// each once, less the account that made the change, the built-in administrator,
// whoever cannot read the ticket, an account out of use - whose browsers are
// the devices of somebody who has left - whoever switched it off where it lets
// them, and - for one sent once a day - whoever it has told about the ticket
// today.
//
// A recipient away today, where they keep their days, is passed over unless the
// notification tells the absent too; the colleague covering for them is told in
// their place either way, asked everything above but whether they switched it
// off, because covering is hearing what the absent agent would have heard - and
// so a substitute is told nothing the absent agent switched off. Nobody is told
// twice: a colleague covering for two, or named in their own right as well, is
// told once, in their own right where they are named.
func (s *NotificationService) toldBy(
	ctx context.Context,
	definition *model.NotificationDefinition,
	ticket *model.Ticket,
	around ticketSurroundings,
	by uint,
	now time.Time,
) ([]recipientTold, error) {
	named := map[uint]bool{}

	for _, recipient := range definition.Recipients {
		for _, id := range around.recipients[recipient] {
			named[id] = true
		}
	}

	var off []uint

	if definition.Optional {
		var err error
		if off, err = s.sent.SwitchedOffBy(ctx, definition.ID); err != nil {
			return nil, err
		}
	}

	zone := s.zone(ctx)
	byID := make(map[uint]*model.User, len(around.users))

	for _, user := range around.users {
		byID[user.ID] = user
	}

	// may is whether an account is told at all: the ticket is news to it, it can
	// read it, it is in use, and it is here - or the notification tells the
	// absent as well.
	may := func(user *model.User) (bool, error) {
		if user.ID == by || user.IsSystem || !around.reads[user.ID] || user.AccessAt(now) != model.AccessActive ||
			(user.AwayAt(now, zone) && !definition.DespiteOutOfOffice) {
			return false, nil
		}

		if !definition.OncePerDay {
			return true, nil
		}

		already, err := s.sent.SentSince(ctx, definition.ID, ticket.ID, user.ID, s.dayBegun(ctx, now))

		return !already, err
	}

	told := make([]recipientTold, 0, len(named))
	covering := make([]recipientTold, 0)
	seen := map[uint]bool{}

	for _, user := range around.users {
		if !named[user.ID] || slices.Contains(off, user.ID) || user.ID == by {
			continue
		}

		// Covered where the absent agent would have been told were they here.
		if user.AwayAt(now, zone) && user.OutOfOffice.SubstituteID != nil && !user.IsSystem &&
			around.reads[user.ID] && user.AccessAt(now) == model.AccessActive {
			if substitute, ok := byID[*user.OutOfOffice.SubstituteID]; ok {
				covering = append(covering, recipientTold{user: substitute, coveringFor: user.Name})
			}
		}

		ok, err := may(user)
		if err != nil {
			return nil, err
		}

		if ok {
			told = append(told, recipientTold{user: user})
			seen[user.ID] = true
		}
	}

	for _, recipient := range covering {
		if seen[recipient.user.ID] {
			continue
		}

		ok, err := may(recipient.user)
		if err != nil {
			return nil, err
		}

		if ok {
			told = append(told, recipient)
			seen[recipient.user.ID] = true
		}
	}

	return told, nil
}

// dayBegun is the midnight the day of now began at, in the installation's zone.
func (s *NotificationService) dayBegun(ctx context.Context, now time.Time) time.Time {
	zone, err := time.LoadLocation(s.zone(ctx))
	if err != nil {
		zone = time.UTC
	}

	wall := now.In(zone)

	return time.Date(wall.Year(), wall.Month(), wall.Day(), 0, 0, 0, 0, zone)
}

// ticketSurroundings is everything a ticket's notifications are worked out
// from, read once for all of them: every account, who of them each recipient
// names, who may read the ticket, and the records its placeholders name.
type ticketSurroundings struct {
	ticket     *model.Ticket
	users      []*model.User
	recipients map[model.NotificationRecipient][]uint
	reads      map[uint]bool
	queue      string
	state      string
	priority   string
	kind       string
	contact    string
	org        string

	// fields are the dynamic fields of tickets, which a placeholder may name.
	fields []*model.DynamicField
}

// surroundingsOf reads what a ticket's placeholders write: its queue, every
// account for the people it names, and the names of what it is sorted by. The
// notifications and the answer templates fill the same placeholders from it.
func surroundingsOf(ctx context.Context, refs MacroReferences, ticket *model.Ticket) (ticketSurroundings, *model.Queue, error) {
	around := ticketSurroundings{
		ticket: ticket, recipients: map[model.NotificationRecipient][]uint{}, reads: map[uint]bool{},
	}

	queue, err := refs.Queues.GetByID(ctx, ticket.QueueID)
	if err != nil {
		return around, nil, err
	}

	around.queue = queue.Name

	if around.users, err = refs.Users.GetAll(ctx); err != nil {
		return around, nil, err
	}

	if refs.Fields != nil {
		fields, err := refs.Fields.GetAll(ctx)
		if err != nil {
			return around, nil, err
		}

		for _, field := range fields {
			if field.Object == model.FieldOnTicket {
				around.fields = append(around.fields, field)
			}
		}
	}

	return around, queue, namesOf(ctx, refs, &around)
}

// around reads a ticket's surroundings, and who around it each recipient names.
func (s *NotificationService) around(ctx context.Context, ticket *model.Ticket) (ticketSurroundings, error) {
	around, queue, err := surroundingsOf(ctx, s.refs, ticket)
	if err != nil {
		return around, err
	}

	roles, err := s.roles.GetAll(ctx)
	if err != nil {
		return around, err
	}

	for _, user := range around.users {
		var held []*model.Role

		for _, id := range user.Roles() {
			if at := slices.IndexFunc(roles, func(role *model.Role) bool { return role.ID == id }); at >= 0 {
				held = append(held, roles[at])
			}
		}

		if len(held) == 0 {
			continue
		}

		reader := principalOf(user, held)
		level, reached := Reach(reader, queue)
		around.reads[user.ID] = reached && reader.Can(model.PermTicketRead)

		if around.reads[user.ID] {
			around.recipients[model.RecipientReaders] = append(around.recipients[model.RecipientReaders], user.ID)
		}

		if around.reads[user.ID] && level == model.AccessWrite && reader.Can(model.PermTicketWrite) {
			around.recipients[model.RecipientWriters] = append(around.recipients[model.RecipientWriters], user.ID)
		}
	}

	if ticket.OwnerID != nil {
		around.recipients[model.RecipientOwner] = []uint{*ticket.OwnerID}
	}

	if ticket.ResponsibleID != nil {
		around.recipients[model.RecipientResponsible] = []uint{*ticket.ResponsibleID}
	}

	if around.recipients[model.RecipientWatcher], err = s.tickets.Watchers(ctx, ticket.ID); err != nil {
		return around, err
	}

	if around.recipients[model.RecipientMyQueues], err = s.refs.Queues.Followers(ctx, ticket.QueueID); err != nil {
		return around, err
	}

	return around, nil
}

// namesOf reads the names a ticket's placeholders write.
func namesOf(ctx context.Context, refs MacroReferences, around *ticketSurroundings) error {
	ticket := around.ticket

	state, err := refs.Catalog.States.GetByID(ctx, ticket.StateID)
	if err != nil {
		return err
	}

	priority, err := refs.Catalog.Priorities.GetByID(ctx, ticket.PriorityID)
	if err != nil {
		return err
	}

	kind, err := refs.Catalog.Types.GetByID(ctx, ticket.TypeID)
	if err != nil {
		return err
	}

	around.state, around.priority, around.kind = state.Name, priority.Name, kind.Name

	if ticket.ContactID != nil {
		contact, err := refs.Customers.Contacts.GetByID(ctx, *ticket.ContactID)
		if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
			return err
		}

		if contact != nil {
			around.contact = contact.Name
		}
	}

	if ticket.OrganisationID != nil {
		org, err := refs.Customers.Organisations.GetByID(ctx, *ticket.OrganisationID)
		if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
			return err
		}

		if org != nil {
			around.org = org.Name
		}
	}

	return nil
}

// words are what a ticket's placeholders write for a reader of language: a
// state, a priority and a type in the words the screen has for them, a shipped
// one translated as the page translates it, and a person by their name.
func (a ticketSurroundings) words(language string) map[string]string {
	person := func(id *uint) string {
		if id == nil {
			return ""
		}

		if at := slices.IndexFunc(a.users, func(user *model.User) bool { return user.ID == *id }); at >= 0 {
			return a.users[at].Name
		}

		return ""
	}

	words := map[string]string{
		"id": strconv.FormatUint(uint64(a.ticket.ID), 10), "number": a.ticket.Number,
		"ticketnumber": a.ticket.Number, "title": a.ticket.Title, "queue": a.queue,
		"state": catalogWord(language, "status.", a.state), "priority": catalogWord(language, "priority.", a.priority),
		"type": catalogWord(language, "tickettype.", a.kind), "owner": person(a.ticket.OwnerID),
		"responsible": person(a.ticket.ResponsibleID), "contact": a.contact, "organisation": a.org,
	}

	for _, field := range a.fields {
		words["dynamicfield_"+strings.ToLower(field.Name)] = fieldWords(*field, a.ticket.Fields[field.ID], language)
	}

	return words
}

// fieldWords are what a ticket holds of a dynamic field as a placeholder writes
// it in a reader's language: a list's values in the words the installation gave
// them, a day as the language writes one, a moment in UTC and saying so,
// because a text sent to several people has no one zone, a tick as yes.
func fieldWords(field model.DynamicField, values []string, language string) string {
	say := i18n.For(language)
	words := make([]string, 0, len(values))

	for _, value := range values {
		switch field.Type {
		case model.DynamicDate:
			if day, err := time.Parse(time.DateOnly, value); err == nil {
				value = say.Day(day)
			}
		case model.DynamicDateTime:
			if at, err := time.Parse(time.RFC3339, value); err == nil {
				value = say.Moment(at.UTC()) + " UTC"
			}
		case model.DynamicCheckbox:
			value = say.Text("catalog.validYes", "yes")
		default:
			value = field.Shown(value)
		}

		words = append(words, value)
	}

	return strings.Join(words, ", ")
}

// catalogWord is a state's, a priority's or a type's name in a reader's
// language: the dictionary's word for a value that ships, and otherwise the
// name as it was given. A value that ships is stored under an identifier whose
// hyphens the English writes as spaces - "pending-reminder" is "pending
// reminder" - and English has no dictionary, so that is its word there.
func catalogWord(language, prefix, name string) string {
	if word, found := i18n.Dictionary(language)[prefix+name]; found {
		return word
	}

	if _, ships := i18n.Dictionary(model.LanguageGerman)[prefix+name]; ships {
		return strings.ReplaceAll(name, "-", " ")
	}

	return name
}

// shortened is a text cut to the characters a column holds, counted as
// model.TooLong counts them: a subject a long title was put into still fits.
func shortened(text string, limit int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= limit {
		return string(runes)
	}

	return string(runes[:limit])
}

// ticketTag is one of QubitDesk's ticket placeholders, <QBD_TICKET_Title> and the like
// - a dynamic field's <QBD_TICKET_DynamicField_Name> among them - written in any
// case, and as an escaped one where a text came from a page.
var ticketTag = regexp.MustCompile(`(?i)(?:<|&lt;)QBD_TICKET_([A-Z]+(?:_[A-Z][A-Z0-9]*)?)(?:>|&gt;)`)

// fillTags puts the ticket's words in for its placeholders. One that names
// nothing this ticket has is written as a dash rather than left out, so that
// the sentence around it still reads.
func fillTags(text string, words map[string]string) string {
	return ticketTag.ReplaceAllStringFunc(text, func(tag string) string {
		word, known := words[strings.ToLower(ticketTag.FindStringSubmatch(tag)[1])]
		if !known || word == "" {
			return "-"
		}

		return word
	})
}
