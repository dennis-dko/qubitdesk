package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
)

// A ticket opened without saying where lands in the team the installation
// names as its default (Ticket::Queue::Default, the Service Desk as shipped),
// checked as any team is: whoever opens it has to work there. With no team of
// that name the team is asked for, as it was before there was a default.
func TestATicketOpenedWithoutATeamLandsInTheDefaultTeam(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer jams"), Body: ptr("It jams."),
	})
	if err != nil || ticket.QueueID != f.desk.ID {
		t.Fatalf("a ticket opened without a team was kept as %+v, %v; want it in the Service Desk", ticket, err)
	}

	f.desk.Name = "Front Desk"
	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	_, err = f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer jams"), Body: ptr("It jams."),
	})
	invalidFields(t, err, "queueId")
}
