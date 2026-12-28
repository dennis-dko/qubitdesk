package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// OutgoingServer answers the server the installation's mail goes out through,
// its password opened.
type OutgoingServer func(ctx context.Context) (model.OutgoingMail, error)

// maxAddressList bounds what an answer's To, Cc or Bcc may hold, as the article
// keeps them.
const maxAddressList = 2000

// WithOutgoing attaches the outgoing server. Optional: without it an answer by
// mail is refused, as it is while no server is set up.
func (s *TicketApplicationService) WithOutgoing(server OutgoingServer) *TicketApplicationService {
	s.outgoing = server

	return s
}

// readyToSend readies an agent's article to go out by mail: to the addresses
// given, from the address of the ticket's queue or, where that has none, the
// outgoing server's own; under a
// subject carrying the ticket's number behind the hook, which is how an answer
// to it finds the ticket again; as an answer to the last message the customer
// sent, so that their mail keeps the conversation together; shown to the
// customer, because it is written to them; and put into the outbox, due at
// once. Without a server to send through it is refused, rather than kept to
// wait for one nobody may ever set up.
//
// An article that forwards another goes under "Fwd:" and that article's
// subject, answers nothing, because it starts a conversation of its own, and is
// shown to the customer only where the agent says so, because a forward is
// mostly to somebody else.
func (s *TicketApplicationService) readyToSend(
	ctx context.Context,
	ticket *model.Ticket,
	article *model.Article,
	cmd command.AddArticleCommand,
	forwarded *model.Article,
	now time.Time,
) error {
	var server model.OutgoingMail

	if s.outgoing != nil {
		var err error
		if server, err = s.outgoing(ctx); err != nil {
			return err
		}
	}

	if !server.Sends() {
		return apperror.Invalidf("no mail server is set up to send through").WithCode("mailServerMissing")
	}

	var invalid []string

	// Refused as the recipient rather than as "to", which names the end of a
	// period wherever a refusal says which field it was.
	to, ok := addressList(valueOf(cmd.To))
	if !ok || to == "" {
		invalid = append(invalid, "recipient")
	}

	cc, ok := addressList(valueOf(cmd.Cc))
	if !ok {
		invalid = append(invalid, "cc")
	}

	bcc, ok := addressList(valueOf(cmd.Bcc))
	if !ok {
		invalid = append(invalid, "bcc")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	queue, err := s.queues.GetByID(ctx, ticket.QueueID)
	if err != nil {
		return err
	}

	sender, err := queueSender(ctx, s.addresses, queue)
	if err != nil {
		return err
	}

	from := sendingFrom(sender, server)

	var answered *model.Article

	subject := article.Subject

	if forwarded == nil {
		if answered, err = s.lastHeard(ctx, ticket.ID); err != nil {
			return err
		}

		article.CustomerVisible = true
	} else if subject == "" {
		subject = forwardSubject(forwarded, ticket)
	}

	hook, err := ticketHook(ctx, s.config)
	if err != nil {
		return err
	}

	article.From, article.To, article.Cc = from.String(), to, cc
	article.Subject = hooked(hook, subject, answered, ticket)
	article.MessageID = newMessageID(ticket.Number, from.Address)

	if answered != nil {
		article.InReplyTo = answered.MessageID
	}

	due := now
	article.Sending = &model.ArticleSending{Bcc: bcc, NextAttemptAt: &due}

	return nil
}

// lastHeard is the last message the customer sent into a ticket by mail, which
// an answer answers; none where nothing arrived by mail.
func (s *TicketApplicationService) lastHeard(ctx context.Context, ticketID uint) (*model.Article, error) {
	articles, err := s.tickets.Articles(ctx, ticketID)
	if err != nil {
		return nil, err
	}

	for i := len(articles) - 1; i >= 0; i-- {
		if articles[i].Sender == model.SenderCustomer && articles[i].MessageID != "" {
			return articles[i], nil
		}
	}

	return nil, nil
}

// WithSystemAddresses attaches the system addresses: what a queue sends from,
// which of them a message is written to, and which are the installation's own.
// Optional: without them answers go out from the outgoing server's own address
// and every message lands in its mailbox's queue.
func (s *TicketApplicationService) WithSystemAddresses(
	addresses repository.SystemAddressRepository,
) *TicketApplicationService {
	s.addresses = addresses

	return s
}

// systemAddresses are every system address there is, none where nothing reads
// them.
func (s *TicketApplicationService) systemAddresses(ctx context.Context) ([]*model.SystemAddress, error) {
	if s.addresses == nil {
		return nil, nil
	}

	return s.addresses.GetAll(ctx)
}

// queueSender is the system address a queue sends from, as a From is written
// with it, or nothing where it names none, the one it names is gone, or nothing
// reads the addresses.
func queueSender(
	ctx context.Context, addresses repository.SystemAddressRepository, queue *model.Queue,
) (model.MailAddress, error) {
	if addresses == nil || queue == nil || queue.SystemAddressID == nil {
		return model.MailAddress{}, nil
	}

	address, err := addresses.GetByID(ctx, *queue.SystemAddressID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return model.MailAddress{}, nil
	}

	if err != nil {
		return model.MailAddress{}, err
	}

	return address.Sender(), nil
}

// sendingFrom is the address mail about a ticket goes out from: the system
// address its queue sends from, under the name beside it, or the outgoing
// server's own where the queue names none.
func sendingFrom(sender model.MailAddress, server model.OutgoingMail) model.MailAddress {
	if sender.Address == "" {
		return model.MailAddress{Address: server.From}
	}

	return sender
}

// forwardSubject is what an article forwarding another goes out under where
// nothing else is written: "Fwd:" and the forwarded article's subject, or the
// ticket's title where it has none.
func forwardSubject(forwarded *model.Article, ticket *model.Ticket) string {
	subject := forwarded.Subject
	if subject == "" {
		subject = ticket.Title
	}

	if strings.HasPrefix(strings.ToLower(subject), "fwd:") {
		return subject
	}

	return "Fwd: " + subject
}

// forwarding is the article of the ticket's a request forwards, none where it
// forwards none, and the files it is written with: those it was given, and the
// forwarded article's, read whole from where they are kept rather than sent again.
// A picture of that article's text goes along only where the forward shows it: one
// taken out of the quote is one whoever forwards it does not want to pass on, and
// nothing on their screen would say that it went. Only mail forwards.
func (s *TicketApplicationService) forwarding(
	ctx context.Context,
	ticketID uint,
	cmd command.AddArticleCommand,
) (*model.Article, []command.AttachedFile, error) {
	if cmd.Forwards == nil {
		return nil, cmd.Files, nil
	}

	if strings.TrimSpace(valueOf(cmd.Channel)) != string(model.ChannelEmail) {
		return nil, nil, apperror.InvalidFields("forwards")
	}

	forwarded, err := s.articleOf(ctx, ticketID, *cmd.Forwards)
	if err != nil {
		return nil, nil, err
	}

	kept, err := s.tickets.Attachments(ctx, ticketID)
	if err != nil {
		return nil, nil, err
	}

	files, shown := slices.Clone(cmd.Files), picturesOf(cmd.BodyHTML)

	for _, listed := range kept {
		if listed.ArticleID != forwarded.ID || (listed.ContentID != "" && !slices.Contains(shown, listed.ContentID)) {
			continue
		}

		file, err := s.tickets.Attachment(ctx, listed.ID)
		if err != nil {
			return nil, nil, err
		}

		files = append(files, command.AttachedFile{
			Name: file.Filename, Type: file.ContentType, ContentID: file.ContentID, Content: file.Content,
		})
	}

	return forwarded, files, nil
}

// hooked is the subject an answer goes out under: the one written, or "Re:" and
// the customer's own, or the ticket's title - and in any case the ticket's number
// behind the hook, which is what an answer to it is found by.
func hooked(hook, subject string, answered *model.Article, ticket *model.Ticket) string {
	if subject == "" {
		subject = ticket.Title
		if answered != nil && answered.Subject != "" {
			subject = answered.Subject
		}

		if !strings.HasPrefix(strings.ToLower(subject), "re:") {
			subject = "Re: " + subject
		}
	}

	if hookedNumber(subject, hook, defaultTicketHook) != "" {
		return subject
	}

	return subject + " [" + hook + ticket.Number + "]"
}

// addressList reads addresses as somebody typed them, comma separated, and
// writes them the way an article keeps them; empty for none, and not ok where
// one cannot be read or the list is longer than an article keeps.
func addressList(raw string) (string, bool) {
	if strings.TrimSpace(raw) == "" {
		return "", true
	}

	parsed, err := mail.ParseAddressList(raw)
	if err != nil {
		return "", false
	}

	written := make([]string, 0, len(parsed))

	for _, address := range parsed {
		if !validEmail(address.Address) || len(address.Address) > model.MaxEmailLength {
			return "", false
		}

		written = append(written, model.MailAddress{Name: address.Name, Address: address.Address}.String())
	}

	list := strings.Join(written, ", ")

	return list, len(list) <= maxAddressList
}

// newMessageID is an id no other message carries: the ticket's number, so that
// it reads as the ticket's in a header, and sixteen random hex digits, at the
// domain of the address it goes out from.
func newMessageID(number, from string) string {
	random := make([]byte, 8)
	_, _ = rand.Read(random)

	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 && at < len(from)-1 {
		domain = from[at+1:]
	}

	return number + "." + hex.EncodeToString(random) + "@" + domain
}

// envelopeFrom is the bare address a message is handed to the server from: the
// one its From names, without the name written beside it.
func envelopeFrom(from string) (string, error) {
	address, err := mail.ParseAddress(from)
	if err != nil {
		return "", err
	}

	return address.Address, nil
}
