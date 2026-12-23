package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A ticket merged into another hands it its articles, the time noted on it and
// its watchers, and is left merged, unlocked and naming the other, with a line
// saying so in the history of both.
func TestAMergedTicketHandsItsArticlesTimeAndWatchersToTheOther(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	printer := f.open(t, f.agent, f.desk, "Printer jams")

	again, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer jams again"), QueueID: &f.desk.ID, Body: ptr("The same printer."), Minutes: 10,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := f.tickets.SetWatching(ctx, f.agent, again.ID, true); err != nil {
		t.Fatal(err)
	}

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, again.ID,
		command.UpdateTicketCommand{Locked: ptr(true)}); err != nil {
		t.Fatal(err)
	}

	merged, err := f.tickets.MergeTicket(ctx, f.agent, again.ID, command.MergeTicketCommand{IntoID: printer.ID})
	if err != nil {
		t.Fatalf("merging the ticket: %v", err)
	}

	if merged.StateID != f.states["merged"].ID || merged.MergedInto == nil || *merged.MergedInto != printer.ID ||
		merged.Locked || merged.ClosedAt == nil {
		t.Errorf("the merged ticket reads %+v; want it merged into the printer's, unlocked and finished", merged)
	}

	if articles, _ := f.tickets.Articles(ctx, f.agent, printer.ID); len(articles) != 2 {
		t.Errorf("the printer's ticket holds %d articles after the merge, want both tickets' two", len(articles))
	}

	if left, _ := f.tickets.Articles(ctx, f.agent, again.ID); len(left) != 0 {
		t.Errorf("the merged ticket still holds %d articles", len(left))
	}

	if minutes, _ := f.tickets.AccountedMinutes(ctx, f.agent, printer.ID); minutes != 10 {
		t.Errorf("the printer's ticket accounts %d minutes after the merge, want the merged ticket's ten", minutes)
	}

	if watching, _ := f.repo.Watchers(ctx, printer.ID); !slices.Contains(watching, f.agentUser.ID) {
		t.Error("the merged ticket's watcher does not watch the ticket it went into")
	}

	written := func(id uint) map[model.HistoryEvent]bool {
		events := map[model.HistoryEvent]bool{}
		history, _ := f.tickets.History(ctx, f.agent, id)

		for _, entry := range history {
			events[entry.Event] = true
		}

		return events
	}

	if events := written(again.ID); !events[model.HistoryMerged] || !events[model.HistoryState] ||
		!events[model.HistoryLock] {
		t.Errorf("the merged ticket's history holds %v; want the merge, the state and the lock", events)
	}

	if events := written(printer.ID); !events[model.HistoryMerged] {
		t.Errorf("the printer's history holds %v; want the merge", events)
	}
}

// A ticket is not merged into itself, nor twice, nor into one merged already,
// nor by somebody who only reads one of the two.
func TestATicketIsMergedOnceAndOnlyWhereTheCallerWorksBoth(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	printer := f.open(t, f.agent, f.desk, "Printer jams")
	again := f.open(t, f.agent, f.desk, "Printer jams again")
	third := f.open(t, f.agent, f.desk, "Printer jams once more")
	invoice := f.open(t, f.admin, f.readOnly, "An invoice")

	if _, err := f.tickets.MergeTicket(ctx, f.agent, printer.ID,
		command.MergeTicketCommand{IntoID: printer.ID}); apperror.KindOf(err) != apperror.KindInvalid {
		t.Errorf("a ticket merged into itself was answered %v, want it refused", err)
	}

	if _, err := f.tickets.MergeTicket(ctx, f.agent, again.ID,
		command.MergeTicketCommand{IntoID: invoice.ID}); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("a merge into a ticket of a queue only read was answered %v, want not found", err)
	}

	if _, err := f.tickets.MergeTicket(ctx, f.agent, again.ID,
		command.MergeTicketCommand{IntoID: printer.ID}); err != nil {
		t.Fatal(err)
	}

	for name, merge := range map[string]struct{ ticket, into uint }{
		"the merged ticket merged again":    {again.ID, third.ID},
		"a ticket merged into a merged one": {third.ID, again.ID},
	} {
		_, err := f.tickets.MergeTicket(ctx, f.agent, merge.ticket, command.MergeTicketCommand{IntoID: merge.into})
		if detail, ok := apperror.Detail(err); !ok || detail.Code != "ticketMergedAlready" {
			t.Errorf("%s was answered %v, want ticketMergedAlready", name, err)
		}
	}
}

