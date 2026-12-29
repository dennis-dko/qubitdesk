package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// The word an installation calls a ticket by is the one its mail says, as the
// screen says it: an answer by mail goes out under the configured hook and
// divider, and a message coming back finds its ticket behind that hook - and
// still behind the one every installation starts with, which the answers sent
// before a change carry.
func TestTheTicketHookIsWhatTheMailSays(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	config := service.NewSysConfigService(newStubSettings())
	f.tickets.WithConfig(config)

	for name, value := range map[string]string{model.ConfigTicketHook: "Case#", model.ConfigTicketHookDivider: ": "} {
		if _, err := config.Set(ctx, name, value); err != nil {
			t.Fatal(err)
		}
	}

	f.sendFrom(t, f.desk, "desk@example.com", "Service Desk")

	tickets := f.tickets.WithOutgoing(aServer)
	ticket := f.open(t, f.agent, f.desk, "Printer jams")
	f.heard(t, ticket, "Printer jams", "m1@example.com")

	written, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr("carl@example.com"),
	})
	if err != nil {
		t.Fatalf("answer by mail: %v", err)
	}

	if want := "Re: Printer jams [Case#: " + ticket.Number + "]"; written.Subject != want {
		t.Errorf("the answer goes out as %q, want %q", written.Subject, want)
	}

	for id, subject := range map[string]string{
		"m2@example.com": "AW: [Case#: " + ticket.Number + "] Printer jams",
		"m3@example.com": "AW: [Ticket#" + ticket.Number + "] Printer jams",
	} {
		outcome, err := f.tickets.Receive(ctx, mailFrom("carl@example.com", id, subject), f.desk.ID, nil)
		if err != nil || outcome != service.MailAnswered {
			t.Errorf("%q answered %q, %v; want it to land in its ticket", subject, outcome, err)
		}
	}
}

// A number copied off the screen or out of a mail's subject finds its ticket: the
// ticket keeps the number alone, so the word before it is taken off - the
// installation's, and the one every installation starts with. Only before a number,
// and only where it is a word of its own.
func TestATicketIsFoundByItsNumberAsItIsWritten(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	config := service.NewSysConfigService(newStubSettings())
	f.tickets.WithConfig(config)

	for name, value := range map[string]string{model.ConfigTicketHook: "Case#", model.ConfigTicketHookDivider: ": "} {
		if _, err := config.Set(ctx, name, value); err != nil {
			t.Fatal(err)
		}
	}

	f.open(t, f.agent, f.desk, "Printer jams")
	ticket := f.open(t, f.agent, f.desk, "Scanner streaks")

	for _, searched := range []struct {
		text  string
		found bool
	}{
		{ticket.Number, true},
		{"Case#: " + ticket.Number, true},
		{"[Case#: " + ticket.Number + "]", true},
		{"[Ticket#" + ticket.Number + "]", true},
		{"scanner case#:" + ticket.Number, true},
		{"[case#: " + ticket.Number + "] scanner", true},
		{"scanCase#: " + ticket.Number, false},
		{"Case#: scanner", false},
	} {
		found, _, err := f.tickets.ListTickets(ctx, f.agent, service.TicketListFilter{Text: searched.text})
		if err != nil {
			t.Fatalf("searching for %q: %v", searched.text, err)
		}

		if !searched.found && len(found) > 0 || searched.found && (len(found) != 1 || found[0].ID != ticket.ID) {
			t.Errorf("a search for %q finds %q, want the ticket: %t", searched.text, titlesOf(found), searched.found)
		}
	}

	narrowed, _, err := f.tickets.ListTickets(ctx, f.agent, service.TicketListFilter{Search: " [Case#: " + ticket.Number + "] "})
	if err != nil || len(narrowed) != 1 || narrowed[0].ID != ticket.ID {
		t.Errorf("the list narrowed to the number as it is written holds %q, %v; want the ticket alone", titlesOf(narrowed), err)
	}
}
