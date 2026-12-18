package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/mail"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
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

// readyToSend readies an agent's article to go out by mail, as KIX18's and
// OTRS's article send does: to the addresses given, from the address of the
// ticket's queue or, where that has none, the outgoing server's own; under a
// subject carrying the ticket's number behind the hook, which is how an answer
// to it finds the ticket again; as an answer to the last message the customer
// sent, so that their mail keeps the conversation together; shown to the
// customer, because it is written to them; and put into the outbox, due at
// once. Without a server to send through it is refused, rather than kept to
// wait for one nobody may ever set up.
func (s *TicketApplicationService) readyToSend(
	ctx context.Context,
	ticket *model.Ticket,
	article *model.Article,
	cmd command.AddArticleCommand,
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

	from := model.MailAddress{Name: queue.Name, Address: queue.Email}
	if queue.Email == "" {
		from = model.MailAddress{Address: server.From}
	}

	answered, err := s.lastHeard(ctx, ticket.ID)
	if err != nil {
		return err
	}

	article.From, article.To, article.Cc = from.String(), to, cc
	article.CustomerVisible = true
	article.Subject = hooked(article.Subject, answered, ticket)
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

// hooked is the subject an answer goes out under: the one written, or "Re:" and
// the customer's own, or the ticket's title - and in any case the ticket's number
// behind the hook, which is what an answer to it is found by.
func hooked(subject string, answered *model.Article, ticket *model.Ticket) string {
	if subject == "" {
		subject = ticket.Title
		if answered != nil && answered.Subject != "" {
			subject = answered.Subject
		}

		if !strings.HasPrefix(strings.ToLower(subject), "re:") {
			subject = "Re: " + subject
		}
	}

	if hookedNumber.MatchString(subject) {
		return subject
	}

	return subject + " [" + TicketHook + ticket.Number + "]"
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
