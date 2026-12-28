package service

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// defaultTicketHook is the hook every installation starts with, Ticket::Hook's
// default. A message coming back is found behind it as well as behind the
// installation's own, because the answers sent before the hook was changed
// carry it.
const defaultTicketHook = "Ticket#"

// ticketHook is what a ticket's number stands behind in a subject and on paper,
// as the screen writes it: the installation's Ticket::Hook and
// Ticket::HookDivider - "[Ticket#2026112300000001]" as an installation starts,
// "[Case#: ...]" where it calls a ticket a case. The screen said the
// installation's word while the mail said Ticket#, until the mail asked the
// option too.
func ticketHook(ctx context.Context, config ConfigReader) (string, error) {
	if config == nil {
		hook, _ := model.ConfigOptionNamed(model.ConfigTicketHook)
		divider, _ := model.ConfigOptionNamed(model.ConfigTicketHookDivider)

		return hook.Default + divider.Default, nil
	}

	hook, err := config.String(ctx, model.ConfigTicketHook)
	if err != nil {
		return "", err
	}

	divider, err := config.String(ctx, model.ConfigTicketHookDivider)
	if err != nil {
		return "", err
	}

	return hook + divider, nil
}

// hookedNumber is a ticket's number behind one of the hooks in a subject, case
// aside, or "". An answer is found by its number only behind a hook, because a
// subject carries other long numbers - an order, an invoice - and one of them
// must not put a stranger's message into somebody's ticket. A hook is the
// installation's word, so it is quoted into the pattern and compiled here,
// where a pattern that would not compile is passed over rather than panicked
// on.
func hookedNumber(subject string, hooks ...string) string {
	for _, hook := range hooks {
		if hook == "" {
			continue
		}

		pattern, err := regexp.Compile(`(?i)` + regexp.QuoteMeta(hook) + `(\d{16})`)
		if err != nil {
			continue
		}

		if found := pattern.FindStringSubmatch(subject); found != nil {
			return found[1]
		}
	}

	return ""
}

// What a message that arrived did.
const (
	MailOpened   = "opened"
	MailAnswered = "answered"
	MailKnown    = "known"
	MailOwn      = "own"

	// MailRejected is an answer to a finished ticket whose queue takes none, the
	// sender told so.
	MailRejected = "rejected"

	// MailIgnored is a message a mail filter left untaken.
	MailIgnored = "ignored"
)

// MailFilters decide what becomes of a message that arrives, before anything
// of it is written.
type MailFilters interface {
	Verdict(ctx context.Context, message *model.InboundMail) (MailVerdict, error)
}

// WithMailFilters attaches the mail filters. Optional: without them every
// message is taken in as it is.
func (s *TicketApplicationService) WithMailFilters(filters MailFilters) *TicketApplicationService {
	s.filters = filters

	return s
}

// aCustomerByMail is who writes a message that arrives: a customer whom no
// account stands for. Not the application, whose own changes the automation
// does not hear - a ticket that arrived by mail is the customer's doing, and
// QubitDesk's event-based jobs run for it as they do for one opened in the portal.
func aCustomerByMail() *Principal { return &Principal{} }

