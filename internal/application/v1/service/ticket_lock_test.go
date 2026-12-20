package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Locking a ticket nobody has worked on yet is starting to work on it: a ticket
// in a state of type new that a change locks moves on to open, and the history
// says so - also where the change sends the state back as it stands, as a form
// does. A change choosing a state of its own keeps the one it chose, and a
// ticket already being worked on stays in its state.
func TestLockingANewTicketOpensIt(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	locked := true

	plain := f.open(t, f.admin, f.desk, "Printer")

	opened, err := f.tickets.UpdateTicket(ctx, f.admin, plain.ID, command.UpdateTicketCommand{Locked: &locked})
	if err != nil || opened.StateID != f.states["open"].ID {
		t.Fatalf("locking a new ticket left it in state %d, %v; want open", opened.StateID, err)
	}

	history, err := f.tickets.History(ctx, f.admin, opened.ID)
	if err != nil {
		t.Fatal(err)
	}

	moved := false

	for _, line := range history {
		if line.Event == model.HistoryState && line.OldValue == "new" && line.NewValue == "open" {
			moved = true
		}
	}

	if !moved {
		t.Errorf("the history of the lock says nothing of the state: %+v", history)
	}

	sentBack := f.open(t, f.admin, f.desk, "Scanner")

	asItStands, err := f.tickets.UpdateTicket(ctx, f.admin, sentBack.ID,
		command.UpdateTicketCommand{Locked: &locked, StateID: &f.states["new"].ID})
	if err != nil || asItStands.StateID != f.states["open"].ID {
		t.Errorf("locking with the state sent back as it stands left state %d, %v; want open", asItStands.StateID, err)
	}

	chosen := f.open(t, f.admin, f.desk, "Monitor")

	closed, err := f.tickets.UpdateTicket(ctx, f.admin, chosen.ID,
		command.UpdateTicketCommand{Locked: &locked, StateID: &f.states["closed"].ID})
	if err != nil || closed.StateID != f.states["closed"].ID {
		t.Errorf("locking while choosing closed answered state %d, %v; want closed", closed.StateID, err)
	}
}

// A lock that runs out raises its running out beside the lock's change, for a
// notification to tell the owner; a lock somebody releases raises the change
// alone, so that such a notification is not sent whenever a colleague unlocks.
// Only the notifications hear it: it is the application's, as every change the
// housekeeping makes.
func TestALockThatRunsOutIsToldApartFromOneReleased(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	now := time.Now().UTC()
	locked, unlocked := true, false

	f.desk.UnlockMinutes = 30
	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	lock := func(title string) *model.Ticket {
		ticket, err := f.tickets.UpdateTicket(ctx, f.agent, f.open(t, f.agent, f.desk, title).ID,
			command.UpdateTicketCommand{Locked: &locked})
		if err != nil {
			t.Fatal(err)
		}

		return ticket
	}

	runsOut := lock("Printer")
	released := lock("Scanner")

	told := map[uint][]model.TicketEvent{}
	f.tickets.WithNotifications(func(_ context.Context, id uint, events []model.TicketEvent, _ uint, _ *model.Article) {
		told[id] = append(told[id], events...)
	})

	heard := 0
	f.tickets.WithEvents(func(_ context.Context, _ uint, events []model.TicketEvent) {
		if slices.Contains(events, model.EventTicketLockTimeout) {
			heard++
		}
	})

	if _, err := f.tickets.UpdateTicket(ctx, f.admin, released.ID,
		command.UpdateTicketCommand{Locked: &unlocked}); err != nil {
		t.Fatal(err)
	}

	if _, freed, err := f.tickets.Housekeep(ctx, now.Add(time.Hour)); err != nil || freed != 1 {
		t.Fatalf("the housekeeping freed %d locks, %v; want the printer's", freed, err)
	}

	if events := told[runsOut.ID]; !slices.Contains(events, model.EventTicketLockTimeout) ||
		!slices.Contains(events, model.EventTicketLockUpdate) {
		t.Errorf("a lock that ran out told %v; want its running out beside the lock's change", events)
	}

	if events := told[released.ID]; slices.Contains(events, model.EventTicketLockTimeout) ||
		!slices.Contains(events, model.EventTicketLockUpdate) {
		t.Errorf("a lock released by hand told %v; want the lock's change alone", events)
	}

	if heard != 0 {
		t.Errorf("the jobs heard a lock run out %d times; want never", heard)
	}
}
