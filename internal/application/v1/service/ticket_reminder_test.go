package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A ticket waiting in a pending-reminder state is reminded of when its moment
// comes - the notifications told, the jobs not - and not again that day, but
// again the next day while it still waits, in the installation's zone; a new
// moment is reminded of when it comes, however recently the last one was. A
// ticket waiting to move on by itself, and one no longer waiting, are not.
func TestAReminderIsToldWhenItComesAndOnceADayAfter(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	// Nine in the morning in Berlin, the fixture's installation zone.
	clock := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	f.tickets.WithClock(func() time.Time { return clock })

	told := map[uint]int{}
	f.tickets.WithNotifications(func(_ context.Context, id uint, events []model.TicketEvent, _ uint, _ *model.Article) {
		if slices.Contains(events, model.EventTicketPendingReminderReached) {
			told[id]++
		}
	})

	heard := 0
	f.tickets.WithEvents(func(_ context.Context, _ uint, events []model.TicketEvent) {
		if slices.Contains(events, model.EventTicketPendingReminderReached) {
			heard++
		}
	})

	waitFor := func(title, state string, until time.Time) *model.Ticket {
		ticket := f.open(t, f.admin, f.desk, title)

		waiting, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID,
			command.UpdateTicketCommand{StateID: &f.states[state].ID, PendingUntil: &until})
		if err != nil {
			t.Fatalf("putting %q to wait: %v", title, err)
		}

		return waiting
	}

	remind := waitFor("Printer", "pending-reminder", clock.Add(time.Hour))
	auto := waitFor("Scanner", "pending-auto-close", clock.Add(time.Hour))
	stopped := waitFor("Monitor", "pending-reminder", clock.Add(time.Hour))

	if _, err := f.tickets.UpdateTicket(ctx, f.admin, stopped.ID,
		command.UpdateTicketCommand{StateID: &f.states["open"].ID}); err != nil {
		t.Fatal(err)
	}

	reminded := func(at time.Time) int {
		t.Helper()

		count, err := f.tickets.Remind(ctx, at)
		if err != nil {
			t.Fatalf("reminding at %s: %v", at, err)
		}

		return count
	}

	if count := reminded(clock.Add(30 * time.Minute)); count != 0 {
		t.Errorf("before its moment %d reminder(s) were told", count)
	}

	if count := reminded(clock.Add(61 * time.Minute)); count != 1 || told[remind.ID] != 1 {
		t.Fatalf("at its moment %d reminder(s) were told, %d for the ticket waiting for one; want one", count, told[remind.ID])
	}

	if count := reminded(clock.Add(2 * time.Hour)); count != 0 {
		t.Errorf("later the same day %d reminder(s) were told; want none until the next day", count)
	}

	if count := reminded(clock.Add(25 * time.Hour)); count != 1 || told[remind.ID] != 2 {
		t.Errorf("the next day %d reminder(s) were told; want the ticket still waiting reminded again", count)
	}

	clock = clock.Add(25*time.Hour + time.Minute)
	later := clock.Add(time.Hour)

	if _, err := f.tickets.UpdateTicket(ctx, f.admin, remind.ID, command.UpdateTicketCommand{PendingUntil: &later}); err != nil {
		t.Fatal(err)
	}

	if count := reminded(later.Add(time.Minute)); count != 1 || told[remind.ID] != 3 {
		t.Errorf("a new moment reminded of the same day as the last one told %d; want it told when it came", count)
	}

	if told[auto.ID] != 0 || told[stopped.ID] != 0 || heard != 0 {
		t.Errorf("told a ticket waiting to move on %d time(s), one no longer waiting %d, and the jobs %d; want none",
			told[auto.ID], told[stopped.ID], heard)
	}
}

// A reminder's days are the installation's: reminded at eleven in the evening in
// Berlin, a ticket is reminded again after midnight there, while it is still the
// same day in UTC.
func TestAReminderCountsItsDaysInTheInstallationsZone(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	clock := time.Date(2026, 12, 21, 20, 0, 0, 0, time.UTC)
	f.tickets.WithClock(func() time.Time { return clock })

	until := time.Date(2026, 12, 21, 22, 0, 0, 0, time.UTC)

	ticket := f.open(t, f.admin, f.desk, "Printer")
	if _, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID,
		command.UpdateTicketCommand{StateID: &f.states["pending-reminder"].ID, PendingUntil: &until}); err != nil {
		t.Fatal(err)
	}

	for _, at := range []struct {
		utc  string
		want int
	}{
		{"2026-12-21T22:01:00Z", 1},
		{"2026-12-21T22:30:00Z", 0},
		{"2026-12-21T23:05:00Z", 1},
	} {
		moment, err := time.Parse(time.RFC3339, at.utc)
		if err != nil {
			t.Fatal(err)
		}

		if count, err := f.tickets.Remind(ctx, moment); err != nil || count != at.want {
			t.Errorf("at %s %d reminder(s) were told, %v; want %d", at.utc, count, err, at.want)
		}
	}
}
