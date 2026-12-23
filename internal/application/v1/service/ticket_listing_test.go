package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A listing looks in the queues it names, in those its agent follows, or in
// both where it asks for both, and only ever in those they reach. Somebody
// following none, and nobody at all, is not shown everything instead.
func TestAListingLooksInTheQueuesItNamesAndTheOnesItsAgentFollows(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	below, err := f.queues.Save(ctx, &model.Queue{
		Name: "Printers", ParentID: &f.desk.ID, Valid: true, FollowUp: model.FollowUpReopen,
		Access: []model.QueueAccess{{RoleID: f.agent.Role.ID, Level: model.AccessWrite}},
	})
	if err != nil {
		t.Fatal(err)
	}

	for title, queue := range map[string]*model.Queue{
		"desk": f.desk, "below": below, "read": f.readOnly, "hidden": f.hidden,
	} {
		f.open(t, f.admin, queue, title)
	}

	finds := func(what string, caller *service.Principal, filter service.TicketListFilter, want ...string) {
		t.Helper()

		tickets, total, err := f.tickets.ListTickets(ctx, caller, filter)
		if err != nil {
			t.Fatal(err)
		}

		titles := make([]string, 0, len(tickets))
		for _, ticket := range tickets {
			titles = append(titles, ticket.Title)
		}

		slices.Sort(titles)
		slices.Sort(want)

		if !slices.Equal(titles, want) || total != uint(len(want)) {
			t.Errorf("%s lists %q (%d), want %q", what, titles, total, want)
		}
	}

	nobody := &service.Principal{Permissions: model.AgentPermissions(), Role: f.agent.Role}
	mine := service.TicketListFilter{Followed: true}

	finds("two queues", f.agent, service.TicketListFilter{QueueIDs: []uint{f.desk.ID, f.readOnly.ID}}, "desk", "read")
	finds("a queue that is not reached", f.agent, service.TicketListFilter{QueueIDs: []uint{f.hidden.ID}})
	finds("the followed ones of somebody following none", f.agent, mine)

	f.queues.Follow(below.ID, f.agentUser.ID)
	f.queues.Follow(f.hidden.ID, f.agentUser.ID)

	finds("the followed ones", f.agent, mine, "below")
	finds("the followed ones and another", f.agent,
		service.TicketListFilter{QueueIDs: []uint{f.desk.ID}, Followed: true}, "below", "desk")
	finds("the followed ones of a colleague", f.admin, mine)
	finds("the followed ones of nobody", nobody, mine)
}
