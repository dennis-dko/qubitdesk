package sqldb_test

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// numbered lists the ids of the tickets found, so a failure says which.
func numbered(found []*model.Ticket) []uint {
	ids := make([]uint, 0, len(found))
	for _, ticket := range found {
		ids = append(ids, ticket.ID)
	}

	return ids
}

// set changes rows the way no repository method would, to stage a ticket.
func (tables ticketTables) set(t *testing.T, query string, args ...any) {
	t.Helper()

	if _, err := tables.db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// waitingState is the state seeded to close a ticket once its moment comes.
func (tables ticketTables) waitingState(t *testing.T) uint {
	t.Helper()

	var waiting uint
	if err := tables.db.QueryRow("SELECT id FROM ticket_states WHERE name = 'pending-auto-close'").Scan(&waiting); err != nil {
		t.Fatal(err)
	}

	return waiting
}

// The housekeeping finds the tickets of a waiting state whose moment has come,
// and the locked tickets - and nothing else.
func TestTheHousekeepingFindsWhatItIsFor(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	waiting := tables.waitingState(t)

	due := tables.create(t, "Printer", at, 0)
	later := tables.create(t, "Scanner", at, 0)
	locked := tables.create(t, "Monitor", at, 0)

	tables.set(t, "UPDATE tickets SET state_id = ?, pending_until = ? WHERE id = ?", waiting, at.Add(time.Hour), due.ID)
	tables.set(t, "UPDATE tickets SET state_id = ?, pending_until = ? WHERE id = ?", waiting, at.Add(3*time.Hour), later.ID)
	tables.set(t, "UPDATE tickets SET locked = ?, locked_at = ? WHERE id = ?", true, at, locked.ID)

	found, err := tables.tickets.PendingDue(ctx, []uint{waiting}, at.Add(2*time.Hour))
	if err != nil || len(found) != 1 || found[0].ID != due.ID {
		t.Errorf("two hours in, the waits over are %v, %v; want the printer's alone, %d", numbered(found), err, due.ID)
	}

	if none, err := tables.tickets.PendingDue(ctx, nil, at.Add(2*time.Hour)); err != nil || len(none) != 0 {
		t.Errorf("no waiting states found %v, %v", numbered(none), err)
	}

	held, err := tables.tickets.LockedTickets(ctx)
	if err != nil || len(held) != 1 || held[0].ID != locked.ID || held[0].LockedAt == nil {
		t.Errorf("the locked tickets are %v, %v; want the monitor, %d, with its moment", numbered(held), err, locked.ID)
	}
}

// A wait that ends writes only while the ticket still waits in the state it
// was found in for a moment that has come - and, freeing the lock, only while
// it is still locked - with its history only where it wrote, and nothing but
// what it is for.
func TestAWaitEndsOnlyWhileItIsStillOver(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	waiting := tables.waitingState(t)
	over := at.Add(2 * time.Hour)

	tickets := map[string]*model.Ticket{}
	for _, title := range []string{"Printer", "Router", "Phone"} {
		tickets[title] = tables.create(t, title, at, 0)
		tables.set(t, "UPDATE tickets SET state_id = ?, pending_until = ? WHERE id = ?",
			waiting, at.Add(time.Hour), tickets[title].ID)
	}

	for _, title := range []string{"Printer", "Phone"} {
		tables.set(t, "UPDATE tickets SET locked = ?, locked_at = ? WHERE id = ?", true, at, tickets[title].ID)
	}

	written := func(title string) int {
		history, err := tables.tickets.History(ctx, tickets[title].ID)
		if err != nil {
			t.Fatal(err)
		}

		return len(history)
	}

	closing := func(title string) (*model.Ticket, []model.HistoryEntry) {
		return &model.Ticket{ID: tickets[title].ID, StateID: tables.closed, ClosedAt: &over, UpdatedAt: over},
			[]model.HistoryEntry{{TicketID: tickets[title].ID, At: over, Actor: model.SenderSystem, Event: model.HistoryState}}
	}

	before := written("Printer")
	printer, line := closing("Printer")

	// Whatever the service worked out is owed next goes in with the move.
	owed := over.Add(2 * time.Hour)
	printer.UpdateDue = &owed

	if wrote, err := tables.tickets.EndWait(ctx, printer, tables.open, true, over, line); err != nil || wrote {
		t.Errorf("a ticket no longer in the state it was found in was moved: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.EndWait(ctx, printer, waiting, true, at.Add(30*time.Minute), line); err != nil || wrote {
		t.Errorf("a ticket whose moment had not come was moved: %v, %v", wrote, err)
	}

	if after := written("Printer"); after != before {
		t.Errorf("writes that changed nothing wrote %d history lines", after-before)
	}

	if wrote, err := tables.tickets.EndWait(ctx, printer, waiting, true, over, line); err != nil || !wrote {
		t.Fatalf("a wait that is over did not end: %v, %v", wrote, err)
	}

	read, err := tables.tickets.GetByID(ctx, printer.ID)
	if err != nil || read.StateID != tables.closed || read.ClosedAt == nil || read.PendingUntil != nil ||
		read.Locked || read.LockedAt != nil || read.Title != "Printer" || written("Printer") != before+1 ||
		read.UpdateDue == nil || !read.UpdateDue.Equal(owed) {
		t.Errorf("the printer reads %+v, %v; want it closed and free, waiting for nothing, under its title, "+
			"owing what it was worked out to owe, with one line more", read, err)
	}

	router, line := closing("Router")

	if wrote, err := tables.tickets.EndWait(ctx, router, waiting, true, over, line); err != nil || wrote {
		t.Errorf("a lock that was not there was freed: %v, %v", wrote, err)
	}

	phone, line := closing("Phone")
	phone.UpdateDue = &owed

	if wrote, err := tables.tickets.EndWait(ctx, phone, waiting, false, over, line); err != nil || !wrote {
		t.Fatalf("a wait that is over did not end: %v, %v", wrote, err)
	}

	if read, err := tables.tickets.GetByID(ctx, phone.ID); err != nil || !read.Locked || read.LockedAt == nil ||
		!read.LockedAt.Equal(at) || read.UpdateDue == nil || !read.UpdateDue.Equal(owed) {
		t.Errorf("the phone reads %+v, %v; want its lock left as it was and what it owes written", read, err)
	}
}

// A lock is freed only once it has run its time, while the ticket is still
// locked and in a state a lock runs out in, and then nothing but the lock
// changes; an answer the customer sees starts its time again.
func TestALockIsFreedOnlyOnceItHasRunItsTime(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	working := []uint{tables.open}

	scanner := tables.create(t, "Scanner", at, 0)
	keyboard := tables.create(t, "Keyboard", at, 0)
	tables.set(t, "UPDATE tickets SET locked = ?, locked_at = ? WHERE id = ?", true, at, scanner.ID)

	line := []model.HistoryEntry{{TicketID: scanner.ID, At: at, Actor: model.SenderSystem, Event: model.HistoryLock}}

	if wrote, err := tables.tickets.FreeLock(ctx, scanner.ID, at.Add(10*time.Minute).Add(-30*time.Minute), working, at.Add(10*time.Minute), line); err != nil || wrote {
		t.Errorf("a lock ten minutes old was freed: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.FreeLock(ctx, keyboard.ID, at.Add(time.Hour).Add(-30*time.Minute), working, at.Add(time.Hour), line); err != nil || wrote {
		t.Errorf("a ticket nobody locked was freed: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.FreeLock(ctx, scanner.ID, at.Add(time.Hour).Add(-30*time.Minute), []uint{tables.closed}, at.Add(time.Hour), line); err != nil || wrote {
		t.Errorf("a ticket in a state not named was freed: %v, %v", wrote, err)
	}

	answered := at.Add(time.Hour)
	if _, err := tables.tickets.AddArticle(ctx, &model.Article{
		TicketID: scanner.ID, Sender: model.SenderAgent, Channel: model.ChannelNote, CustomerVisible: true,
		Body: "A new one is on its way.", CreatedAt: answered,
	}, nil, nil, true, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := tables.tickets.AddArticle(ctx, &model.Article{
		TicketID: keyboard.ID, Sender: model.SenderAgent, Channel: model.ChannelNote, CustomerVisible: true,
		Body: "Which one?", CreatedAt: answered,
	}, nil, nil, true, nil); err != nil {
		t.Fatal(err)
	}

	if read, _ := tables.tickets.GetByID(ctx, keyboard.ID); read.Locked || read.LockedAt != nil {
		t.Errorf("an answer gave a ticket nobody locked a lock's moment: %+v", read)
	}

	if _, err := tables.tickets.AddArticle(ctx, &model.Article{
		TicketID: scanner.ID, Sender: model.SenderAgent, Channel: model.ChannelNote,
		Body: "Ordered.", CreatedAt: answered.Add(10 * time.Minute),
	}, nil, nil, false, nil); err != nil {
		t.Fatal(err)
	}

	if read, _ := tables.tickets.GetByID(ctx, scanner.ID); read.LockedAt == nil || !read.LockedAt.Equal(answered) {
		t.Fatalf("after an answer and a note the lock counts from %v, want the answer's moment %v", read.LockedAt, answered)
	}

	if wrote, err := tables.tickets.FreeLock(ctx, scanner.ID, answered.Add(20*time.Minute).Add(-30*time.Minute), working, answered.Add(20*time.Minute), line); err != nil || wrote {
		t.Errorf("a lock answered under twenty minutes ago was freed: %v, %v", wrote, err)
	}

	freedAt := answered.Add(time.Hour)
	if wrote, err := tables.tickets.FreeLock(ctx, scanner.ID, freedAt.Add(-30*time.Minute), working, freedAt, line); err != nil || !wrote {
		t.Fatalf("a lock that had run its time was kept: %v, %v", wrote, err)
	}

	if read, err := tables.tickets.GetByID(ctx, scanner.ID); err != nil || read.Locked || read.LockedAt != nil ||
		!read.UpdatedAt.Equal(freedAt) || read.Title != "Scanner" {
		t.Errorf("the scanner reads %+v, %v; want it free as of the moment it was freed, under its title", read, err)
	}
}

// A job's filter finds, in SQL, the tickets Matches takes - any group's, a
// group's where each of its conditions holds - the oldest first and no more
// than the limit: one of the ids and none of them, a ticket naming nobody being
// none, and one of no id taking nothing and none of no id everything, which is
// how a filter asking an absence of nobody away is resolved; nothing named or
// something; yes or no; a text found case aside, its
// wildcard characters found as themselves; a promise run out, a finished ticket
// being owed none any more; and a wait whose moment has come, at it or after it, a
// ticket waiting for none being no such.
func TestAJobsFilterFindsTheTicketsItTakes(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	now := at.Add(2 * time.Hour)

	printer := tables.create(t, "Printer at 100%", at, 0)
	scanner := tables.create(t, "Scanner", at, 0)
	monitor := tables.create(t, "Monitor", at, 0)

	tables.set(t, "UPDATE tickets SET state_id = ?, closed_at = ?, first_response_due = ? WHERE id = ?",
		tables.closed, now, at.Add(time.Hour), monitor.ID)
	tables.set(t, "UPDATE tickets SET locked = ?, locked_at = ? WHERE id = ?", true, at, scanner.ID)
	agent := tables.agent(t)
	tables.set(t, "UPDATE tickets SET owner_id = ? WHERE id = ?", agent, scanner.ID)
	tables.set(t, "UPDATE tickets SET first_response_due = ? WHERE id = ?", at.Add(time.Hour), printer.ID)
	tables.set(t, "UPDATE tickets SET pending_until = ? WHERE id = ?", now, scanner.ID)
	tables.set(t, "UPDATE tickets SET pending_until = ? WHERE id = ?", now.Add(time.Minute), monitor.ID)

	owner := strconv.FormatUint(uint64(agent), 10)
	text := func(operator model.ConditionOperator, value string) model.TicketCondition {
		return model.TicketCondition{Field: model.FieldTitle, Operator: operator, Values: []string{value}}
	}

	for name, tc := range map[string]struct {
		filter model.TicketFilter
		limit  int
		want   []uint
	}{
		"the desk":          {asked(idsIn(model.FieldQueue, tables.desk)), 10, []uint{printer.ID, scanner.ID, monitor.ID}},
		"open in the desk":  {asked(idsIn(model.FieldQueue, tables.desk), idsIn(model.FieldState, tables.open)), 10, []uint{printer.ID, scanner.ID}},
		"locked":            {asked(yesNo(model.FieldLocked, true)), 10, []uint{scanner.ID}},
		"free and closed":   {asked(yesNo(model.FieldLocked, false), idsIn(model.FieldState, tables.closed)), 10, []uint{monitor.ID}},
		"the two oldest":    {asked(idsIn(model.FieldPriority, tables.normal)), 2, []uint{printer.ID, scanner.ID}},
		"a type nothing is": {asked(idsIn(model.FieldType, 9999)), 10, []uint{}},
		"locked, or closed": {model.TicketFilter{Groups: []model.TicketConditionGroup{
			{Conditions: []model.TicketCondition{yesNo(model.FieldLocked, true)}},
			{Conditions: []model.TicketCondition{idsIn(model.FieldState, tables.closed)}},
		}}, 10, []uint{scanner.ID, monitor.ID}},
		"not that owner, nobody's too": {asked(model.TicketCondition{Field: model.FieldOwner, Operator: model.OperatorNotIn,
			Values: []string{owner}}), 10, []uint{printer.ID, monitor.ID}},
		"one of no owner": {asked(model.TicketCondition{Field: model.FieldOwner, Operator: model.OperatorIn}), 10, []uint{}},
		"none of no owner, nobody's too": {asked(model.TicketCondition{Field: model.FieldOwner, Operator: model.OperatorNotIn}),
			10, []uint{printer.ID, scanner.ID, monitor.ID}},
		"owned by nobody":  {asked(model.TicketCondition{Field: model.FieldOwner, Operator: model.OperatorEmpty}), 10, []uint{printer.ID, monitor.ID}},
		"owned":            {asked(model.TicketCondition{Field: model.FieldOwner, Operator: model.OperatorNotEmpty}), 10, []uint{scanner.ID}},
		"the title":        {asked(text(model.OperatorContains, "SCAN")), 10, []uint{scanner.ID}},
		"a percent sign":   {asked(text(model.OperatorContains, "100%")), 10, []uint{printer.ID}},
		"not in the title": {asked(text(model.OperatorNotContains, "o")), 10, []uint{printer.ID, scanner.ID}},
		"an underscore":    {asked(text(model.OperatorContains, "_")), 10, []uint{}},
		"run out":          {asked(yesNo(model.FieldEscalated, true)), 10, []uint{printer.ID}},
		"not run out":      {asked(yesNo(model.FieldEscalated, false)), 10, []uint{scanner.ID, monitor.ID}},
		"a wait over":      {asked(yesNo(model.FieldPendingOver, true)), 10, []uint{scanner.ID}},
		"no wait over":     {asked(yesNo(model.FieldPendingOver, false)), 10, []uint{printer.ID, monitor.ID}},
		"asking nothing":   {model.TicketFilter{}, 10, []uint{printer.ID, scanner.ID, monitor.ID}},
	} {
		got, err := tables.tickets.Matching(ctx, tc.filter, now, tc.limit)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s found %v, %v; want %v", name, got, err, tc.want)
		}
	}
}

// A job kept before filters had groups - its criteria a list of ids for each
// field and the lock - is read as a filter of one group asking the same.
func TestAJobKeptWithCriteriaIsReadAsAFilter(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)

	tables.set(t, "INSERT INTO jobs (name, description, valid, criteria) VALUES (?, ?, ?, ?)",
		"Kept", "", true, `{"queueIds":[3],"locked":true}`)

	jobs, err := sqldb.NewJobRepository(tables.db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// Beside the job an installation ships for an owner who is away.
	at := slices.IndexFunc(jobs, func(job *model.Job) bool { return job.Name == "Kept" })
	if at < 0 {
		t.Fatalf("the kept job is not among %d read", len(jobs))
	}

	if want := asked(idsIn(model.FieldQueue, 3), yesNo(model.FieldLocked, true)); !reflect.DeepEqual(jobs[at].Filter, want) {
		t.Errorf("the kept job reads %+v; want %+v", jobs[at].Filter, want)
	}
}

// A reminder is recorded for the wait it was found with, once: one for another
// moment, and a second as if the ticket had never been reminded, change
// nothing. The moment it was recorded at reads back as the one the next is
// recorded against, and a change written whole from a ticket read before it
// does not put the older moment back.
func TestAReminderIsRecordedOnlyForTheWaitItWasFoundWith(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)

	printer := tables.create(t, "Printer", at, 0)
	tables.set(t, "UPDATE tickets SET state_id = ?, pending_until = ? WHERE id = ?",
		tables.waitingState(t), at.Add(time.Hour), printer.ID)

	found, err := tables.tickets.GetByID(ctx, printer.ID)
	if err != nil || found.PendingUntil == nil {
		t.Fatalf("the waiting ticket reads %+v, %v", found, err)
	}

	if wrote, err := tables.tickets.Remind(ctx, printer.ID, found.PendingUntil.Add(time.Minute), nil, at.Add(2*time.Hour)); err != nil || wrote {
		t.Errorf("a reminder for another moment was recorded: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.Remind(ctx, printer.ID, *found.PendingUntil, nil, at.Add(2*time.Hour)); err != nil || !wrote {
		t.Fatalf("the reminder for the moment the ticket waits for was not recorded: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.Remind(ctx, printer.ID, *found.PendingUntil, nil, at.Add(3*time.Hour)); err != nil || wrote {
		t.Errorf("a ticket reminded since it was found was reminded again as if never: %v, %v", wrote, err)
	}

	reminded, err := tables.tickets.GetByID(ctx, printer.ID)
	if err != nil || reminded.RemindedAt == nil || !reminded.RemindedAt.Equal(at.Add(2*time.Hour)) {
		t.Fatalf("the ticket reads reminded at %v, %v; want %v", reminded.RemindedAt, err, at.Add(2*time.Hour))
	}

	if wrote, err := tables.tickets.Remind(ctx, printer.ID, *reminded.PendingUntil, reminded.RemindedAt, at.Add(26*time.Hour)); err != nil || !wrote {
		t.Fatalf("the next day's reminder, recorded against the last one, was refused: %v, %v", wrote, err)
	}

	found.Title = "Printer jams"
	if _, err := tables.tickets.Update(ctx, found, nil); err != nil {
		t.Fatal(err)
	}

	if after, err := tables.tickets.GetByID(ctx, printer.ID); err != nil || after.RemindedAt == nil ||
		!after.RemindedAt.Equal(at.Add(26*time.Hour)) || after.Title != "Printer jams" {
		t.Errorf("after a change from a ticket read before, it reads %+v, %v; want the newest reminder kept", after, err)
	}
}

// An escalation is recorded over the record the ticket was read with, once: a
// second over the same record, as if nothing had been told, changes nothing;
// what was recorded reads back with its moments and is the record the next is
// written over; and a change written whole from a ticket read before leaves
// it as it is. Only a ticket under a level, unfinished, with a promise still
// to keep is owed anything - and the level reads back what it warns at.
func TestAnEscalationIsRecordedOnlyOverTheRecordItWasFoundWith(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)

	gold, err := sqldb.NewServiceLevelRepository(tables.db, sqldb.DialectSQLite).Save(ctx,
		&model.ServiceLevel{Name: "Gold", FirstResponseMinutes: 60, WarnPercent: 80, Valid: true})
	if err != nil || gold.WarnPercent != 80 {
		t.Fatalf("the level reads back %+v, %v; want it warning at 80", gold, err)
	}

	printer := tables.create(t, "Printer", at, 0)
	answered := tables.create(t, "Scanner", at, 0)
	finished := tables.create(t, "Monitor", at, 0)
	unowed := tables.create(t, "Keyboard", at, 0)

	for _, id := range []uint{printer.ID, answered.ID, finished.ID} {
		tables.set(t, "UPDATE tickets SET service_level_id = ?, first_response_due = ? WHERE id = ?",
			gold.ID, at.Add(time.Hour), id)
	}

	tables.set(t, "UPDATE tickets SET first_response_at = ? WHERE id = ?", at, answered.ID)
	tables.set(t, "UPDATE tickets SET closed_at = ? WHERE id = ?", at, finished.ID)

	owed, err := tables.tickets.OwedTickets(ctx)
	if err != nil || !slices.Equal(numbered(owed), []uint{printer.ID}) {
		t.Fatalf("owed %v, %v; want the printer alone, not %d, %d or %d", numbered(owed), err,
			answered.ID, finished.ID, unowed.ID)
	}

	found := owed[0]
	warned := map[model.TicketEvent]time.Time{model.EventTicketFirstResponseWarning: at.Add(time.Hour)}

	if wrote, err := tables.tickets.Escalate(ctx, found, warned); err != nil || !wrote {
		t.Fatalf("the warning was not recorded: %v, %v", wrote, err)
	}

	if wrote, err := tables.tickets.Escalate(ctx, found, warned); err != nil || wrote {
		t.Errorf("a ticket told since it was found was told again as if nothing had been: %v, %v", wrote, err)
	}

	told, err := tables.tickets.GetByID(ctx, printer.ID)
	if err != nil || !told.Escalations[model.EventTicketFirstResponseWarning].Equal(at.Add(time.Hour)) {
		t.Fatalf("the ticket reads told %v, %v; want the warning for %v", told.Escalations, err, at.Add(time.Hour))
	}

	overdue := map[model.TicketEvent]time.Time{
		model.EventTicketFirstResponseWarning: at.Add(time.Hour), model.EventTicketFirstResponseOverdue: at.Add(time.Hour),
	}

	if wrote, err := tables.tickets.Escalate(ctx, told, overdue); err != nil || !wrote {
		t.Fatalf("the overrun, recorded over the warning, was refused: %v, %v", wrote, err)
	}

	found.Title = "Printer jams"
	if _, err := tables.tickets.Update(ctx, found, nil); err != nil {
		t.Fatal(err)
	}

	if after, err := tables.tickets.GetByID(ctx, printer.ID); err != nil || len(after.Escalations) != 2 ||
		after.Title != "Printer jams" {
		t.Errorf("after a change from a ticket read before, it reads told %v and titled %q, %v; want both kept",
			after.Escalations, after.Title, err)
	}
}