// Receive writes a message that arrived through a mailbox into the tickets, and
// says what it did:
//
//   - A message whose id an article already has is known, and written once.
//   - One from an address of the installation's own - every queue's, and those
//     own names - is its own come back, a bounce or a loop between two
//     mailboxes, and is not written.
//   - One answering an article - its In-Reply-To or a References id naming one -
//     or carrying a ticket's number behind the hook in its subject is that
//     ticket's customer's answer, written as the portal writes one.
//   - Anything else opens a ticket for the contact the sender's address belongs
//     to - made for them where nobody knew it, see senderContact: in the queue
//     whose address it was written to, or else in queueID, the mailbox's
//     queue - see mailQueue.
//
// The files it carried are kept with its article, and what was cut for being
// larger than an article keeps is named at the end of the text.
func (s *TicketApplicationService) Receive(
	ctx context.Context,
	mail *model.InboundMail,
	queueID uint,
	own []string,
) (string, error) {
	if mail.MessageID != "" {
		if _, err := s.tickets.ArticleByMessageID(ctx, mail.MessageID); err == nil {
			return MailKnown, nil
		} else if apperror.KindOf(err) != apperror.KindNotFound {
			return "", err
		}
	}

	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return "", err
	}

	addresses, err := s.systemAddresses(ctx)
	if err != nil {
		return "", err
	}

	// A copy, because the caller hands the same addresses to every message of a
	// reading. Every system address is the installation's own, a retired one
	// as well: what comes from it was sent from here.
	own = slices.Clone(own)
	for _, address := range addresses {
		own = append(own, address.Address)
	}

	if slices.ContainsFunc(own, func(address string) bool { return strings.EqualFold(address, mail.From.Address) }) {
		return MailOwn, nil
	}

	verdict, err := s.filtered(ctx, mail)
	if err != nil {
		return "", err
	}

	if verdict.Set.Ignore {
		return MailIgnored, nil
	}

	contact, err := s.filteredContact(ctx, verdict.Set.ContactID)
	if err != nil {
		return "", err
	}

	if contact == nil {
		if contact, err = s.senderContact(ctx, mail); err != nil {
			return "", err
		}
	}

	article := s.mailArticle(mail, contact)
	article.Files = placed(filesOf(mail), richtext.Parse(article.BodyHTML).Pictures())

	caller := aCustomerByMail()

	answered, err := s.answeredTicket(ctx, mail)
	if err != nil {
		return "", err
	}

	// The ticket the message landed in.
	var ticketID uint

	outcome := MailAnswered

	if answered != nil {
		written, err := s.answerAsCustomer(ctx, caller, answered, contact, article)
		if err != nil {
			if detail, coded := apperror.Detail(err); coded && detail.Code == "followUpRejected" && !mail.Automatic {
				told, tellErr := s.tellTheRejection(ctx, answered, mail)
				if tellErr != nil {
					return "", fmt.Errorf("the rejection of an answer to a finished ticket: %w", tellErr)
				}

				if told {
					return MailRejected, nil
				}
			}

			return "", err
		}

		if ticketID = written.TicketID; ticketID != answered.ID {
			outcome = MailOpened
		}
	} else {
		queue := filteredQueue(queues, verdict.Set.QueueID)
		if queue == nil {
			if queue, err = mailQueue(queues, addresses, mail, queueID); err != nil {
				return "", err
			}
		}

		opened, err := s.openForCustomer(ctx, caller, contact, queue, article, mailTitle(mail), verdict.Set)
		if err != nil {
			return "", err
		}

		ticketID, outcome = opened.ID, MailOpened
	}

	if outcome == MailOpened && !mail.Automatic {
		if err := s.answerWithReceipt(ctx, ticketID, mail); err != nil {
			return "", fmt.Errorf("the receipt for the ticket the message opened: %w", err)
		}
	}

	return outcome, nil
}

// filesOf are the files a message carried, as its article keeps them: written
// with it, so that a message is taken in whole or not at all - one read again
// is known by its article, whatever became of its files. One with nothing in
// it is left out.
func filesOf(mail *model.InboundMail) []*model.Attachment {
	files := make([]*model.Attachment, 0, len(mail.Files))

	for _, file := range mail.Files {
		attachment, err := boundedAttachment(0, 0,
			command.AttachedFile{Name: file.Name, Type: file.ContentType, ContentID: file.ContentID, Content: file.Content})
		if err == nil {
			files = append(files, attachment)
		}
	}

	return files
}

