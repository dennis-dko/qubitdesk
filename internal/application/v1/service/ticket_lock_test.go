package service_test

import (
	"context"
	"testing"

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
