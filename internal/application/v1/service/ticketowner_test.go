package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
)

// Whoever a ticket waits for works in its queue: an agent who only reads a
// queue is refused as the owner or the responsible agent of a ticket there,
// and a ticket moved into such a queue lets go of the owner and the responsible
// agent who cannot work in it, and of its lock with the owner - named by the
// move or not, because a program sending the ticket back whole names them as they
// stand. Somebody the move newly names was checked as they were chosen, and stays.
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
		QueueID: &f.desk.ID, OwnerID: &f.agentUser.ID, ResponsibleID: &f.agentUser.ID, Locked: &locked,
	})
	if err != nil || back.OwnerID == nil || *back.OwnerID != f.agentUser.ID || back.ResponsibleID == nil || !back.Locked {
		t.Fatalf("moving it back with the agent named answered %+v, %v", back, err)
	}

	whole, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, command.UpdateTicketCommand{
		QueueID: &f.readOnly.ID, OwnerID: back.OwnerID, ResponsibleID: back.ResponsibleID, Locked: &locked,
	})
	if err != nil || whole.OwnerID != nil || whole.ResponsibleID != nil || whole.Locked {
		t.Fatalf("moving it with everybody sent back as they stood answered %+v, %v; want nobody waited for and no lock", whole, err)
	}
}
