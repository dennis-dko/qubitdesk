package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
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

// The tickets nobody owns, and those nobody is responsible for, are listed by
// asking for nobody, together with whatever else a listing asks for.
func TestAListingFindsTheTicketsNobodyHolds(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	for title, held := range map[string]struct{ owner, responsible *uint }{
		"owned":       {owner: &f.agentUser.ID},
		"answered":    {responsible: &f.agentUser.ID},
		"both":        {owner: &f.agentUser.ID, responsible: &f.agentUser.ID},
		"nobody's":    {},
		"nobody's #2": {},
	} {
		ticket := f.open(t, f.admin, f.desk, title)
		ticket.OwnerID, ticket.ResponsibleID = held.owner, held.responsible

		if _, err := f.repo.Update(ctx, ticket, nil); err != nil {
			t.Fatal(err)
		}
	}

	for what, tc := range map[string]struct {
		filter service.TicketListFilter
		want   []string
	}{
		"without an owner":             {service.TicketListFilter{WithoutOwner: true}, []string{"answered", "nobody's", "nobody's #2"}},
		"without a responsible agent":  {service.TicketListFilter{WithoutResponsible: true}, []string{"nobody's", "nobody's #2", "owned"}},
		"without either":               {service.TicketListFilter{WithoutOwner: true, WithoutResponsible: true}, []string{"nobody's", "nobody's #2"}},
		"without an owner, by words":   {service.TicketListFilter{WithoutOwner: true, Search: "#2"}, []string{"nobody's #2"}},
		"owned by an agent as before":  {service.TicketListFilter{OwnerID: f.agentUser.ID}, []string{"both", "owned"}},
		"asking nothing of who has it": {service.TicketListFilter{}, []string{"answered", "both", "nobody's", "nobody's #2", "owned"}},
	} {
		tickets, _, err := f.tickets.ListTickets(ctx, f.agent, tc.filter)
		if err != nil {
			t.Fatal(err)
		}

		titles := make([]string, 0, len(tickets))
		for _, ticket := range tickets {
			titles = append(titles, ticket.Title)
		}

		slices.Sort(titles)

		if !slices.Equal(titles, tc.want) {
			t.Errorf("the tickets %s are %q, want %q", what, titles, tc.want)
		}
	}
}

// A listing by state, by type or by queue runs as the page writes them: a
// shipped word in the caller's language, capitals and accents aside, a number
// by its value, and a queue right behind the one it sits under.
func TestAListingIsOrderedByWhatItsCallerReads(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	opened := func(title string, shape func(*model.Ticket)) {
		t.Helper()

		ticket := f.open(t, f.admin, f.desk, title)
		shape(ticket)

		if _, err := f.repo.Update(ctx, ticket, nil); err != nil {
			t.Fatal(err)
		}
	}

	runs := func(what, language string, by repository.TicketSortKey, want ...string) {
		t.Helper()

		reader := *f.admin.User
		reader.Language = language

		tickets, _, err := f.tickets.ListTickets(ctx,
			&service.Principal{User: &reader, Role: f.admin.Role, Permissions: f.admin.Permissions},
			service.TicketListFilter{Sort: repository.TicketSort{By: by, Ascending: true}, Search: what})
		if err != nil {
			t.Fatal(err)
		}

		titles := make([]string, 0, len(tickets))
		for _, ticket := range tickets {
			titles = append(titles, strings.TrimPrefix(ticket.Title, what+" "))
		}

		if !slices.Equal(titles, want) {
			t.Errorf("by %s in %q the listing is %q, want %q", by, language, titles, want)
		}
	}

	for _, name := range []string{"open", "merged", "new", "closed", "pending-reminder"} {
		opened("state "+name, func(ticket *model.Ticket) { ticket.StateID = f.states[name].ID })
	}

	runs("state", model.LanguageEnglish, repository.SortByState, "closed", "merged", "new", "open", "pending-reminder")
	runs("state", model.LanguageGerman, repository.SortByState, "closed", "new", "open", "pending-reminder", "merged")

	for _, name := range []string{"Zubehör", "team 10", "Änderung", "Team 2", "incident", "Aktion", "Probe"} {
		kind, err := f.catalog.Types.Save(ctx, &model.TicketType{Name: name, Valid: true})
		if err != nil {
			t.Fatal(err)
		}

		opened("type "+name, func(ticket *model.Ticket) { ticket.TypeID = kind.ID })
	}

	runs("type", model.LanguageEnglish, repository.SortByType,
		"Aktion", "Änderung", "incident", "Probe", "Team 2", "team 10", "Zubehör")
	runs("type", model.LanguageGerman, repository.SortByType,
		"Aktion", "Änderung", "Probe", "incident", "Team 2", "team 10", "Zubehör")

	parents := map[string]*uint{"Service Desk 2": nil, "Monitoring": &f.desk.ID, "Accounts": nil}
	for _, name := range []string{"Service Desk 2", "Monitoring", "Accounts"} {
		queue, err := f.queues.Save(ctx, &model.Queue{
			Name: name, ParentID: parents[name], Valid: true, FollowUp: model.FollowUpReopen,
		})
		if err != nil {
			t.Fatal(err)
		}

		opened("queue "+name, func(ticket *model.Ticket) { ticket.QueueID = queue.ID })
	}

	opened("queue Service Desk", func(*model.Ticket) {})

	runs("queue", model.LanguageEnglish, repository.SortByQueue, "Accounts", "Service Desk", "Monitoring", "Service Desk 2")
}