// answerWithReceipt answers a customer whose message by mail opened a ticket
// with the receipt of the ticket's queue, as an answer by mail the application
// writes: to their address alone, under "Re:" and their subject behind the
// ticket's hook, as the answer to their message, its placeholders filled for
// the ticket and the queue. It answers the ticket for nothing - neither its
// first answer nor the next one owed - because nobody wrote it. Nothing goes
// where the queue has no receipt, no server sends, the sender gave no address,
// or the address has been sent MaxAutomaticMailsPerDay automatic messages in
// the last day, which is what stops two help desks answering each other.
func (s *TicketApplicationService) answerWithReceipt(ctx context.Context, ticketID uint, mail *model.InboundMail) error {
	ticket, err := s.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return err
	}

	queue, err := s.queues.GetByID(ctx, ticket.QueueID)
	if err != nil {
		return err
	}

	_, err = s.answerAutomatically(ctx, ticket, queue, mail, queue.AutoReply, queue.AutoReplyHTML)

	return err
}

// tellTheRejection tells the sender of an answer to a finished ticket that its
// queue takes none, with the queue's rejection, kept in the finished ticket; it
// answers whether it told them, as the receipt goes and goes not.
func (s *TicketApplicationService) tellTheRejection(
	ctx context.Context,
	ticket *model.Ticket,
	mail *model.InboundMail,
) (bool, error) {
	queue, err := s.queues.GetByID(ctx, ticket.QueueID)
	if err != nil {
		return false, err
	}

	return s.answerAutomatically(ctx, ticket, queue, mail, queue.FollowUpRejection, queue.FollowUpRejectionHTML)
}

// answerAutomatically answers a message with a text of the queue's, as the
// application: by mail to the sender's address alone, under "Re:" and their
// subject behind the ticket's hook, as the answer to their message, the text's
// placeholders filled for the ticket and the queue, and formatted where somebody
// formatted it, which markup then holds. It answers the ticket for
// nothing - neither its first answer nor the next one owed - because nobody
// wrote it. Nothing goes where the text is empty, no server sends, the sender
// gave no address, or the address has been sent MaxAutomaticMailsPerDay
// automatic messages in the last day, which is what stops two help desks
// answering each other; it answers whether something went.
func (s *TicketApplicationService) answerAutomatically(
	ctx context.Context,
	ticket *model.Ticket,
	queue *model.Queue,
	mail *model.InboundMail,
	words, markup string,
) (bool, error) {
	if words == "" || s.outgoing == nil {
		return false, nil
	}

	server, err := s.outgoing(ctx)
	if err != nil || !server.Sends() {
		return false, err
	}

	to := strings.ToLower(strings.TrimSpace(mail.From.Address))
	if !validEmail(to) {
		return false, nil
	}

	now := s.now().UTC()

	sent, err := s.tickets.AutomaticMailsTo(ctx, to, now.Add(-24*time.Hour))
	if err != nil || sent >= model.MaxAutomaticMailsPerDay {
		return false, err
	}

	refs := MacroReferences{
		Catalog:   TicketCatalogRepositories{States: s.states, Priorities: s.priorities, Types: s.types},
		Customers: TicketCustomerRepositories{Contacts: s.contacts, Organisations: s.organisations},
		Queues:    s.queues, Users: s.users, Fields: s.fields,
	}

	around, _, err := surroundingsOf(ctx, refs, ticket)
	if err != nil {
		return false, err
	}

	sender, err := queueSender(ctx, s.addresses, queue)
	if err != nil {
		return false, err
	}

	hook, err := ticketHook(ctx, s.config)
	if err != nil {
		return false, err
	}

	ticketWords := around.words("")
	body, bodyHTML := filledText(words, markup, func(text string) string {
		return fillPlaceholders(text, ticketWords, writing{}, queue, sender)
	})

	from := sendingFrom(sender, server)
	receipt := &model.Article{
		TicketID: ticket.ID, Sender: model.SenderSystem, Channel: model.ChannelEmail, CustomerVisible: true,
		Subject: hooked(hook, "", &model.Article{Subject: mail.Subject}, ticket),
		Body:    body, BodyHTML: bodyHTML,
		From: from.String(), To: to, MessageID: newMessageID(ticket.Number, from.Address),
		InReplyTo: mail.MessageID, CreatedAt: now, Sending: &model.ArticleSending{NextAttemptAt: &now},
	}

	change := historyBySystem(ticket.ID, now)
	change.add(model.HistoryArticle, "", string(model.ChannelEmail))

	if _, err = s.tickets.AddArticle(ctx, receipt, change.entries, nil, false, ticket.UpdateDue); err != nil {
		return false, err
	}

	return true, nil
}

