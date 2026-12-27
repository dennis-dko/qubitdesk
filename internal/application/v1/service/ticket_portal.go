package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// PortalService is the customer's side of the tickets: the ones the caller
// follows as a contact, what of them a customer is shown, and opening and
// answering one.
//
// It is reached with portal:use, and what it reaches is decided by the contact
// the caller signs in as and by nothing else - not by any queue, and not by
// any right of the staff side. An account that signs in as no contact follows
// no ticket, and a ticket it does not follow is not found, as a ticket in a
// queue an agent does not reach is not.
type PortalService interface {
	PortalTickets(ctx context.Context, caller *Principal, filter PortalTicketFilter) ([]PortalTicket, uint, error)
	PortalTicketOf(ctx context.Context, caller *Principal, id uint) (*PortalTicket, error)
	PortalArticles(ctx context.Context, caller *Principal, id uint) ([]PortalArticle, error)
	PortalAttachment(ctx context.Context, caller *Principal, ticketID, attachmentID uint) (*model.Attachment, error)
	PortalQueues(ctx context.Context, caller *Principal) ([]*model.Queue, error)
	OpenFromPortal(ctx context.Context, caller *Principal, cmd command.PortalTicketCommand) (*model.Ticket, error)
	AnswerFromPortal(ctx context.Context, caller *Principal, id uint, cmd command.PortalAnswerCommand) (*model.Article, error)
	AttachFromPortal(ctx context.Context, caller *Principal, ticketID, articleID uint,
		file command.AttachedFile) (*model.Attachment, error)
}

var _ PortalService = (*TicketApplicationService)(nil)

// PortalTicket is a ticket as its customer is shown it: what it is about and
// where it stands, and nothing of how the service desk works it - not its
// queue, its owner, its lock or what it is owed.
type PortalTicket struct {
	ID        uint
	Number    string
	Title     string
	State     string
	StateType model.StateType
	StateIcon model.Icon

	// Priority is how urgent the ticket is, by the name it is kept under.
	Priority     string
	PriorityIcon model.Icon

	// ContactName is who the ticket is for, which is somebody else on a ticket
	// of the contact's organisation.
	ContactName string

	CreatedAt time.Time
	UpdatedAt time.Time
	ClosedAt  *time.Time

	// Answerable says whether the ticket takes an answer of its customer's, as
	// answering it finds: not a finished one whose team takes none, not one that
	// was merged, and none from a contact no longer offered.
	Answerable bool

	// Fields are the dynamic fields the customer is shown, and MergedInto the
	// ticket the conversation of a merged one went on in, where the contact
	// follows that one: both read for a ticket opened rather than for a page of
	// them.
	Fields     []PortalField
	MergedInto *uint
}

// PortalField is a dynamic field of a ticket as a customer is shown it: its
// label, what it holds, and its values - a list's in the words the
// installation gave them, the rest as they are kept, for the screen to write
// in its reader's convention.
type PortalField struct {
	Label  string
	Type   model.DynamicFieldType
	Values []string
}

// PortalArticle is an article a customer is shown, with the files that came
// with it.
type PortalArticle struct {
	ID      uint
	Sender  model.Sender
	Channel model.Channel

	// Own says that the caller wrote it, in the portal or by mail, and
	// AuthorName which contact did, a colleague where it is not the caller;
	// empty for what a program sent, and for what the service desk wrote: its
	// mail goes out under the team's name, and the portal says no more than the
	// mail does.
	Own        bool
	AuthorName string

	Subject     string
	Body        string
	BodyHTML    string
	CreatedAt   time.Time
	Attachments []*model.Attachment
}

// PortalTicketOf is one ticket the caller follows.
func (s *TicketApplicationService) PortalTicketOf(ctx context.Context, caller *Principal, id uint) (*PortalTicket, error) {
	ticket, contact, err := s.followed(ctx, caller, id)
	if err != nil {
		return nil, err
	}

	states, err := s.states.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	shown, err := s.asPortalTickets(ctx, contact, []*model.Ticket{ticket}, states)
	if err != nil {
		return nil, err
	}

	if shown[0].Fields, err = s.portalFields(ctx, ticket); err != nil {
		return nil, err
	}

	into, err := s.wentOnIn(ctx, ticket)
	if err != nil {
		return nil, err
	}

	if into.ID != ticket.ID && contact.Follows(into) {
		shown[0].MergedInto = &into.ID
	}

	return &shown[0], nil
}

