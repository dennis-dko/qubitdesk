package service_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// stands is how a promise stands, and how many minutes off its moment it is, by
// the wall and in the service level's hours.
type stands struct {
	state        model.PromiseState
	off, service int
}

// promisesOf is how each promise of a ticket stands, as it is stored.
func (f ticketFixture) promisesOf(t *testing.T, ticket *model.Ticket) map[model.PromiseKind]model.Promise {
	t.Helper()

	read, err := f.tickets.GetTicket(context.Background(), f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	promises, err := f.tickets.Promises(context.Background(), read)
	if err != nil {
		t.Fatal(err)
	}

	found := map[model.PromiseKind]model.Promise{}
	for _, promise := range promises {
		found[promise.Kind] = promise
	}

	return found
}

// A ticket says how each promise of its service level stands: counted down to
// its moment by the wall and in the level's working hours, warned of once four
// fifths of the time have passed, broken once it has run out - over a weekend
// without a minute of service time passing - kept or met too late as the ticket is
// answered and finished, and after that no longer moved by the time going on. The
// next answer is counted from the last one, stands still while the ticket waits,
// and is owed by no finished ticket.
func TestATicketsPromisesSayHowTheyStand(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}

	// The 20th of November 2026 is a Friday.
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.November, day, hour, minute, 0, 0, berlin)
	}

	var hours []model.WorkingHours
	for day := time.Monday; day <= time.Friday; day++ {
		hours = append(hours, model.WorkingHours{Weekday: day, From: 8 * 60, To: 12 * 60},
			model.WorkingHours{Weekday: day, From: 13 * 60, To: 17 * 60})
	}

	office, err := f.calendars.Save(ctx, &model.Calendar{Name: "Office", Valid: true, Hours: hours})
	if err != nil {
		t.Fatal(err)
	}

	gold, err := f.levels.Save(ctx, &model.ServiceLevel{
		Name: "Gold", CalendarID: &office.ID, Valid: true, WarnPercent: 80,
		FirstResponseMinutes: 60, UpdateMinutes: 120, SolutionMinutes: 480,
	})
	if err != nil {
		t.Fatal(err)
	}

	now := at(20, 16, 0)
	f.tickets.WithClock(func() time.Time { return now })

	if none := f.promisesOf(t, f.open(t, f.agent, f.desk, "Under no level")); len(none) != 0 {
		t.Errorf("a ticket under no level is promised %+v", none)
	}

	ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer"), QueueID: &f.desk.ID, Body: ptr("It jams."), ServiceLevelID: &gold.ID,
	})
	if err != nil {
		t.Fatal(err)
	}

	expect := func(moment time.Time, want map[model.PromiseKind]stands) map[model.PromiseKind]model.Promise {
		t.Helper()

		now = moment
		read := f.promisesOf(t, ticket)
		got := map[model.PromiseKind]stands{}

		for kind, promise := range read {
			got[kind] = stands{promise.State, int(promise.Off.Minutes()), int(promise.ServiceOff.Minutes())}
		}

		if !maps.Equal(got, want) {
			t.Errorf("on %s the promises stand as %v, want %v", moment.Format("Mon 15:04"), got, want)
		}

		return read
	}

	const first, next, solution = model.PromiseFirstResponse, model.PromiseUpdate, model.PromiseSolution

	opened := expect(at(20, 16, 30), map[model.PromiseKind]stands{
		first:    {model.PromiseRunning, -30, -30},
		next:     {model.PromiseRunning, -(64*60 + 30), -90},
		solution: {model.PromiseRunning, -(71*60 + 30), -450},
	})

	if warned := opened[first].WarnAt; warned == nil || !warned.Equal(at(20, 16, 48)) {
		t.Errorf("the first answer is warned of at %v, want twelve minutes before five", warned)
	}

	expect(at(20, 16, 48), map[model.PromiseKind]stands{
		first:    {model.PromiseWarned, -12, -12},
		next:     {model.PromiseRunning, -(64*60 + 12), -72},
		solution: {model.PromiseRunning, -(71*60 + 12), -432},
	})

	expect(at(21, 10, 0), map[model.PromiseKind]stands{
		first:    {model.PromiseBroken, 17 * 60, 0},
		next:     {model.PromiseRunning, -47 * 60, -60},
		solution: {model.PromiseRunning, -54 * 60, -420},
	})

	now = at(23, 8, 50)

	if _, err := f.tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Body: ptr("A new roller is on its way."), CustomerVisible: true,
	}); err != nil {
		t.Fatal(err)
	}

	answered := expect(at(23, 9, 0), map[model.PromiseKind]stands{
		first:    {model.PromiseBroken, 63*60 + 50, 50},
		next:     {model.PromiseRunning, -110, -110},
		solution: {model.PromiseRunning, -7 * 60, -360},
	})

	if from := answered[next].From; !from.Equal(at(23, 8, 50)) {
		t.Errorf("the next answer is counted from %v, want from the last one", from)
	}

	until := at(24, 9, 0)
	if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		StateID: &f.states["pending-reminder"].ID, PendingUntil: &until,
	}); err != nil {
		t.Fatal(err)
	}

	expect(at(23, 9, 30), map[model.PromiseKind]stands{
		first:    {model.PromiseBroken, 63*60 + 50, 50},
		next:     {model.PromiseSuspended, 0, 0},
		solution: {model.PromiseRunning, -390, -330},
	})

	now = at(23, 10, 0)

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
		StateID: &f.states["closed"].ID,
	}); err != nil {
		t.Fatal(err)
	}

	for _, read := range []time.Time{at(23, 10, 0), at(27, 12, 0)} {
		expect(read, map[model.PromiseKind]stands{
			first:    {model.PromiseBroken, 63*60 + 50, 50},
			solution: {model.PromiseKept, -6 * 60, -5 * 60},
		})
	}
}

