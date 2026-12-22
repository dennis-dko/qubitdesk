package service_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// An agent lists the tickets they cover for: those whose owner or responsible
// agent is away today and names them to cover - none before the absence, none
// once nobody is named, never a ticket held by somebody here, and never one
// held by somebody away whom another colleague covers for.
func TestAnAgentListsTheTicketsTheyCoverFor(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	away := f.admin.User.ID

	colin, err := f.users.Save(ctx, &model.User{
		Name: "Colin Colleague", Email: "colin@example.com", RoleID: f.agentUser.RoleID, RoleIDs: f.agentUser.RoleIDs,
	})
	if err != nil {
		t.Fatal(err)
	}

	printer := f.open(t, f.admin, f.desk, "Printer")
	scanner := f.open(t, f.admin, f.desk, "Scanner")
	monitor := f.open(t, f.admin, f.desk, "Monitor")
	router := f.open(t, f.admin, f.desk, "Router")

	for id, cmd := range map[uint]command.UpdateTicketCommand{
		printer.ID: {OwnerID: &away},
		scanner.ID: {ResponsibleID: &away},
		monitor.ID: {OwnerID: &f.agentUser.ID},
		router.ID:  {OwnerID: &colin.ID},
	} {
		if _, err := f.tickets.UpdateTicket(ctx, f.admin, id, cmd); err != nil {
			t.Fatal(err)
		}
	}

	listed := func() []string {
		t.Helper()

		tickets, _, err := f.tickets.ListTickets(ctx, f.agent, service.TicketListFilter{CoveringFor: f.agentUser.ID})
		if err != nil {
			t.Fatal(err)
		}

		titles := make([]string, 0, len(tickets))
		for _, ticket := range tickets {
			titles = append(titles, ticket.Title)
		}

		slices.Sort(titles)

		return titles
	}

	if got := listed(); len(got) != 0 {
		t.Errorf("before anybody is away the agent covers for %v; want nothing", got)
	}

	today := model.CalendarDay(time.Now())
	absence := func(substitute *uint) {
		t.Helper()

		if err := f.users.SetOutOfOffice(ctx, away, &model.OutOfOffice{
			Start: today.AddDate(0, 0, -1), End: today.AddDate(0, 0, 1), SubstituteID: substitute,
		}); err != nil {
			t.Fatal(err)
		}
	}

	absence(&f.agentUser.ID)

	if err := f.users.SetOutOfOffice(ctx, colin.ID, &model.OutOfOffice{
		Start: today.AddDate(0, 0, -1), End: today.AddDate(0, 0, 1), SubstituteID: &away,
	}); err != nil {
		t.Fatal(err)
	}

	if got := listed(); !slices.Equal(got, []string{"Printer", "Scanner"}) {
		t.Errorf("while the administrator is away the agent covers for %v; want what the administrator holds", got)
	}

	absence(nil)

	if got := listed(); len(got) != 0 {
		t.Errorf("with nobody named to cover the agent covers for %v; want nothing", got)
	}
}

// The searches an installation shares from its first day are kept in the
// built-in administrator's name, shared, each once however often it is asked -
// and a search the administrator keeps under the name already is left alone.
func TestTheShippedSearchesAreSharedOnce(t *testing.T) {
	ctx := context.Background()
	searches := memory.NewTicketSearchRepository()
	shipping := service.NewTicketSearchApplicationService(searches)

	for range 2 {
		if err := shipping.ShipShared(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}

	kept, err := searches.List(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	if len(kept) != 1 || kept[0].Name != "Ticket Substitute" || !kept[0].Shared || kept[0].Query != "covering=true" {
		names := make([]string, 0, len(kept))
		for _, search := range kept {
			names = append(names, search.Name+" ("+search.Query+")")
		}

		t.Fatalf("the administrator keeps %v; want Ticket Substitute once, shared, asking covering=true", names)
	}

	own := memory.NewTicketSearchRepository()
	if _, err := own.Save(ctx, &model.TicketSearch{UserID: 1, Name: "Ticket Substitute", Query: "owner=me"}); err != nil {
		t.Fatal(err)
	}

	if err := service.NewTicketSearchApplicationService(own).ShipShared(ctx, 1); err != nil {
		t.Fatal(err)
	}

	if mine, _ := own.List(ctx, 1); len(mine) != 1 || mine[0].Query != "owner=me" || mine[0].Shared {
		t.Errorf("shipping over a search of the name kept %+v; want the administrator's own left as it was", mine)
	}
}
