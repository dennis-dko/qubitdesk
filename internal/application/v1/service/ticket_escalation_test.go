package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A service level warning at 80 percent tells the agents around a ticket that
// its first answer is about to run out once four fifths of the time have
// passed, and that it has run out once it has - each once, and neither to the
// jobs. A level warning of nothing tells the overrun alone; an overrun found
// before its warning was told is told alone, and the warning never after; a
// ticket answered in time tells nothing; and a new moment the answer is owed
// by, once the ticket is put under another level, is warned of anew.
func TestAServiceLevelWarnsBeforeAPromiseRunsOutAndTellsWhenItHas(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	escalations := []model.TicketEvent{
		model.EventTicketFirstResponseWarning, model.EventTicketFirstResponseOverdue,
		model.EventTicketUpdateWarning, model.EventTicketUpdateOverdue,
		model.EventTicketSolutionWarning, model.EventTicketSolutionOverdue,
	}

	told := map[uint][]model.TicketEvent{}
	f.tickets.WithNotifications(func(_ context.Context, id uint, events []model.TicketEvent, _ uint, _ *model.Article) {
		for _, event := range events {
			if slices.Contains(escalations, event) {
				told[id] = append(told[id], event)
			}
		}
	})

	heard := 0
	f.tickets.WithEvents(func(_ context.Context, _ uint, events []model.TicketEvent) {
		for _, event := range events {
			if slices.Contains(escalations, event) {
				heard++
			}
		}
	})

	level := func(name string, minutes, warn int) *model.ServiceLevel {
		saved, err := f.levels.Save(ctx, &model.ServiceLevel{
			Name: name, FirstResponseMinutes: minutes, WarnPercent: warn, Valid: true,
		})
		if err != nil {
			t.Fatal(err)
		}

		return saved
	}

	gold, plain, silver := level("Gold", 60, 80), level("Plain", 60, 0), level("Silver", 120, 80)

	opened := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

	under := func(title string, at time.Time, owed *model.ServiceLevel) *model.Ticket {
		f.tickets.WithClock(func() time.Time { return at })

		ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
			Title: ptr(title), QueueID: &f.desk.ID, Body: ptr("It does not work."), ServiceLevelID: &owed.ID,
		})
		if err != nil {
			t.Fatalf("opening %q: %v", title, err)
		}

		return ticket
	}

	late := under("Monitor", opened.Add(-time.Hour), gold)
	warned := under("Printer", opened, gold)
	plainly := under("Scanner", opened, plain)
	answered := under("Keyboard", opened, gold)

	if _, err := f.tickets.AddArticle(ctx, f.agent, answered.ID, command.AddArticleCommand{
		Body: ptr("A new one is on its way."), CustomerVisible: true,
	}); err != nil {
		t.Fatal(err)
	}

	escalate := func(minutes int) {
		t.Helper()

		if _, err := f.tickets.Escalate(ctx, opened.Add(time.Duration(minutes)*time.Minute)); err != nil {
			t.Fatalf("escalating %d minutes in: %v", minutes, err)
		}
	}

	expect := func(when string, ticket *model.Ticket, want ...model.TicketEvent) {
		t.Helper()

		if got := told[ticket.ID]; !slices.Equal(got, want) {
			t.Errorf("%s, the %s had told %v; want %v", when, ticket.Title, got, want)
		}
	}

	escalate(47)
	expect("47 minutes in", warned)
	expect("47 minutes in", late, model.EventTicketFirstResponseOverdue)

	escalate(48)
	escalate(48)
	expect("48 minutes in", warned, model.EventTicketFirstResponseWarning)
	expect("48 minutes in", plainly)
	expect("48 minutes in", late, model.EventTicketFirstResponseOverdue)

	escalate(60)
	escalate(61)
	expect("an hour in", warned, model.EventTicketFirstResponseWarning, model.EventTicketFirstResponseOverdue)
	expect("an hour in", plainly, model.EventTicketFirstResponseOverdue)
	expect("an hour in", late, model.EventTicketFirstResponseOverdue)
	expect("an hour in", answered)

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, warned.ID,
		command.UpdateTicketCommand{ServiceLevelID: &silver.ID}); err != nil {
		t.Fatal(err)
	}

	escalate(95)
	escalate(96)
	expect("put under Silver, 96 minutes in", warned, model.EventTicketFirstResponseWarning,
		model.EventTicketFirstResponseOverdue, model.EventTicketFirstResponseWarning)

	escalate(120)
	expect("put under Silver, two hours in", warned, model.EventTicketFirstResponseWarning,
		model.EventTicketFirstResponseOverdue, model.EventTicketFirstResponseWarning,
		model.EventTicketFirstResponseOverdue)

	if heard != 0 {
		t.Errorf("the jobs heard %d warnings and overruns; want none", heard)
	}
}
