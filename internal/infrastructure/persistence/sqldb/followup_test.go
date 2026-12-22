package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A customer's answer takes or frees the lock it was decided for, from its own
// moment on, and says so in the history it answers and in the history it keeps.
// Where somebody came between - another owner, a lock taken or freed meanwhile,
// another state than the one the answer found - theirs stands: the answer is
// written and nothing is said about the lock.
func TestAFollowUpTakesOrFreesTheLockItWasDecidedFor(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	opened := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	answered := opened.Add(26 * time.Hour)
	since := opened.Add(time.Hour)

	owner, colleague := twoAccounts(t, tables.db)

	for name, each := range map[string]struct {
		owner     *uint
		state     uint
		locked    bool
		reopens   bool
		lock      bool
		wantState uint
		want      bool
	}{
		"locks a finished ticket it opens": {
			owner: &owner.ID, state: tables.closed, reopens: true, lock: true, wantState: tables.open, want: true,
		},
		"frees a lock of an open ticket":    {owner: &owner.ID, state: tables.open, locked: true, wantState: tables.open},
		"frees a lock of one it opens":      {owner: &owner.ID, state: tables.closed, locked: true, reopens: true, wantState: tables.open},
		"leaves another owner's unlocked":   {owner: &colleague.ID, state: tables.closed, reopens: true, lock: true, wantState: tables.open},
		"leaves another owner's lock":       {owner: &colleague.ID, state: tables.open, locked: true, wantState: tables.open, want: true},
		"leaves a ticket nobody owns":       {state: tables.closed, reopens: true, lock: true, wantState: tables.open},
		"leaves a lock taken meanwhile":     {owner: &owner.ID, state: tables.closed, locked: true, reopens: true, lock: true, wantState: tables.open, want: true},
		"leaves one opened by somebody":     {owner: &owner.ID, state: tables.open, reopens: true, lock: true, wantState: tables.open},
		"leaves the lock of one opened too": {owner: &owner.ID, state: tables.open, locked: true, reopens: true, wantState: tables.open, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			ticket := tables.create(t, name, opened, 0)
			ticket.OwnerID, ticket.StateID, ticket.Locked = each.owner, each.state, each.locked

			if each.locked {
				ticket.LockedAt = &since
			}

			if _, err := tables.tickets.Update(ctx, ticket, nil); err != nil {
				t.Fatal(err)
			}

			said := model.HistoryEntry{TicketID: ticket.ID, At: answered, Actor: model.SenderCustomer, Event: model.HistoryArticle}
			lock := &model.Relocking{OwnerID: owner.ID, Locked: each.lock, History: model.HistoryEntry{
				TicketID: ticket.ID, At: answered, Actor: model.SenderCustomer, Event: model.HistoryLock,
			}}

			var reopen *model.Reopening
			if each.reopens {
				reopen = &model.Reopening{From: tables.closed, To: tables.open, History: model.HistoryEntry{
					TicketID: ticket.ID, At: answered, Actor: model.SenderCustomer, Event: model.HistoryState,
				}}
			}

			_, wrote, err := tables.tickets.AddFollowUp(ctx, &model.Article{
				TicketID: ticket.ID, Sender: model.SenderCustomer, Channel: model.ChannelWeb, Body: "Again.", CreatedAt: answered,
			}, []model.HistoryEntry{said}, reopen, lock, nil)
			if err != nil {
				t.Fatalf("write the answer: %v", err)
			}

			now, err := tables.tickets.GetByID(ctx, ticket.ID)
			if err != nil {
				t.Fatal(err)
			}

			if now.StateID != each.wantState || now.Locked != each.want {
				t.Errorf("the ticket is in state %d, locked %v; want state %d, locked %v", now.StateID, now.Locked,
					each.wantState, each.want)
			}

			taken := each.want && !each.locked
			if taken && (now.LockedAt == nil || !now.LockedAt.Equal(answered)) {
				t.Errorf("the lock taken runs from %v; want the answer's moment %v", now.LockedAt, answered)
			}

			if !each.want && now.LockedAt != nil {
				t.Errorf("a ticket that is free says it was locked at %v", now.LockedAt)
			}

			if each.want && each.locked && (now.LockedAt == nil || !now.LockedAt.Equal(since)) {
				t.Errorf("a lock left alone runs from %v; want %v as before", now.LockedAt, since)
			}

			about := func(entry model.HistoryEntry) bool { return entry.Event == model.HistoryLock }
			changed := each.want != each.locked

			if slices.ContainsFunc(wrote, about) != changed {
				t.Errorf("the answer says it wrote %+v; want the lock among it %v", wrote, changed)
			}

			kept, err := tables.tickets.History(ctx, ticket.ID)
			if err != nil || slices.ContainsFunc(kept, about) != changed {
				t.Errorf("the history keeps %+v, %v; want the lock among it %v", kept, err, changed)
			}
		})
	}
}