// portalFields are the dynamic fields of a ticket a customer is shown: those
// said to be the customer's to see that the ticket holds a value of, in the
// fields' order, and no other - a field kept from the customer is the
// service desk's.
func (s *TicketApplicationService) portalFields(ctx context.Context, ticket *model.Ticket) ([]PortalField, error) {
	shown := []PortalField{}
	if s.fields == nil || len(ticket.Fields) == 0 {
		return shown, nil
	}

	all, err := s.fields.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	for _, field := range all {
		values := ticket.Fields[field.ID]
		if field.Object != model.FieldOnTicket || !field.Customer || len(values) == 0 {
			continue
		}

		words := make([]string, 0, len(values))
		for _, value := range values {
			if field.Type == model.DynamicSelection || field.Type == model.DynamicMultiselect {
				value = field.Shown(value)
			}

			words = append(words, value)
		}

		shown = append(shown, PortalField{Label: field.Label, Type: field.Type, Values: words})
	}

	return shown, nil
}

// PortalArticles are the articles of a ticket the caller follows that the
// customer is shown, the oldest first, each with its files.
func (s *TicketApplicationService) PortalArticles(ctx context.Context, caller *Principal, id uint) ([]PortalArticle, error) {
	ticket, contact, err := s.followed(ctx, caller, id)
	if err != nil {
		return nil, err
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	articles = slices.DeleteFunc(articles, func(article *model.Article) bool { return !article.CustomerVisible })

	files, err := s.tickets.Attachments(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	var authors []uint

	for _, article := range articles {
		if article.ContactID != nil {
			authors = append(authors, *article.ContactID)
		}
	}

	names, err := s.contactNames(ctx, authors)
	if err != nil {
		return nil, err
	}

	shown := make([]PortalArticle, 0, len(articles))

	for _, article := range articles {
		entry := PortalArticle{
			ID: article.ID, Sender: article.Sender, Channel: article.Channel, Subject: article.Subject,
			Body: article.Body, BodyHTML: article.BodyHTML, CreatedAt: article.CreatedAt,
			Attachments: []*model.Attachment{},
		}

		if article.ContactID != nil {
			entry.Own, entry.AuthorName = *article.ContactID == contact.ID, names[*article.ContactID]
		}

		for _, file := range files {
			if file.ArticleID == article.ID {
				entry.Attachments = append(entry.Attachments, file)
			}
		}

		shown = append(shown, entry)
	}

	return shown, nil
}

// PortalAttachment is one file of a ticket the caller follows, with its
// content, where the article it came with is one the customer is shown; any
// other is not found, so that a ticket a customer follows is no window onto an
// internal note.
func (s *TicketApplicationService) PortalAttachment(
	ctx context.Context,
	caller *Principal,
	ticketID, attachmentID uint,
) (*model.Attachment, error) {
	ticket, _, err := s.followed(ctx, caller, ticketID)
	if err != nil {
		return nil, err
	}

	notFound := apperror.NotFound("attachment", strconv.FormatUint(uint64(attachmentID), 10))

	attachment, err := s.tickets.Attachment(ctx, attachmentID)
	if err != nil {
		return nil, err
	}

	if attachment.TicketID != ticket.ID {
		return nil, notFound
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	if !slices.ContainsFunc(articles, func(article *model.Article) bool {
		return article.ID == attachment.ArticleID && article.CustomerVisible
	}) {
		return nil, notFound
	}

	return attachment, nil
}

// PortalQueues are the queues a customer opens a ticket in from the portal:
// those offered there that still take tickets, by name.
func (s *TicketApplicationService) PortalQueues(ctx context.Context, caller *Principal) ([]*model.Queue, error) {
	if _, err := s.portalContact(ctx, caller); err != nil {
		return nil, err
	}

	return s.portalQueues(ctx)
}

func (s *TicketApplicationService) portalQueues(ctx context.Context) ([]*model.Queue, error) {
	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(queues, func(queue *model.Queue) bool { return !queue.Portal || !queue.Valid }), nil
}

// OpenFromPortal opens a ticket for the contact the caller signs in as, in the
// queue they name or, where the portal offers one queue only, in that one -
// new, normal and unclassified, as any ticket starts, and owed what its queue
// promises. What they write is its first article, from the customer and shown
// to them.
func (s *TicketApplicationService) OpenFromPortal(
	ctx context.Context,
	caller *Principal,
	cmd command.PortalTicketCommand,
) (*model.Ticket, error) {
	contact, err := s.portalContact(ctx, caller)
	if err != nil {
		return nil, err
	}

	files, err := writtenFiles(0, cmd.Files)
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(valueOf(cmd.Title))
	article := &model.Article{
		Sender: model.SenderCustomer, Channel: model.ChannelWeb, CustomerVisible: true,
		Subject: title, AuthorID: callerID(caller), ContactID: &contact.ID, CreatedAt: s.now().UTC(),
	}

	var invalid []string

	if title == "" || model.TooLong(title, model.MaxTicketTitleLength) {
		invalid = append(invalid, "title")
	}

	if invalid = append(invalid, articleText(article, cmd.Body, cmd.BodyHTML, files)...); len(invalid) > 0 {
		return nil, apperror.InvalidFields(invalid...)
	}

	queue, err := s.portalQueue(ctx, cmd.QueueID)
	if err != nil {
		return nil, err
	}

	return s.openForCustomer(ctx, caller, contact, queue, article, title, model.MailFilterSet{})
}

// portalQueue is the queue a ticket from the portal is opened in: the one named,
// where the portal offers it, or the only one it offers. A queue it does not
// offer is refused as a field, not found, so that the portal tells nobody which
// other queues there are.
func (s *TicketApplicationService) portalQueue(ctx context.Context, id *uint) (*model.Queue, error) {
	offered, err := s.portalQueues(ctx)
	if err != nil {
		return nil, err
	}

	if id == nil {
		switch len(offered) {
		case 0:
			return nil, apperror.Conflictf("the portal offers no team to open a ticket in").
				WithCode("portalOffersNoQueue")
		case 1:
			return offered[0], nil
		default:
			return nil, apperror.InvalidFields("queueId")
		}
	}

	for _, queue := range offered {
		if queue.ID == *id {
			return queue, nil
		}
	}

	return nil, apperror.InvalidFields("queueId")
}

// AnswerFromPortal is a customer's answer to a ticket they follow, and what it
// does to the ticket is what an answer by mail does: a ticket
// that waits is open again, because the customer's answer is what it waited
// for; one that is finished follows its queue - opened again, refused, or left
// as it is while the answer opens a new ticket - and the answer says which
// ticket it landed in. A new ticket stays new. One that was merged is answered
// in the ticket it went into, where the customer follows that one, and
// otherwise not at all: it may be somebody else's.
//
// The answer does not answer the ticket for its service level and does not
// start a lock's time again: both count what the customer was told, not what
// they said.
func (s *TicketApplicationService) AnswerFromPortal(
	ctx context.Context,
	caller *Principal,
	id uint,
	cmd command.PortalAnswerCommand,
) (*model.Article, error) {
	ticket, contact, err := s.followed(ctx, caller, id)
	if err != nil {
		return nil, err
	}

	if !contact.Valid {
		return nil, apperror.Conflictf("the contact %q is no longer offered", contact.Name).
			WithCode("contactRetired", contact.Name)
	}

	answered := ticket.Number

	if ticket, err = s.wentOnIn(ctx, ticket); err != nil {
		return nil, err
	}

	if !contact.Follows(ticket) {
		return nil, apperror.Conflictf("ticket %s is merged already", answered).
			WithCode("ticketMergedAlready", answered)
	}

	files, err := writtenFiles(ticket.ID, cmd.Files)
	if err != nil {
		return nil, err
	}

	subject := strings.TrimSpace(valueOf(cmd.Subject))
	if subject == "" {
		subject = ticket.Title
	}

	article := &model.Article{
		TicketID: ticket.ID, Sender: model.SenderCustomer, Channel: model.ChannelWeb, CustomerVisible: true,
		Subject: subject, AuthorID: callerID(caller), ContactID: &contact.ID, CreatedAt: s.now().UTC(),
	}

	var invalid []string

	if model.TooLong(subject, model.MaxTicketTitleLength) {
		invalid = append(invalid, "subject")
	}

	if invalid = append(invalid, articleText(article, cmd.Body, cmd.BodyHTML, files)...); len(invalid) > 0 {
		return nil, apperror.InvalidFields(invalid...)
	}

	return s.answerAsCustomer(ctx, caller, ticket, contact, article)
}

// answerAsCustomer writes a customer's answer into a ticket, the portal's and
// a message's alike: a ticket that waits is open again; one that is finished
// follows its queue - opened again, refused, or left as it is while the
// answer opens a new ticket for the same customer - and the article answers
// which ticket it landed in. caller is who the history names: the customer's
// account in the portal, nobody for a message that arrived. contact is the
// customer where known, which a ticket the answer opens is for.
func (s *TicketApplicationService) answerAsCustomer(
	ctx context.Context,
	caller *Principal,
	ticket *model.Ticket,
	contact *model.Contact,
	article *model.Article,
) (*model.Article, error) {
	state, err := s.states.GetByID(ctx, ticket.StateID)
	if err != nil {
		return nil, err
	}

	now := article.CreatedAt
	article.TicketID = ticket.ID

	reopens := state.Type.Waits()
	locksAgain := false

	if slices.Contains(model.FinishedStateTypes(), state.Type) {
		queue, err := s.queues.GetByID(ctx, ticket.QueueID)
		if err != nil {
			return nil, err
		}

		if err := followUpRefused(ticket, queue); err != nil {
			return nil, err
		}

		if queue.FollowUp == model.FollowUpNewTicket {
			article.TicketID = 0

			opened, err := s.openForCustomer(ctx, caller, contact, queue, article, ticket.Title, model.MailFilterSet{})
			if err != nil {
				return nil, err
			}

			written, err := s.firstArticleOf(ctx, opened.ID)
			if err != nil {
				return nil, err
			}

			written.Files = article.Files

			return written, nil
		}

		reopens, locksAgain = true, queue.FollowUpLock
	}

	change := historyByCustomer(ticket.ID, now, caller)
	change.add(model.HistoryArticle, "", string(article.Channel))

	for _, file := range article.FilesBeside() {
		change.add(model.HistoryAttachment, "", file.Filename)
	}

	var reopen *model.Reopening

	leftIn := state.Type

	if reopens {
		open, err := s.stateNamed(ctx, model.StateOpen)
		if err != nil {
			return nil, err
		}

		moved := historyByCustomer(ticket.ID, now, caller)
		moved.add(model.HistoryState, state.Name, open.Name)
		reopen = &model.Reopening{From: state.ID, To: open.ID, History: moved.entries[0]}
		leftIn = open.Type
	}

	lock, err := s.lockOnAnswer(ctx, caller, ticket, locksAgain, now)
	if err != nil {
		return nil, err
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	updateDue, err := s.updateOwed(ctx, ticket, append(articles, article), leftIn)
	if err != nil {
		return nil, err
	}

	written, entries, err := s.tickets.AddFollowUp(ctx, article, change.entries, reopen, lock, updateDue)
	if err != nil {
		return nil, err
	}

	s.raiseWritten(ctx, caller, ticket.ID, model.EventsOf(entries), written)

	return written, nil
}

// followUpRefused is why a finished ticket takes no answer of its customer's:
// its team takes none, or opens a new ticket for one and takes no tickets any
// more. Nil where it takes one.
func followUpRefused(ticket *model.Ticket, queue *model.Queue) error {
	switch {
	case queue.FollowUp == model.FollowUpReject:
		return apperror.Conflictf("ticket %s is finished, and its team takes no answer to it", ticket.Number).
			WithCode("followUpRejected", ticket.Number)
	case queue.FollowUp == model.FollowUpNewTicket && !queue.Valid:
		return apperror.Conflictf("the team %q takes no tickets any more", queue.Name).
			WithCode("queueRetired", queue.Name)
	default:
		return nil
	}
}

// firstArticleOf is the article a ticket was opened with.
func (s *TicketApplicationService) firstArticleOf(ctx context.Context, ticketID uint) (*model.Article, error) {
	articles, err := s.tickets.Articles(ctx, ticketID)
	if err != nil {
		return nil, err
	}

	if len(articles) == 0 {
		return nil, apperror.NotFound("article", strconv.FormatUint(uint64(ticketID), 10))
	}

	return articles[0], nil
}

// AttachFromPortal keeps a file with an article the caller wrote in a ticket
// they follow - their own words, never an agent's - bounded as every file is.
func (s *TicketApplicationService) AttachFromPortal(
	ctx context.Context,
	caller *Principal,
	ticketID, articleID uint,
	file command.AttachedFile,
) (*model.Attachment, error) {
	ticket, contact, err := s.followed(ctx, caller, ticketID)
	if err != nil {
		return nil, err
	}

	if !contact.Valid {
		return nil, apperror.Conflictf("the contact %q is no longer offered", contact.Name).
			WithCode("contactRetired", contact.Name)
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	author := callerID(caller)

	if author == nil || !slices.ContainsFunc(articles, func(article *model.Article) bool {
		return article.ID == articleID && article.AuthorID != nil && *article.AuthorID == *author
	}) {
		return nil, apperror.NotFound("article", strconv.FormatUint(uint64(articleID), 10))
	}

	now := s.now().UTC()

	attachment, err := boundedAttachment(ticket.ID, articleID, file)
	if err != nil {
		return nil, err
	}

	change := historyByCustomer(ticket.ID, now, caller)
	change.add(model.HistoryAttachment, "", attachment.Filename)

	return s.tickets.AddAttachment(ctx, attachment, now, change.entries)
}

// contactOf is the contact the caller signs in to the portal as, nil for an
// account that signs in as none.
func (s *TicketApplicationService) contactOf(ctx context.Context, caller *Principal) (*model.Contact, error) {
	id := callerID(caller)
	if id == nil {
		return nil, nil
	}

	contact, err := s.contacts.GetByUserID(ctx, *id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	return contact, err
}

// portalContact is the contact the caller opens tickets as, refused where there
// is none, or where it is no longer offered: reading what it followed goes on,
// adding to it does not.
func (s *TicketApplicationService) portalContact(ctx context.Context, caller *Principal) (*model.Contact, error) {
	contact, err := s.contactOf(ctx, caller)
	if err != nil {
		return nil, err
	}

	if contact == nil {
		return nil, apperror.Conflictf("this account signs in to the portal as no contact").
			WithCode("portalNeedsAContact")
	}

	if !contact.Valid {
		return nil, apperror.Conflictf("the contact %q is no longer offered", contact.Name).
			WithCode("contactRetired", contact.Name)
	}

	return contact, nil
}

// followed reads a ticket the caller follows as a contact, with the contact,
// and answers "not found" for any other - as a ticket in a queue an agent does
// not reach is answered.
func (s *TicketApplicationService) followed(
	ctx context.Context,
	caller *Principal,
	id uint,
) (*model.Ticket, *model.Contact, error) {
	if id == 0 {
		return nil, nil, apperror.InvalidFields("id")
	}

	notFound := apperror.NotFound("ticket", strconv.FormatUint(uint64(id), 10))

	contact, err := s.contactOf(ctx, caller)
	if err != nil {
		return nil, nil, err
	}

	if contact == nil {
		return nil, nil, notFound
	}

	ticket, err := s.tickets.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	if !contact.Follows(ticket) {
		return nil, nil, notFound
	}

	return ticket, contact, nil
}

// asPortalTickets is the tickets as the contact is shown them.
func (s *TicketApplicationService) asPortalTickets(
	ctx context.Context,
	contact *model.Contact,
	tickets []*model.Ticket,
	states []*model.TicketState,
) ([]PortalTicket, error) {
	contacts, _, err := s.CustomerNames(ctx, tickets)
	if err != nil {
		return nil, err
	}

	priorities, err := s.priorities.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	shown := make([]PortalTicket, 0, len(tickets))

	for _, ticket := range tickets {
		entry := PortalTicket{
			ID: ticket.ID, Number: ticket.Number, Title: ticket.Title,
			CreatedAt: ticket.CreatedAt, UpdatedAt: ticket.UpdatedAt, ClosedAt: ticket.ClosedAt,
		}

		for _, state := range states {
			if state.ID == ticket.StateID {
				entry.State, entry.StateType, entry.StateIcon = state.Name, state.Type, state.Icon
			}
		}

		entry.Answerable = contact.Valid && entry.StateType != model.StateTypeMerged &&
			!(slices.Contains(model.FinishedStateTypes(), entry.StateType) &&
				slices.ContainsFunc(queues, func(queue *model.Queue) bool {
					return queue.ID == ticket.QueueID && followUpRefused(ticket, queue) != nil
				}))

		for _, priority := range priorities {
			if priority.ID == ticket.PriorityID {
				entry.Priority, entry.PriorityIcon = priority.Name, priority.Icon
			}
		}

		if ticket.ContactID != nil {
			entry.ContactName = contacts[*ticket.ContactID]
		}

		shown = append(shown, entry)
	}

	return shown, nil
}