// An answer by mail that finds a merged ticket, by the number in its subject,
// lands where its conversation went, through every ticket merged in its turn.
// Written into the merged one it opened that one again, holding nothing but the
// answer, while the ticket somebody works on never heard of it.
func TestAnAnswerByMailToAMergedTicketLandsWhereItsConversationWent(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	printer := f.open(t, f.agent, f.desk, "Printer jams")
	again := f.open(t, f.agent, f.desk, "Printer jams again")
	fleet := f.open(t, f.agent, f.desk, "Every printer jams")

	for _, merge := range [][2]*model.Ticket{{again, printer}, {printer, fleet}} {
		if _, err := f.tickets.MergeTicket(ctx, f.agent, merge[0].ID,
			command.MergeTicketCommand{IntoID: merge[1].ID}); err != nil {
			t.Fatal(err)
		}
	}

	answer := mailFrom("carl@example.com", "m1@example.com", "Re: [Ticket#"+again.Number+"] Printer jams again")
	if outcome, err := f.tickets.Receive(ctx, answer, f.desk.ID, nil); err != nil || outcome != service.MailAnswered {
		t.Fatalf("the answer was taken as %q, %v; want it to answer a ticket", outcome, err)
	}

	if articles, _ := f.repo.Articles(ctx, fleet.ID); len(articles) != 4 || articles[3].MessageID != "m1@example.com" {
		t.Errorf("the ticket both went into holds %d articles; want its own, theirs and the answer", len(articles))
	}

	for _, merged := range []*model.Ticket{again, printer} {
		left, _ := f.repo.Articles(ctx, merged.ID)
		if now, _ := f.repo.GetByID(ctx, merged.ID); now.StateID != f.states["merged"].ID || len(left) != 0 {
			t.Errorf("%q is in state %d with %d articles after the answer; want it merged and empty",
				merged.Title, now.StateID, len(left))
		}
	}

	if err := f.tickets.DeleteTicket(ctx, f.admin, fleet.ID); err != nil {
		t.Fatal(err)
	}

	answer = mailFrom("carl@example.com", "m2@example.com", "Re: [Ticket#"+printer.Number+"] Printer jams")
	if outcome, err := f.tickets.Receive(ctx, answer, f.desk.ID, nil); err != nil || outcome != service.MailAnswered {
		t.Fatalf("an answer to a ticket merged into one deleted since was taken as %q, %v", outcome, err)
	}

	if now, _ := f.repo.GetByID(ctx, printer.ID); now.StateID != f.states["open"].ID {
		t.Errorf("what is left of a conversation deleted since is in state %d once answered; want it open", now.StateID)
	}
}

// A customer's answer in the portal to a ticket that was merged goes to the one
// it went into where they follow that one, and says so; into a ticket they do
// not follow it is not written, and neither is the merged one opened again.
func TestACustomersAnswerToAMergedTicketStaysAmongTheTicketsTheyFollow(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)
	merge := func(ticket, into *model.Ticket) {
		if _, err := f.tickets.MergeTicket(ctx, f.agent, ticket.ID, command.MergeTicketCommand{IntoID: into.ID}); err != nil {
			t.Fatal(err)
		}
	}
	answer := command.PortalAnswerCommand{Body: ptr("It still jams.")}

	his, twice := f.forContact(t, f.carl, "Printer jams"), f.forContact(t, f.carl, "Printer jams again")
	merge(twice, his)

	landed, err := f.tickets.AnswerFromPortal(ctx, f.customer, twice.ID, answer)
	if err != nil || landed.TicketID != his.ID || landed.Subject != "Printer jams" {
		t.Fatalf("the answer landed as %+v, %v; want it in the ticket his was merged into, under its title", landed, err)
	}

	hers, lost := f.forContact(t, f.cleo, "The whole floor's printers"), f.forContact(t, f.carl, "Printer jams once more")
	merge(lost, hers)

	_, err = f.tickets.AnswerFromPortal(ctx, f.customer, lost.ID, answer)
	refusedWith(t, err, "ticketMergedAlready")

	if articles, _ := f.repo.Articles(ctx, hers.ID); len(articles) != 2 {
		t.Errorf("Cleo's ticket holds %d articles; want hers and the one the merge brought", len(articles))
	}

	if now, _ := f.repo.GetByID(ctx, lost.ID); now.StateID != f.states["merged"].ID {
		t.Errorf("Carl's merged ticket is in state %d after the refused answer; want it merged", now.StateID)
	}
}

// A merged ticket somebody opened again by hand is worked on by itself, and may
// take in the one it once went into: an answer finds the ticket worked on either
// way, rather than going round between the two.
func TestAnAnswerFindsAMergedTicketOpenedAgainByHand(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	printer, again := f.open(t, f.agent, f.desk, "Printer jams"), f.open(t, f.agent, f.desk, "Printer jams again")

	if _, err := f.tickets.MergeTicket(ctx, f.agent, again.ID, command.MergeTicketCommand{IntoID: printer.ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, again.ID,
		command.UpdateTicketCommand{StateID: &f.states["open"].ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := f.tickets.MergeTicket(ctx, f.agent, printer.ID, command.MergeTicketCommand{IntoID: again.ID}); err != nil {
		t.Fatal(err)
	}

	for id, number := range map[string]string{"m1@example.com": again.Number, "m2@example.com": printer.Number} {
		answer := mailFrom("carl@example.com", id, "Re: [Ticket#"+number+"] Printer jams")
		if outcome, err := f.tickets.Receive(ctx, answer, f.desk.ID, nil); err != nil || outcome != service.MailAnswered {
			t.Fatalf("the answer to %s was taken as %q, %v; want it to answer a ticket", number, outcome, err)
		}
	}

	if articles, _ := f.repo.Articles(ctx, again.ID); len(articles) != 4 {
		t.Errorf("the ticket worked on holds %d articles; want both tickets' and both answers", len(articles))
	}
}
