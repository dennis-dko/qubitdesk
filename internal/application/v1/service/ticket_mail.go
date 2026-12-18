package service

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketHook is what a ticket's number stands behind in a subject, as KIX18's
// and OTRS's Ticket::Hook writes it: "[Ticket#2026112300000001]". An answer is
// found by its number only behind the hook, because a subject carries other
// long numbers - an order, an invoice - and one of them must not put a stranger's
// message into somebody's ticket.
const TicketHook = "Ticket#"

// hookedNumber finds a ticket's number behind the hook in a subject.
var hookedNumber = regexp.MustCompile(`(?i)` + regexp.QuoteMeta(TicketHook) + `(\d{16})`)

// What a message that arrived did.
const (
	MailOpened   = "opened"
	MailAnswered = "answered"
	MailKnown    = "known"
	MailOwn      = "own"
)

// aCustomerByMail is who writes a message that arrives: a customer whom no
// account stands for. Not the application, whose own changes the automation
// does not hear - a ticket that arrived by mail is the customer's doing, and
// KIX18's event-based jobs run for it as they do for one opened in the portal.
func aCustomerByMail() *Principal { return &Principal{} }

// Receive writes a message that arrived through a mailbox into the tickets, as
// KIX18's and OTRS's postmaster does, and says what it did:
//
//   - A message whose id an article already has is known, and written once.
//   - One from an address of the installation's own - every queue's, and those
//     own names - is its own come back, a bounce or a loop between two
//     mailboxes, and is not written.
//   - One answering an article - its In-Reply-To or a References id naming one -
//     or carrying a ticket's number behind the hook in its subject is that
//     ticket's customer's answer, written as the portal writes one.
//   - Anything else opens a ticket for the contact the sender's address belongs
//     to where one does: in the queue whose address it was written to, or else
//     in queueID, the mailbox's queue - see mailQueue.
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

	// A copy, because the caller hands the same addresses to every message of a
	// reading.
	own = slices.Clone(own)
	for _, queue := range queues {
		if queue.Email != "" {
			own = append(own, queue.Email)
		}
	}

	if slices.ContainsFunc(own, func(address string) bool { return strings.EqualFold(address, mail.From.Address) }) {
		return MailOwn, nil
	}

	contact, err := s.contacts.GetByEmail(ctx, mail.From.Address)
	if apperror.KindOf(err) == apperror.KindNotFound || mail.From.Address == "" {
		contact = nil
	} else if err != nil {
		return "", err
	}

	article := s.mailArticle(mail, contact)
	caller := aCustomerByMail()

	answered, err := s.answeredTicket(ctx, mail)
	if err != nil {
		return "", err
	}

	var written *model.Article

	outcome := MailAnswered

	if answered != nil {
		if written, err = s.answerAsCustomer(ctx, caller, answered, contact, article); err != nil {
			return "", err
		}

		if written.TicketID != answered.ID {
			outcome = MailOpened
		}
	} else {
		queue, err := mailQueue(queues, mail, queueID)
		if err != nil {
			return "", err
		}

		opened, err := s.openForCustomer(ctx, caller, contact, queue, article, mailTitle(mail))
		if err != nil {
			return "", err
		}

		if written, err = s.firstArticleOf(ctx, opened.ID); err != nil {
			return "", err
		}

		outcome = MailOpened
	}

	for _, file := range mail.Files {
		attachment, err := boundedAttachment(written.TicketID, written.ID,
			command.AttachedFile{Name: file.Name, Type: file.ContentType, Content: file.Content})
		if err != nil {
			continue
		}

		change := historyByCustomer(written.TicketID, written.CreatedAt, caller)
		change.add(model.HistoryAttachment, "", attachment.Filename)

		if _, err := s.tickets.AddAttachment(ctx, attachment, written.CreatedAt, change.entries); err != nil {
			return "", err
		}
	}

	return outcome, nil
}

// mailArticle is the article a message is written as: the customer's, shown to
// them, with what its header said within the columns that keep it.
func (s *TicketApplicationService) mailArticle(mail *model.InboundMail, contact *model.Contact) *model.Article {
	body := mail.Body
	if len(mail.Cut) > 0 {
		body += "\n\n" + strings.Join(mail.Cut, ", ") + ": ✂"
	}

	article := &model.Article{
		Sender: model.SenderCustomer, Channel: model.ChannelEmail, CustomerVisible: true,
		Subject: cut(mail.Subject, model.MaxTicketTitleLength), Body: strings.TrimSpace(body),
		From: cut(mail.From.String(), maxArticleFrom), To: cut(model.AddressList(mail.To), maxArticleAddresses),
		Cc: cut(model.AddressList(mail.Cc), maxArticleAddresses), MessageID: cut(mail.MessageID, maxArticleMessageID),
		InReplyTo: cut(mail.InReplyTo, maxArticleMessageID), CreatedAt: s.now().UTC(),
	}

	if contact != nil {
		id := contact.ID
		article.ContactID = &id
	}

	return article
}

// What an article keeps of a message's header, as its columns hold it.
const (
	maxArticleFrom      = 500
	maxArticleAddresses = 2000
	maxArticleMessageID = 255
)

// answeredTicket is the ticket a message answers: the one whose article its
// In-Reply-To or one of its References names - the latest first - or the one
// whose number stands behind the hook in its subject; none where neither does.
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

		return s.tickets.GetByID(ctx, article.TicketID)
	}

	if found := hookedNumber.FindStringSubmatch(mail.Subject); found != nil {
		ticket, err := s.tickets.GetByNumber(ctx, found[1])
		if apperror.KindOf(err) == apperror.KindNotFound {
			return nil, nil
		}

		return ticket, err
	}

	return nil, nil
}

// mailQueue is the queue a new ticket from a message lands in, as OTRS's
// postmaster sorts by the system address a message was written to: the first
// queue still taking tickets whose address its To names, then its Cc - so a
// message reaches the team it was written to whichever mailbox fetched it -
// and otherwise queueID, the mailbox's. That one is refused where it is
// retired, rather than a ticket being put where nobody works any more; a
// retired queue's address only leaves the message to the mailbox.
func mailQueue(queues []*model.Queue, mail *model.InboundMail, queueID uint) (*model.Queue, error) {
	for _, recipient := range slices.Concat(mail.To, mail.Cc) {
		for _, queue := range queues {
			if queue.Valid && queue.Email != "" && strings.EqualFold(queue.Email, recipient.Address) {
				return queue, nil
			}
		}
	}

	index := slices.IndexFunc(queues, func(queue *model.Queue) bool { return queue.ID == queueID })
	if index < 0 {
		return nil, apperror.NotFound("queue", strconv.FormatUint(uint64(queueID), 10))
	}

	queue := queues[index]
	if !queue.Valid {
		return nil, apperror.Conflictf("the queue %q takes no tickets any more", queue.Name).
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
