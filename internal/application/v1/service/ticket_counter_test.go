package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// The bar counts what is an agent's own and still to do: the tickets they own,
// watch and hold locked, each kind with how many of them hold something they
// have yet to read. A colleague's tickets, finished ones and those in a queue
// they do not reach count for nothing.
func TestTheBarCountsWhatIsTheAgentsOwnAndStillToDo(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	me, colleague := f.agentUser.ID, f.admin.User.ID

	change := func(ticket *model.Ticket, cmd command.UpdateTicketCommand) {
		t.Helper()

		if _, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, cmd); err != nil {
			t.Fatal(err)
		}
	}

	locked, finished := true, f.states["closed"].ID

	// Opened by a colleague, so that what each says is unread, but for the one
	// the agent has read.
	change(f.open(t, f.admin, f.desk, "Owned"), command.UpdateTicketCommand{OwnerID: &me})

	held := f.open(t, f.admin, f.desk, "Owned and locked")
	change(held, command.UpdateTicketCommand{OwnerID: &me, Locked: &locked})

	if _, err := f.tickets.MarkRead(ctx, f.agent, held.ID, nil); err != nil {
		t.Fatal(err)
	}

	watched := f.open(t, f.admin, f.desk, "Watched, and locked by a colleague")
	change(watched, command.UpdateTicketCommand{OwnerID: &colleague, Locked: &locked})

	over := f.open(t, f.admin, f.desk, "Finished")
	change(over, command.UpdateTicketCommand{OwnerID: &me, StateID: &finished})

	// Moved by the repository, because the service lets go of an owner who cannot
	// work where a ticket goes.
	gone := f.open(t, f.admin, f.desk, "In a queue the agent no longer reaches")
	change(gone, command.UpdateTicketCommand{OwnerID: &me, Locked: &locked})
	gone.QueueID, gone.OwnerID, gone.Locked = f.hidden.ID, &me, true

	if _, err := f.repo.Update(ctx, gone, nil); err != nil {
		t.Fatal(err)
	}

	for _, ticket := range []*model.Ticket{watched, over} {
		if err := f.tickets.SetWatching(ctx, f.agent, ticket.ID, true); err != nil {
			t.Fatal(err)
		}
	}

	counters, err := f.tickets.Counters(ctx, f.agent)
	if err != nil {
		t.Fatal(err)
	}

	want := service.TicketCounters{
		Owned:   service.TicketCounter{All: 2, Unread: 1},
		Watched: service.TicketCounter{All: 1, Unread: 1},
		Locked:  service.TicketCounter{All: 1},
	}
	if *counters != want {
		t.Errorf("the bar counts %+v, want %+v", *counters, want)
	}

	nobody, err := f.tickets.Counters(ctx, &service.Principal{Permissions: model.AgentPermissions()})
	if err != nil || *nobody != (service.TicketCounters{}) {
		t.Errorf("where nobody is signed in the bar counts %+v (%v), want nothing", *nobody, err)
	}
}

// Every queue an agent reaches is counted by the tickets still to do in it,
// those nobody holds locked apart, and by its own alone: a queue below another
// adds nothing to it, and one that holds none says so. The queues the agent
// follows are named as such, and nobody else's are.
func TestEveryReachedQueueCountsItsOwnTicketsStillToDo(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	locked, finished := true, f.states["closed"].ID

	below, err := f.queues.Save(ctx, &model.Queue{
		Name: "Printers", ParentID: &f.desk.ID, Valid: true, FollowUp: model.FollowUpReopen,
		Access: []model.QueueAccess{{RoleID: f.agent.Role.ID, Level: model.AccessWrite}},
	})
	if err != nil {
		t.Fatal(err)
	}

	f.queues.Follow(below.ID, f.agentUser.ID)
	f.queues.Follow(f.desk.ID, f.admin.User.ID)

	f.open(t, f.admin, f.desk, "Free")
	f.open(t, f.admin, below, "Free, a queue further down")
	f.open(t, f.admin, f.hidden, "In a queue the agent does not reach")

	for title, cmd := range map[string]command.UpdateTicketCommand{
		"Locked": {OwnerID: &f.agentUser.ID, Locked: &locked}, "Finished": {StateID: &finished},
	} {
		ticket := f.open(t, f.admin, f.desk, title)
		if _, err := f.tickets.UpdateTicket(ctx, f.admin, ticket.ID, cmd); err != nil {
			t.Fatal(err)
		}
	}

	counts, err := f.tickets.QueueCounts(ctx, f.agent)
	if err != nil {
		t.Fatal(err)
	}

	want := map[uint]service.QueueCount{
		f.desk.ID:     {QueueID: f.desk.ID, Free: 1, All: 2},
		below.ID:      {QueueID: below.ID, Free: 1, All: 1, Followed: true},
		f.readOnly.ID: {QueueID: f.readOnly.ID},
	}

	if len(counts) != len(want) {
		t.Errorf("%d queues are counted, want the %d the agent reaches: %+v", len(counts), len(want), counts)
	}

	for _, count := range counts {
		if count != want[count.QueueID] {
			t.Errorf("queue %d counts %+v, want %+v", count.QueueID, count, want[count.QueueID])
		}
	}
}

// An installation none of whose states leaves anything to do counts nothing: an
// empty list of states would ask for every ticket instead.
func TestNothingIsStillToDoWhereEveryStateFinishes(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	ticket := f.open(t, f.admin, f.desk, "Printer")
	ticket.OwnerID = &f.agentUser.ID

	if _, err := f.repo.Update(ctx, ticket, nil); err != nil {
		t.Fatal(err)
	}

	for _, state := range f.states {
		if state.Type != model.StateTypeClosed && state.Type != model.StateTypeMerged {
			if err := f.stateRepo.Delete(ctx, state.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	counters, err := f.tickets.Counters(ctx, f.agent)
	if err != nil || *counters != (service.TicketCounters{}) {
		t.Errorf("the bar counts %+v (%v), want nothing", counters, err)
	}

	counts, err := f.tickets.QueueCounts(ctx, f.agent)
	if err != nil {
		t.Fatal(err)
	}

	for _, count := range counts {
		if count.All != 0 || count.Free != 0 {
			t.Errorf("queue %d counts %+v, want nothing", count.QueueID, count)
		}
	}
}
