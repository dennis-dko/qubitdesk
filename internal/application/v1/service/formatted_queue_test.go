package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// queueText is one of the texts a queue keeps: what sends it, in its words and
// formatted, and the most it may say.
type queueText struct {
	sent    func(words, markup *string) command.QueueCommand
	longest int
}

// queueTexts are the texts a queue keeps, by the field a request names each by.
var queueTexts = map[string]queueText{
	"signature": {func(words, markup *string) command.QueueCommand {
		return command.QueueCommand{Signature: words, SignatureHTML: markup}
	}, model.MaxSignatureLength},
	"autoReply": {func(words, markup *string) command.QueueCommand {
		return command.QueueCommand{AutoReply: words, AutoReplyHTML: markup}
	}, model.MaxAutoReplyLength},
	"followUpRejection": {func(words, markup *string) command.QueueCommand {
		return command.QueueCommand{FollowUpRejection: words, FollowUpRejectionHTML: markup}
	}, model.MaxRejectionLength},
}

// textsOf is what a queue keeps, by the field a request names each text by: its
// words, and what formats them.
func textsOf(queue *model.Queue) map[string][2]string {
	return map[string][2]string{
		"signature":         {queue.Signature, queue.SignatureHTML},
		"autoReply":         {queue.AutoReply, queue.AutoReplyHTML},
		"followUpRejection": {queue.FollowUpRejection, queue.FollowUpRejectionHTML},
	}
}

// Each text of a queue is kept as it was formatted beside what it says, and is
// that text alone; a change that is about something else leaves both, and new
// words take the old ones' formatting with them.
func TestEveryTextOfAQueueIsKeptAsItWasFormatted(t *testing.T) {
	ctx := context.Background()

	for field, text := range queueTexts {
		t.Run(field, func(t *testing.T) {
			f := newQueueFixture(t)

			holds := func(queue *model.Queue, when string, words, markup string) {
				t.Helper()

				for name, kept := range textsOf(queue) {
					want := [2]string{}
					if name == field {
						want = [2]string{words, markup}
					}

					if kept != want {
						t.Errorf("%s, the queue keeps %q as its %s, want %q", when, kept, name, want)
					}
				}
			}

			cmd := text.sent(nil, ptr(`<p onclick="x()">Kind <b>regards</b></p>`))
			cmd.Name = ptr("Desk")

			queue := f.create(t, cmd)
			holds(queue, "written", "Kind regards", "<p>Kind <strong>regards</strong></p>")

			queue, err := f.queues.UpdateQueue(ctx, queue.ID, command.QueueCommand{Description: ptr("The first level")})
			if err != nil {
				t.Fatal(err)
			}

			holds(queue, "described anew", "Kind regards", "<p>Kind <strong>regards</strong></p>")

			queue, err = f.queues.UpdateQueue(ctx, queue.ID, text.sent(ptr(" Bye "), nil))
			if err != nil {
				t.Fatal(err)
			}

			holds(queue, "given new words", "Bye", "")

			queue, err = f.queues.UpdateQueue(ctx, queue.ID, text.sent(ptr(""), nil))
			if err != nil {
				t.Fatal(err)
			}

			holds(queue, "emptied", "", "")
		})
	}
}

// A text a queue could not keep is refused by its own name: more words than it
// may hold, however they came, and words that are not what the markup beside
// them says.
func TestATextAQueueCouldNotKeepIsRefused(t *testing.T) {
	for field, text := range queueTexts {
		f := newQueueFixture(t)
		long := strings.Repeat("a", text.longest+1)

		for _, refused := range []struct {
			what          string
			words, markup *string
			field         string
		}{
			{"too many words", &long, nil, field},
			{"too many formatted words", nil, ptr("<b>" + long + "</b>"), field},
			{"words of another text", ptr("Bye"), ptr("<b>Kind regards</b>"), field + "Html"},
		} {
			cmd := text.sent(refused.words, refused.markup)
			cmd.Name = ptr("Desk")

			_, err := f.queues.CreateQueue(context.Background(), cmd)
			if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != refused.field {
				t.Errorf("%s with %s was answered %v; want %s refused", field, refused.what, err, refused.field)
			}
		}

		cmd := text.sent(ptr(long[1:]), nil)
		cmd.Name = ptr("Desk")

		if _, err := f.queues.CreateQueue(context.Background(), cmd); err != nil {
			t.Errorf("%s with as many words as it may hold was answered %v", field, err)
		}
	}
}

