package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
)

// Whoever a ticket waits for works in its queue: an agent who only reads a
// queue is refused as the owner or the responsible agent of a ticket there,
// and a ticket moved into such a queue lets go of the owner and the responsible
// agent who cannot work in it, and of its lock with the owner. Somebody the
// move itself names was checked as they were chosen, and stays.
func TestWhoeverATicketWaitsForWorksInItsQueue(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	locked := true
	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	taken, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		Locked: &locked, ResponsibleID: &f.agentUser.ID,
	})
	if err != nil || !taken.Locked || taken.OwnerID == nil || taken.ResponsibleID == nil {
		t.Fatalf("taking the ticket answered %+v, %v", taken, err)
	}

	moved, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, command.UpdateTicketCommand{QueueID: &f.readOnly.ID})
	if err != nil || moved.OwnerID != nil || moved.ResponsibleID != nil || moved.Locked {
		t.Fatalf("moving it where the agent only reads answered %+v, %v; want nobody waited for and no lock", moved, err)
	}

	_, err = f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, command.UpdateTicketCommand{OwnerID: &f.agentUser.ID})
	invalidFields(t, err, "ownerId")

	_, err = f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, command.UpdateTicketCommand{ResponsibleID: &f.agentUser.ID})
	invalidFields(t, err, "responsibleId")

	back, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, command.UpdateTicketCommand{
		QueueID: &f.desk.ID, OwnerID: &f.agentUser.ID,
	})
	if err != nil || back.OwnerID == nil || *back.OwnerID != f.agentUser.ID {
		t.Fatalf("moving it back with the agent named answered %+v, %v", back, err)
	}
}