// mailArticle is the article a message is written as: the customer's, shown to
// them, with what its header said within the columns that keep it.
func (s *TicketApplicationService) mailArticle(mail *model.InboundMail, contact *model.Contact) *model.Article {
	body, markup := mail.Body, mail.BodyHTML
	if len(mail.Cut) > 0 {
		body, markup = notedText(body, markup, strings.Join(mail.Cut, ", ")+": ✂")
	}

	article := &model.Article{
		Sender: model.SenderCustomer, Channel: model.ChannelEmail, CustomerVisible: true,
		Subject: cut(mail.Subject, model.MaxTicketTitleLength), Body: body, BodyHTML: markup,
		From: cut(mail.From.String(), maxArticleFrom), To: cut(model.AddressList(mail.To), maxArticleAddresses),
		Cc: cut(model.AddressList(mail.Cc), maxArticleAddresses), MessageID: mail.MessageID,
		InReplyTo: mail.InReplyTo, CreatedAt: s.now().UTC(),
	}

	if contact != nil {
		id := contact.ID
		article.ContactID = &id
	}

	return article
}

// filtered is what the mail filters make of a message, nothing where none are
// attached.
func (s *TicketApplicationService) filtered(ctx context.Context, mail *model.InboundMail) (MailVerdict, error) {
	if s.filters == nil {
		return MailVerdict{}, nil
	}

	return s.filters.Verdict(ctx, mail)
}