// A formatted signature is filled in both of what it says, and what it is filled
// with is never markup: a ticket's title is its customer's.
func TestAFormattedSignatureIsFilledAsWords(t *testing.T) {
	ctx := context.Background()
	f := newTemplating(t)
	f.desk.Signature = "<QBD_CURRENT_UserFirstname>, about <QBD_TICKET_Title>"
	f.desk.SignatureHTML = `<p><strong>&lt;QBD_CURRENT_UserFirstname&gt;</strong>, about &lt;QBD_TICKET_Title&gt;</p>`

	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	ticket := f.open(t, f.agent, f.desk, "<i>Printer</i>")

	words, markup, err := f.templates.Signature(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	const said, shown = "Agnes, about <i>Printer</i>", `<p><strong>Agnes</strong>, about &lt;i&gt;Printer&lt;/i&gt;</p>`
	if words != said || markup != shown {
		t.Errorf("the answer is signed %q and %q\nwant             %q and %q", words, markup, said, shown)
	}
}

// What the application answers a message with goes out as somebody formatted it,
// filled in both of what it says: the receipt for the ticket it opened, and what
// the sender of an answer to a finished one is told.
func TestWhatTheApplicationAnswersIsFormattedAsTheQueuesText(t *testing.T) {
	ctx := context.Background()
	f, tickets := receipting(t)

	f.desk.AutoReply = "Your message is ticket <QBD_TICKET_Number>."
	f.desk.AutoReplyHTML = `<p>Your message is <strong>ticket &lt;QBD_TICKET_Number&gt;</strong>.</p>`
	f.desk.FollowUp = model.FollowUpReject
	f.desk.FollowUpRejection = "Ticket <QBD_TICKET_Number> is closed."
	f.desk.FollowUpRejectionHTML = `<p>Ticket <em>&lt;QBD_TICKET_Number&gt;</em> is closed.</p>`

	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	if _, err := tickets.Receive(ctx, mailFrom("carl@example.com", "m1@example.com", "Printer jams"), f.desk.ID,
		nil); err != nil {
		t.Fatal(err)
	}

	ticket := onlyTicket(t, f)
	if _, err := tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		StateID: &f.states["closed"].ID,
	}); err != nil {
		t.Fatal(err)
	}

	late := mailFrom("carl@example.com", "m2@example.com", "Re: Printer jams")
	late.InReplyTo = "m1@example.com"

	if outcome, err := tickets.Receive(ctx, late, f.desk.ID, nil); err != nil || outcome != service.MailRejected {
		t.Fatalf("an answer to a finished ticket answered %q, %v; want it rejected and told so", outcome, err)
	}

	sent := receiptsOf(t, f, ticket.ID)
	if len(sent) != 2 {
		t.Fatalf("the application sent %d messages, want the receipt and the rejection", len(sent))
	}

	for i, want := range [][2]string{
		{"Your message is ticket " + ticket.Number + ".", "<p>Your message is <strong>ticket " + ticket.Number + "</strong>.</p>"},
		{"Ticket " + ticket.Number + " is closed.", "<p>Ticket <em>" + ticket.Number + "</em> is closed.</p>"},
	} {
		if got := [2]string{sent[i].Body, sent[i].BodyHTML}; got != want {
			t.Errorf("message %d reads %q\nwant            %q", i+1, got, want)
		}
	}
}
