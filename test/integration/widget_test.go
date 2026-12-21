//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
)

// widgetList is the widgets on the caller's overview, as the API hands them out.
type widgetList struct {
	Items []struct {
		ID       uint            `json:"id"`
		Kind     string          `json:"kind"`
		SearchID uint            `json:"searchId"`
		Search   *map[string]any `json:"search"`
	} `json:"items"`
}

// A widget is kept on every database in the order its agent gives it, and goes
// with its search: deleting a shared search takes it off every overview it was
// put on, and erasing an account takes its widgets and its searches with it -
// the widgets other agents put up from those searches included, which a
// database keeping its keys would otherwise refuse the erasure over.
func TestAWidgetIsKeptInItsPlaceAndGoesWithItsSearch(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)

	type saved struct {
		ID uint `json:"id"`
	}

	var shared, own, wera saved

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Overdue", "query": "overdue=true", "shared": true,
	}), http.StatusCreated).Data(t, &shared)
	agent.must(agent.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Mine", "query": "owner=me", "shared": true,
	}), http.StatusCreated).Data(t, &own)

	var count, list saved

	agent.must(agent.api(http.MethodPost, "/me/dashboard-widgets", map[string]any{
		"searchId": shared.ID, "kind": "count",
	}), http.StatusCreated).Data(t, &count)
	agent.must(agent.api(http.MethodPost, "/me/dashboard-widgets", map[string]any{
		"searchId": own.ID, "kind": "list", "rows": 5,
	}), http.StatusCreated).Data(t, &list)
	admin.must(admin.api(http.MethodPost, "/me/dashboard-widgets", map[string]any{
		"searchId": own.ID, "kind": "chart", "breakdown": "state",
	}), http.StatusCreated)

	agent.must(agent.api(http.MethodPut, "/me/dashboard-widgets/order", map[string]any{
		"ids": []uint{list.ID, count.ID},
	}), http.StatusOK)

	var widgets widgetList

	agent.must(agent.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 2 || widgets.Items[0].ID != list.ID || widgets.Items[1].Search == nil {
		t.Fatalf("the agent's widgets read %+v; want the list first and the count with its shared search", widgets.Items)
	}

	if got := admin.api(http.MethodDelete, "/me/dashboard-widgets/"+strconv.FormatUint(uint64(list.ID), 10), nil); got.Status != http.StatusNotFound {
		t.Errorf("the administrator taking the agent's widget away answered %d, want 404", got.Status)
	}

	admin.must(admin.api(http.MethodDelete, "/me/ticket-searches/"+strconv.FormatUint(uint64(shared.ID), 10), nil),
		http.StatusNoContent, http.StatusOK)
	agent.must(agent.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 1 || widgets.Items[0].ID != list.ID {
		t.Errorf("after the shared search was deleted the agent's widgets read %+v; want the list alone", widgets.Items)
	}

	var me struct {
		User userResponse `json:"user"`
	}

	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)
	wera.ID = me.User.ID

	admin.must(admin.api(http.MethodDelete, path("/users/", wera.ID), nil), http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 0 {
		t.Errorf("after the agent was erased the administrator keeps %+v; want the chart of her search gone", widgets.Items)
	}
}

// A role's dashboard is offered by the administrator, on every database: an
// agent of the role is shown it while they have none of their own, makes it
// theirs by adding a widget - their copy keeping the role's widget in front of
// the new one - and goes back to it by taking their own away. Deleting the
// search a role's widget shows takes that widget off the role's dashboard, and
// an agent may not offer a dashboard to a role.
func TestARolesDashboardIsWhereItsAgentsStart(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)

	var roles struct {
		Items []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/roles", nil), http.StatusOK).Data(t, &roles)

	var agentRole uint

	// The agent's main role, the one whose dashboard an agent starts with.
	for _, role := range roles.Items {
		if role.Name == agentRoles[0] {
			agentRole = role.ID
		}
	}

	type saved struct {
		ID uint `json:"id"`
	}

	var overdue, open saved

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Overdue", "query": "overdue=true", "shared": true,
	}), http.StatusCreated).Data(t, &overdue)
	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Open", "query": "unfinished=true", "shared": true,
	}), http.StatusCreated).Data(t, &open)
	admin.must(admin.api(http.MethodPost, "/me/dashboard-widgets", map[string]any{
		"searchId": overdue.ID, "kind": "count",
	}), http.StatusCreated)

	dashboard := path("/roles/", agentRole) + "/dashboard"

	if got := agent.api(http.MethodPut, dashboard, nil); got.Status != http.StatusForbidden {
		t.Errorf("an agent offering a dashboard to their role answered %d, want 403", got.Status)
	}

	admin.must(admin.api(http.MethodPut, dashboard, nil), http.StatusOK)

	var widgets struct {
		Items []struct {
			Kind      string `json:"kind"`
			SearchID  uint   `json:"searchId"`
			Inherited bool   `json:"inherited"`
		} `json:"items"`
	}

	agent.must(agent.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 1 || !widgets.Items[0].Inherited || widgets.Items[0].Kind != "count" {
		t.Fatalf("the agent is shown %+v; want the role's count, inherited", widgets.Items)
	}

	agent.must(agent.api(http.MethodPost, "/me/dashboard-widgets", map[string]any{
		"searchId": open.ID, "kind": "chart", "breakdown": "queue",
	}), http.StatusCreated)
	agent.must(agent.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 2 || widgets.Items[0].Inherited || widgets.Items[0].Kind != "count" ||
		widgets.Items[1].Kind != "chart" {
		t.Fatalf("after adding a chart the agent keeps %+v; want their copy of the count, then the chart", widgets.Items)
	}

	agent.must(agent.api(http.MethodDelete, "/me/dashboard-widgets", nil), http.StatusNoContent, http.StatusOK)
	agent.must(agent.api(http.MethodGet, "/me/dashboard-widgets", nil), http.StatusOK).Data(t, &widgets)

	if len(widgets.Items) != 1 || !widgets.Items[0].Inherited {
		t.Fatalf("after going back the agent is shown %+v; want the role's dashboard again", widgets.Items)
	}

	admin.must(admin.api(http.MethodDelete, "/me/ticket-searches/"+strconv.FormatUint(uint64(overdue.ID), 10), nil),
		http.StatusNoContent, http.StatusOK)

	var offered struct {
		Items []map[string]any `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, dashboard, nil), http.StatusOK).Data(t, &offered)

	if len(offered.Items) != 0 {
		t.Errorf("after its search was deleted the role still offers %+v", offered.Items)
	}
}