// filteredContact is the contact a mail filter chose, while it is there and
// still offered; nil otherwise, for the sender's own to be found.
func (s *TicketApplicationService) filteredContact(ctx context.Context, id *uint) (*model.Contact, error) {
	if id == nil {
		return nil, nil
	}

	contact, err := s.contacts.GetByID(ctx, *id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if !contact.Valid {
		return nil, nil
	}

	return contact, nil
}

// filteredQueue is the queue a mail filter chose, while it still takes tickets;
// nil otherwise, for the message's own addresses and its mailbox to decide.
func filteredQueue(queues []*model.Queue, id *uint) *model.Queue {
	if id == nil {
		return nil
	}

	for _, queue := range queues {
		if queue.ID == *id && queue.Valid {
			return queue
		}
	}

	return nil
}

// senderContact is the contact a message's sender is: the one their address
// belongs to, or - for a person nobody knew - one made for them, under the name
// their message gives or else their address, at the organisation whose domains
// take the address. A program is made none: a bounce or a notice writes from an
// address no person answers at, and a contact is a person tickets come from.
// Nil where the message names no sender, or none a contact can be kept for.
func (s *TicketApplicationService) senderContact(ctx context.Context, mail *model.InboundMail) (*model.Contact, error) {
	address := normalizeEmail(mail.From.Address)
	if address == "" {
		return nil, nil
	}

	contact, err := s.contacts.GetByEmail(ctx, address)
	if err == nil {
		return contact, nil
	}

	if apperror.KindOf(err) != apperror.KindNotFound {
		return nil, err
	}

	if mail.Automatic || !validEmail(address) || model.TooLong(address, model.MaxEmailLength) {
		return nil, nil
	}

	organisation, err := organisationOfAddress(ctx, s.organisations, address)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(mail.From.Name)
	if name == "" {
		name = address
	}

	stranger := &model.Contact{Email: address, OrganisationID: organisation, Valid: true, CreatedAt: s.now().UTC()}
	stranger.Rename(cut(name, model.MaxNameLength))

	made, err := s.contacts.Save(ctx, stranger)
	if detail, coded := apperror.Detail(err); coded && detail.Code == "contactEmailTaken" {
		// Somebody added the address a moment ago; theirs is the contact.
		return s.contacts.GetByEmail(ctx, address)
	}

	return made, err
}

// What an article keeps of a message's header, as its columns hold it.
const (
	maxArticleFrom      = 500
	maxArticleAddresses = 2000
)

// answeredTicket is the ticket a message answers: the one whose article its
// In-Reply-To or one of its References names - the latest first - or the one
// whose number stands behind the hook in its subject, or the one that went into
// where it was merged; none where neither does.
func (s *TicketApplicationService) answeredTicket(ctx context.Context, mail *model.InboundMail) (*model.Ticket, error) {
	answered := slices.Clone(mail.References)
	slices.Reverse(answered)

	if mail.InReplyTo != "" {
		answered = append([]string{mail.InReplyTo}, answered...)
	}

	for _, id := range answered {
		article, err := s.tickets.ArticleByMessageID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			continue
		}

		if err != nil {
			return nil, err
		}

		ticket, err := s.tickets.GetByID(ctx, article.TicketID)
		if err != nil {
			return nil, err
		}

		return s.wentOnIn(ctx, ticket)
	}

	hook, err := ticketHook(ctx, s.config)
	if err != nil {
		return nil, err
	}

	if number := hookedNumber(mail.Subject, hook, defaultTicketHook); number != "" {
		ticket, err := s.tickets.GetByNumber(ctx, number)
		if apperror.KindOf(err) == apperror.KindNotFound {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		return s.wentOnIn(ctx, ticket)
	}

	return nil, nil
}

// mailQueue is the queue a new ticket from a message lands in, sorted by the
// address the message was written to: the queue the first system address its
// To names takes mail into, then its Cc - so a message reaches the team it was
// written to whichever mailbox fetched it - where the address is still
// offered and its queue still takes tickets; otherwise queueID, the mailbox's.
// That one is refused where it is retired, rather than a ticket being put
// where nobody works any more; a retired address, or one whose queue is,
// only leaves the message to the mailbox.
func mailQueue(
	queues []*model.Queue, addresses []*model.SystemAddress, mail *model.InboundMail, queueID uint,
) (*model.Queue, error) {
	for _, recipient := range slices.Concat(mail.To, mail.Cc) {
		for _, address := range addresses {
			if !address.Valid || address.QueueID == nil || !strings.EqualFold(address.Address, recipient.Address) {
				continue
			}

			at := slices.IndexFunc(queues, func(queue *model.Queue) bool { return queue.ID == *address.QueueID })
			if at >= 0 && queues[at].Valid {
				return queues[at], nil
			}
		}
	}

	index := slices.IndexFunc(queues, func(queue *model.Queue) bool { return queue.ID == queueID })
	if index < 0 {
		return nil, apperror.NotFound("queue", strconv.FormatUint(uint64(queueID), 10))
	}

	queue := queues[index]
	if !queue.Valid {
		return nil, apperror.Conflictf("the team %q takes no tickets any more", queue.Name).
			WithCode("queueRetired", queue.Name)
	}

	return queue, nil
}

// mailTitle is the title a ticket opened by a message takes: its subject, or
// the first line of its text where it has none, or a dash where it says
// nothing at all.
func mailTitle(mail *model.InboundMail) string {
	title := strings.TrimSpace(mail.Subject)
	if title == "" {
		title, _, _ = strings.Cut(strings.TrimSpace(mail.Body), "\n")
	}

	if title = strings.TrimSpace(title); title == "" {
		return "–"
	}

	return cut(title, model.MaxTicketTitleLength)
}

// cut keeps at most limit characters of a value, whole characters.
func cut(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}

	return string([]rune(value)[:limit])
}
