package service

import (
	"context"
	"fmt"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// demoMail is a message one of the demo's contacts writes by mail: an answer to
// the demo ticket it names by its title's key, or a ticket of its own where it
// names none.
//
// These arrive as the demo is put in, where everything else is spread over the
// days before it. An account starts reading at the moment it is made
// (model.User.ReadUntil), and the demo's one account is made in the same start:
// an hour old, a message would count as read, and a new installation would show
// nobody what a ticket with something new in it looks like.
type demoMail struct {
	contact, answers string
	subject, body    demoText
}

var demoMails = []demoMail{
	{contact: "Lea Hoffmann", answers: "demo.ticket.vpn.title",
		subject: demoText{"demo.mail.router.subject", "The new router is here"},
		body: demoText{"demo.mail.router", "Hello,\n\nthe new router is connected, and the VPN has held without " +
			"the cable for an hour now. Could you have a look at the logs tomorrow, just to be sure?\n\n" +
			"Kind regards\nLea Hoffmann"}},
	{contact: "Mia Schulz",
		subject: demoText{"demo.mail.drawings.subject", "The drawings open as read-only"},
		body: demoText{"demo.mail.drawings", "Hello,\n\nsince this morning I can only open the drawings on the " +
			"shared drive as read-only. My colleagues can still save theirs. Could you have a look?\n\n" +
			"Kind regards\nMia Schulz"}},
}

// seedMail hands the demo's messages to what a mailbox hands its own to, so that
// they are written as any customer's are: the answer finds its ticket by the
// number behind the hook in its subject and opens it again, and the other
// message opens a ticket as unsorted as every message's is.
func (s *DemoService) seedMail(
	ctx context.Context,
	caller *Principal,
	t i18n.Translator,
	desk *model.Queue,
	contacts map[string]*model.Contact,
	tickets map[string]uint,
	summary *DemoSummary,
) error {
	arriving := s.tickets.At(s.now)

	for _, mail := range demoMails {
		from := contacts[mail.contact]
		subject := mail.subject.in(t)

		if mail.answers != "" {
			answered, err := s.tickets.GetTicket(ctx, caller, tickets[mail.answers])
			if err != nil {
				return fmt.Errorf("finding the ticket the message %s answers: %w", mail.subject.key, err)
			}

			subject = defaultTicketHook + answered.Number + " " + subject
		}

		outcome, err := arriving.Receive(ctx, &model.InboundMail{
			From:      model.MailAddress{Name: from.Name, Address: from.Email},
			To:        []model.MailAddress{{Name: desk.Name, Address: "service@qubitdesk.example"}},
			Subject:   subject,
			MessageID: mail.subject.key + "." + from.Email,
			Body:      mail.body.in(t),
		}, desk.ID, nil)
		if err != nil {
			return fmt.Errorf("taking in the message %s: %w", mail.subject.key, err)
		}

		if outcome == MailOpened {
			summary.Tickets++
		}

		summary.Articles++
	}

	return nil
}
