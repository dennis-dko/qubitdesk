package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// The memory store stands in for the database in the services' tests, so it
// keeps to what the database's update keeps to: a change carrying a ticket read
// before the housekeeping reminded of it leaves the reminder as the
// housekeeping wrote it, because the database's update writes no such column -
// and the change itself is still written.
func TestAChangeCarryingAnOlderTicketLeavesWhatTheHousekeepingWrote(t *testing.T) {
	ctx := context.Background()
	r := memory.NewTicketRepository()
	until := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	ticket, err := r.Create(ctx, &model.Ticket{Title: "Printer", PendingUntil: &until}, &model.Article{}, 0,
		func(uint) string { return "1" })
	if err != nil {
		t.Fatal(err)
	}

	read, err := r.GetByID(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if recorded, err := r.Remind(ctx, ticket.ID, until, nil, until.Add(time.Minute)); !recorded || err != nil {
		t.Fatalf("the reminder was recorded %v, %v; want it recorded", recorded, err)
	}

	read.Title = "Printer on the second floor"
	if _, err := r.Update(ctx, read, nil); err != nil {
		t.Fatal(err)
	}

	stored, err := r.GetByID(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if stored.RemindedAt == nil || !stored.RemindedAt.Equal(until.Add(time.Minute)) {
		t.Errorf("after a change carrying the ticket as it was read, it was last reminded at %v; want %v",
			stored.RemindedAt, until.Add(time.Minute))
	}

	if stored.Title != "Printer on the second floor" {
		t.Errorf("the change itself was not written: the title reads %q", stored.Title)
	}
}
