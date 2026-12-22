package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// answeredLock is a ticket of Carl's held by an agent, locked or not and in the
// state given, once Carl has answered it - and the lines of history the answer
// wrote about its lock.
func (f portalTickets) answeredLock(
	t *testing.T,
	owner *uint,
	locked bool,
	state string,
) (*model.Ticket, []model.HistoryEntry) {
	t.Helper()

	ctx := context.Background()
	ticket := f.forContact(t, f.carl, "Printer")

	held, _ := f.repo.GetByID(ctx, ticket.ID)
	held.OwnerID = owner
	held.StateID = f.states[state].ID

	if locked {
		since := time.Now().Add(-time.Hour)
		held.Locked, held.LockedAt = true, &since
	}

	if _, err := f.repo.Update(ctx, held, nil); err != nil {
		t.Fatal(err)
	}

	*f.events = nil

	if _, err := f.tickets.AnswerFromPortal(ctx, f.customer, ticket.ID,
		command.PortalAnswerCommand{Body: ptr("It is back.")}); err != nil {
		t.Fatalf("answer the ticket: %v", err)
	}

	after, _ := f.repo.GetByID(ctx, ticket.ID)
	history, _ := f.repo.History(ctx, ticket.ID)

	return after, slices.DeleteFunc(history, func(entry model.HistoryEntry) bool {
		return entry.Event != model.HistoryLock
	})
}

// A finished ticket a customer's answer opens again is locked for the owner who
// had it where its team says so, from the answer on: whoever knows the case
// goes on with it. Not where the team does not say it, not where nobody owned
// the ticket, and not where the ticket was only waiting - it was nobody's case
// to take up again.
func TestAnAnswerLocksAFinishedTicketForItsOwnerWhereTheTeamSaysSo(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)
	agent := f.agentUser.ID

	if ticket, history := f.answeredLock(t, &agent, false, "closed"); ticket.Locked || len(history) != 0 {
		t.Errorf("answered in a team that does not lock again, the ticket is locked %v with %v", ticket.Locked, history)
	}

	f.desk.FollowUpLock = true
	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	ticket, history := f.answeredLock(t, &agent, false, "closed")
	if !ticket.Locked || ticket.OwnerID == nil || *ticket.OwnerID != agent || ticket.StateID != f.states["open"].ID {
		t.Errorf("answered, the finished ticket is %+v; want it open and locked for its owner", ticket)
	}

	if ticket.LockedAt == nil || !ticket.LockedAt.Equal(ticket.UpdatedAt) {
		t.Errorf("the lock runs from %v; want it from the answer, at %v", ticket.LockedAt, ticket.UpdatedAt)
	}

	if len(history) != 1 || history[0].OldValue != "false" || history[0].NewValue != "true" {
		t.Errorf("the history says %+v about the lock; want one line saying it was taken", history)
	}

	if !slices.Contains(*f.events, model.EventTicketLockUpdate) {
		t.Errorf("the answer raised %v; want the lock among them", *f.events)
	}

	if ticket, history := f.answeredLock(t, nil, false, "closed"); ticket.Locked || len(history) != 0 {
		t.Errorf("a finished ticket nobody owned is locked %v with %v", ticket.Locked, history)
	}

	if ticket, history := f.answeredLock(t, &agent, false, "pending-reminder"); ticket.Locked || len(history) != 0 {
		t.Errorf("a ticket that only waited is locked %v with %v", ticket.Locked, history)
	}
}

// A lock keeps a ticket for somebody, so a customer's answer does not wait
// under one with nobody behind it: it frees the ticket whose owner is out of
// use, works in the team no more or is away with nobody covering, whatever
// state the ticket is in, and locks none for such an owner. A colleague who
// covers and is at work stands behind the lock as the owner would.
func TestAnAnswerDoesNotWaitUnderALockNobodyIsBehind(t *testing.T) {
	ctx := context.Background()
	today := model.CalendarDay(time.Now())
	away := func(substitute *uint) *model.OutOfOffice {
		return &model.OutOfOffice{Start: today.AddDate(0, 0, -1), End: today.AddDate(0, 0, 1), SubstituteID: substitute}
	}

	outOfUse := func(f portalTickets, user *model.User) error {
		now := time.Now()
		user.DeactivatedAt = &now

		return f.users.SetAccess(ctx, user)
	}

	for name, each := range map[string]struct {
		behind bool
		set    func(f portalTickets, owner, colleague *model.User) error
	}{
		"at work": {true, func(portalTickets, *model.User, *model.User) error { return nil }},
		"out of use": {false, func(f portalTickets, owner, _ *model.User) error {
			return outOfUse(f, owner)
		}},
		"no more in the team": {false, func(f portalTickets, owner, _ *model.User) error {
			owner.HoldRoles([]uint{f.ticketFixture.customer.RoleID})

			return f.users.SetRole(ctx, owner)
		}},
		"away with nobody covering": {false, func(f portalTickets, owner, _ *model.User) error {
			return f.users.SetOutOfOffice(ctx, owner.ID, away(nil))
		}},
		"away and covered": {true, func(f portalTickets, owner, colleague *model.User) error {
			return f.users.SetOutOfOffice(ctx, owner.ID, away(&colleague.ID))
		}},
		"away, the cover away too": {false, func(f portalTickets, owner, colleague *model.User) error {
			if err := f.users.SetOutOfOffice(ctx, colleague.ID, away(nil)); err != nil {
				return err
			}

			return f.users.SetOutOfOffice(ctx, owner.ID, away(&colleague.ID))
		}},
		"away, the cover out of use": {false, func(f portalTickets, owner, colleague *model.User) error {
			if err := outOfUse(f, colleague); err != nil {
				return err
			}

			return f.users.SetOutOfOffice(ctx, owner.ID, away(&colleague.ID))
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPortalTickets(t)

			f.desk.FollowUpLock = true
			if _, err := f.queues.Update(ctx, f.desk); err != nil {
				t.Fatal(err)
			}

			owner, err := f.users.Save(ctx, &model.User{Name: "Olga Owner", Email: "olga@example.com",
				RoleID: f.agentUser.RoleID, RoleIDs: f.agentUser.RoleIDs})
			if err != nil {
				t.Fatal(err)
			}

			colleague, err := f.users.Save(ctx, &model.User{Name: "Colin Colleague", Email: "colin@example.com",
				RoleID: f.agentUser.RoleID, RoleIDs: f.agentUser.RoleIDs})
			if err != nil {
				t.Fatal(err)
			}

			if err := each.set(f, owner, colleague); err != nil {
				t.Fatal(err)
			}

			for _, state := range []string{"open", "pending-reminder", "closed"} {
				ticket, history := f.answeredLock(t, &owner.ID, true, state)

				if ticket.Locked != each.behind || (ticket.LockedAt != nil) != each.behind {
					t.Errorf("answered while %s, the ticket is locked %v since %v; want %v", state, ticket.Locked,
						ticket.LockedAt, each.behind)
				}

				if (len(history) == 1) == each.behind {
					t.Errorf("answered while %s, the history says %+v about the lock", state, history)
				}

				if ticket.OwnerID == nil || *ticket.OwnerID != owner.ID {
					t.Errorf("answered while %s, the ticket is %v's; an answer takes nobody's ticket away", state, ticket.OwnerID)
				}
			}

			if ticket, _ := f.answeredLock(t, &owner.ID, false, "closed"); ticket.Locked != each.behind {
				t.Errorf("the finished ticket opened again is locked %v; want %v", ticket.Locked, each.behind)
			}
		})
	}
}
