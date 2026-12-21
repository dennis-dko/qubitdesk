package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A widget shows a search its agent may run - their own, or one another agent
// shares - as a list, a count or a chart; one naming another agent's private
// search, a chart counting by nothing, or a list, a refresh or a kind out of
// bounds is refused. A widget whose search stops being shared is kept,
// showing nothing, and can still be renamed; the widgets stand in the order
// their agent gives them, which has to name each of them; and nobody else's
// widget is found.
func TestAWidgetShowsASearchItsAgentMayRun(t *testing.T) {
	ctx := context.Background()
	searchRepo := memory.NewTicketSearchRepository()
	searches := service.NewTicketSearchApplicationService(searchRepo)
	widgets := service.NewDashboardWidgetApplicationService(memory.NewDashboardWidgetRepository(), searchRepo)
	agnes := &service.Principal{User: &model.User{ID: 1, Name: "Agnes"}}
	bert := &service.Principal{User: &model.User{ID: 2, Name: "Bert"}}

	mine, err := searches.Save(ctx, agnes, "Mine", "owner=me", false)
	if err != nil {
		t.Fatal(err)
	}

	shared, err := searches.Save(ctx, bert, "Overdue", "overdue=true", true)
	if err != nil {
		t.Fatal(err)
	}

	private, err := searches.Save(ctx, bert, "Bert's", "owner=me", false)
	if err != nil {
		t.Fatal(err)
	}

	count, err := widgets.Create(ctx, agnes, command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("count")})
	if err != nil || count.Widget.Rows != 10 || count.Search == nil {
		t.Fatalf("a count of her own search answered %+v, %v", count, err)
	}

	chart, err := widgets.Create(ctx, agnes, command.DashboardWidgetCommand{
		SearchID: &shared.ID, Kind: ptr("chart"), Breakdown: ptr("state"), RefreshSeconds: ptr(60),
	})
	if err != nil || chart.Search == nil || chart.Search.Name != "Overdue" {
		t.Fatalf("a chart of Bert's shared search answered %+v, %v", chart, err)
	}

	for _, tc := range []struct {
		name  string
		cmd   command.DashboardWidgetCommand
		field string
	}{
		{"no search", command.DashboardWidgetCommand{Kind: ptr("count")}, "searchId"},
		{"another agent's private search", command.DashboardWidgetCommand{SearchID: &private.ID, Kind: ptr("count")}, "searchId"},
		{"a chart counting by nothing", command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("chart")}, "breakdown"},
		{"a chart counting by a colour", command.DashboardWidgetCommand{
			SearchID: &mine.ID, Kind: ptr("chart"), Breakdown: ptr("colour"),
		}, "breakdown"},
		{"a list of nothing", command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("list"), Rows: ptr(0)}, "rows"},
		{"a list too long", command.DashboardWidgetCommand{
			SearchID: &mine.ID, Kind: ptr("list"), Rows: ptr(model.MaxWidgetRows + 1),
		}, "rows"},
		{"a refresh nobody offers", command.DashboardWidgetCommand{
			SearchID: &mine.ID, Kind: ptr("count"), RefreshSeconds: ptr(45),
		}, "refreshSeconds"},
		{"a kind nobody offers", command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("map")}, "kind"},
	} {
		_, err := widgets.Create(ctx, agnes, tc.cmd)
		invalidFields(t, err, tc.field)
	}

	unshared := false
	if _, err := searches.Change(ctx, bert, shared.ID, command.TicketSearchCommand{Shared: &unshared}); err != nil {
		t.Fatal(err)
	}

	listed, err := widgets.List(ctx, agnes)
	if err != nil || len(listed) != 2 || listed[1].Search != nil {
		t.Fatalf("Agnes's widgets read %+v, %v; want the chart kept without its search", listed, err)
	}

	renamed, err := widgets.Update(ctx, agnes, chart.Widget.ID, command.DashboardWidgetCommand{Title: ptr("Late")})
	if err != nil || renamed.Widget.Title != "Late" {
		t.Errorf("renaming the waiting chart answered %+v, %v", renamed, err)
	}

	invalidFields(t, widgets.Arrange(ctx, agnes, []uint{chart.Widget.ID}), "ids")

	if err := widgets.Arrange(ctx, agnes, []uint{chart.Widget.ID, count.Widget.ID}); err != nil {
		t.Fatal(err)
	}

	if listed, _ := widgets.List(ctx, agnes); listed[0].Widget.ID != chart.Widget.ID {
		t.Errorf("the widgets stand %+v; want the chart first, as arranged", listed)
	}

	if err := widgets.Delete(ctx, bert, count.Widget.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("Bert taking Agnes's widget away answered %v; want it not found", err)
	}

	for i := len(listed); i < model.MaxDashboardWidgets; i++ {
		if _, err := widgets.Create(ctx, agnes, command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("count")}); err != nil {
			t.Fatalf("widget %d was refused: %v", i, err)
		}
	}

	if _, err := widgets.Create(ctx, agnes, command.DashboardWidgetCommand{SearchID: &mine.ID, Kind: ptr("count")}); errorCode(err) != "widgetLimit" {
		t.Errorf("a widget past the most an account keeps answered %v; want it refused", err)
	}
}