// A ticket finished without an answer the customer saw meets the promise of one
// as it meets the solution's, in time or too late, and a level that warns of
// nothing names no moment for a warning. Counted around the clock, where the
// level names no calendar and the installation none either, an hour of the wall is
// an hour of service time.
func TestFinishingATicketMeetsTheFirstAnswersPromise(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	plain, err := f.levels.Save(ctx, &model.ServiceLevel{Name: "Plain", FirstResponseMinutes: 60, Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	opened := time.Date(2026, time.November, 20, 9, 0, 0, 0, time.UTC)

	for minutes, want := range map[int]stands{20: {model.PromiseKept, -40, -40}, 90: {model.PromiseBroken, 30, 30}} {
		f.tickets.WithClock(func() time.Time { return opened })

		ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
			Title: ptr("Settled on the telephone"), QueueID: &f.desk.ID, Body: ptr("It works."), ServiceLevelID: &plain.ID,
		})
		if err != nil {
			t.Fatal(err)
		}

		finished := opened.Add(time.Duration(minutes) * time.Minute)
		f.tickets.WithClock(func() time.Time { return finished })

		if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{
			StateID: &f.states["closed"].ID,
		}); err != nil {
			t.Fatal(err)
		}

		promises := f.promisesOf(t, ticket)
		met := promises[model.PromiseFirstResponse]

		if got := (stands{met.State, int(met.Off.Minutes()), int(met.ServiceOff.Minutes())}); len(promises) != 1 ||
			got != want || met.WarnAt != nil || met.KeptAt == nil || !met.KeptAt.Equal(finished) {
			t.Errorf("finished after %d minutes the ticket's promises are %+v; want the first answer's alone, %v", minutes, promises, want)
		}
	}
}

// A ticket waiting under a level that promises no next answer is not shown one
// standing still, because it is owed none once it waits no longer either.
func TestAWaitingTicketIsPromisedNoNextAnswerWhereItsLevelPromisesNone(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	plain, err := f.levels.Save(ctx, &model.ServiceLevel{Name: "Plain", FirstResponseMinutes: 60, Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	until := time.Now().Add(time.Hour)

	ticket, err := f.tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer"), QueueID: &f.desk.ID, Body: ptr("It jams."), ServiceLevelID: &plain.ID,
		StateID: &f.states["pending-reminder"].ID, PendingUntil: &until,
	})
	if err != nil {
		t.Fatal(err)
	}

	promises := f.promisesOf(t, ticket)
	if _, first := promises[model.PromiseFirstResponse]; !first || len(promises) != 1 {
		t.Errorf("the waiting ticket is promised %+v, want its first answer alone", promises)
	}
}