// An agent with no widgets of their own is shown the dashboard their role
// offers, and makes it theirs - a copy - the moment they add to it; going back
// shows the role's again. An administrator offers the dashboard they arranged
// to a role only where every widget shows a search shared with every agent,
// and a role taken back offers nothing.
func TestAnAgentStartsWithTheirRolesDashboard(t *testing.T) {
	ctx := context.Background()
	roles := memory.NewRoleRepository(nil)
	searchRepo := memory.NewTicketSearchRepository()
	own := memory.NewDashboardWidgetRepository()
	searches := service.NewTicketSearchApplicationService(searchRepo)
	widgets := service.NewDashboardWidgetApplicationService(own, searchRepo).
		WithRoleDashboards(memory.NewRoleDashboardRepository(own), roles)

	agentRole, err := roles.GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatal(err)
	}

	admin := &service.Principal{User: &model.User{ID: 1, Name: "Ada"}}
	agnes := &service.Principal{User: &model.User{ID: 2, Name: "Agnes"}, Role: agentRole}

	shared, err := searches.Save(ctx, admin, "Overdue", "overdue=true", true)
	if err != nil {
		t.Fatal(err)
	}

	private, err := searches.Save(ctx, admin, "Mine", "owner=me", false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := widgets.Create(ctx, admin, command.DashboardWidgetCommand{SearchID: &shared.ID, Kind: ptr("count")}); err != nil {
		t.Fatal(err)
	}

	unshared, err := widgets.Create(ctx, admin, command.DashboardWidgetCommand{SearchID: &private.ID, Kind: ptr("list")})
	if err != nil {
		t.Fatal(err)
	}

	if err := widgets.OfferToRole(ctx, admin, agentRole.ID); errorCode(err) != "widgetSearchNotShared" {
		t.Errorf("offering a dashboard with a search not shared answered %v; want it refused", err)
	}

	if err := widgets.Delete(ctx, admin, unshared.Widget.ID); err != nil {
		t.Fatal(err)
	}

	if err := widgets.OfferToRole(ctx, admin, agentRole.ID); err != nil {
		t.Fatalf("offering the dashboard to the agents answered %v", err)
	}

	inherited, err := widgets.List(ctx, agnes)
	if err != nil || len(inherited) != 1 || !inherited[0].Inherited || inherited[0].Search == nil {
		t.Fatalf("Agnes is shown %+v, %v; want her role's count, inherited", inherited, err)
	}

	if _, err := widgets.Create(ctx, agnes, command.DashboardWidgetCommand{
		SearchID: &shared.ID, Kind: ptr("chart"), Breakdown: ptr("queue"),
	}); err != nil {
		t.Fatal(err)
	}

	mine, err := widgets.List(ctx, agnes)
	if err != nil || len(mine) != 2 || mine[0].Inherited || mine[0].Widget.Kind != model.WidgetCount ||
		mine[1].Widget.Kind != model.WidgetChart {
		t.Fatalf("after adding a chart Agnes keeps %+v, %v; want her copy of the count, then the chart", mine, err)
	}

	if err := widgets.Reset(ctx, agnes); err != nil {
		t.Fatal(err)
	}

	if back, _ := widgets.List(ctx, agnes); len(back) != 1 || !back[0].Inherited {
		t.Errorf("after going back Agnes is shown %+v; want her role's dashboard again", back)
	}

	if err := widgets.ClearRole(ctx, agentRole.ID); err != nil {
		t.Fatal(err)
	}

	if nothing, _ := widgets.List(ctx, agnes); len(nothing) != 0 {
		t.Errorf("once the role offers nothing Agnes is shown %+v", nothing)
	}

	if _, err := widgets.RoleDashboard(ctx, 999); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("the dashboard of a role not there answered %v; want it not found", err)
	}
}
