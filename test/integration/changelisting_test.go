//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// Changes are listed in the order asked for, narrowed by what each picked, by who
// manages, builds or works on it and by every word of a search, and counted as they are
// narrowed, on every database. What is somebody's to do leaves them with it; a change
// that says nothing in what the list runs by comes last either way; each says which states
// it may move on to, as it does on its own; and what the listing does not know is refused by
// the name it was asked by.
func TestChangesAreListedAndCountedAsTheyAreAskedForOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	zoe := a.signInAsGrantedAdministrator(admin, "Zoe Manager", "zoe@example.com")

	value := func(class, name string) uint { return catalogValue(t, admin, "ITSM::ChangeManagement::"+class, name) }
	state := func(name string) uint { return value("Change::State", name) }
	on := func(day int) string { return time.Date(2027, 1, day, 20, 0, 0, 0, time.UTC).Format(time.RFC3339) }

	idOf := func(c *client) uint {
		t.Helper()

		var me struct {
			User userResponse `json:"user"`
		}

		c.must(c.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

		return me.User.ID
	}

	administrator, manager, worker := idOf(admin), idOf(zoe), idOf(agent)
	made := map[string]changeResponse{}

	for _, written := range []struct {
		title  string
		says   map[string]any
		moves  []string
		orders []map[string]any
		done   bool
	}{
		{"Core switch", map[string]any{"categoryId": value("Category", "5-very-high"), "impactId": value("Impact", "4-high"),
			"managerId": manager, "builderId": manager, "requestedAt": on(3), "justification": "Two outages in a month."},
			nil, []map[string]any{
				{"title": "Unplug it", "agentId": worker, "plannedStartAt": on(12), "plannedEndAt": on(13)},
				{"title": "Order it", "plannedStartAt": on(10), "plannedEndAt": on(11)},
			}, false},
		{"audit", map[string]any{"categoryId": value("Category", "1-very-low"), "impactId": value("Impact", "1-very-low"),
			"managerId": administrator}, []string{"retracted"}, nil, false},
		{"VPN gateway", map[string]any{"builderId": administrator, "requestedAt": on(1), "description": "Current model."},
			[]string{"in-progress"}, []map[string]any{
				{"title": "Install it", "agentId": worker, "plannedStartAt": on(5), "plannedEndAt": on(28)},
			}, true},
	} {
		var change changeResponse

		written.says["title"] = written.title
		admin.must(admin.api(http.MethodPost, "/changes", written.says), http.StatusCreated, http.StatusOK).Data(t, &change)

		for _, order := range written.orders {
			var work workOrderResponse

			admin.must(admin.api(http.MethodPost, path("/changes/", change.ID, "/work-orders"), order), http.StatusCreated,
				http.StatusOK).Data(t, &work)

			for _, step := range []string{"accepted", "ready", "in-progress", "closed"} {
				if written.done {
					admin.must(admin.api(http.MethodPut, path("/work-orders/", work.ID),
						map[string]any{"stateId": value("WorkOrder::State", step)}), http.StatusOK)
				}
			}
		}

		for _, step := range written.moves {
			admin.must(admin.api(http.MethodPut, path("/changes/", change.ID), map[string]any{"stateId": state(step)}),
				http.StatusOK)
		}

		made[written.title] = change
	}

	expect := func(c *client, asked string, total uint, want ...string) {
		t.Helper()

		var listed listOf[changeResponse]

		c.must(c.api(http.MethodGet, "/changes?"+asked, nil), http.StatusOK).Data(t, &listed)

		var found []string
		for _, change := range listed.Items {
			found = append(found, change.Title)
		}

		if !slices.Equal(found, want) || listed.TotalCount != total {
			t.Errorf("/changes?%s lists %q of %d, want %q of %d", asked, found, listed.TotalCount, want, total)
		}
	}

	for by, want := range map[string]struct{ rising, falling []string }{
		"number":       {[]string{"Core switch", "audit", "VPN gateway"}, []string{"VPN gateway", "audit", "Core switch"}},
		"title":        {[]string{"audit", "Core switch", "VPN gateway"}, []string{"VPN gateway", "Core switch", "audit"}},
		"state":        {[]string{"VPN gateway", "Core switch", "audit"}, []string{"audit", "Core switch", "VPN gateway"}},
		"priority":     {[]string{"audit", "VPN gateway", "Core switch"}, []string{"Core switch", "VPN gateway", "audit"}},
		"category":     {[]string{"audit", "VPN gateway", "Core switch"}, []string{"Core switch", "VPN gateway", "audit"}},
		"impact":       {[]string{"audit", "VPN gateway", "Core switch"}, []string{"Core switch", "VPN gateway", "audit"}},
		"manager":      {[]string{"audit", "Core switch", "VPN gateway"}, []string{"Core switch", "audit", "VPN gateway"}},
		"builder":      {[]string{"VPN gateway", "Core switch", "audit"}, []string{"Core switch", "VPN gateway", "audit"}},
		"requested":    {[]string{"VPN gateway", "Core switch", "audit"}, []string{"Core switch", "VPN gateway", "audit"}},
		"plannedStart": {[]string{"VPN gateway", "Core switch", "audit"}, []string{"Core switch", "VPN gateway", "audit"}},
		"plannedEnd":   {[]string{"Core switch", "VPN gateway", "audit"}, []string{"VPN gateway", "Core switch", "audit"}},
		"workOrders":   {[]string{"audit", "VPN gateway", "Core switch"}, []string{"Core switch", "VPN gateway", "audit"}},
	} {
		expect(admin, "sort="+by+"&order=asc", 3, want.rising...)
		expect(admin, "sort="+by, 3, want.falling...)
		expect(admin, "sort="+by+"&order=asc&limit=2&page=2", 3, want.rising[2])
	}

	byTitle := "&sort=title&order=asc"

	expect(admin, "unfinished=true"+byTitle, 2, "Core switch", "VPN gateway")
	expect(admin, path("state=", state("retracted"), ",", state("requested"), byTitle), 2, "audit", "Core switch")
	expect(admin, path("unfinished=true&state=", state("retracted")), 0)
	expect(admin, path("category=", value("Category", "3-normal")), 1, "VPN gateway")
	expect(admin, path("impact=", value("Impact", "4-high")), 1, "Core switch")
	expect(admin, path("priority=", value("Priority", "5-very-high")), 1, "Core switch")
	expect(admin, path("id=", made["audit"].ID, ",", made["VPN gateway"].ID, byTitle), 2, "audit", "VPN gateway")

	expect(admin, "mine=true"+byTitle, 2, "audit", "VPN gateway")
	expect(zoe, "mine=true", 1, "Core switch")
	expect(agent, "mine=true", 0)
	expect(admin, "manager=me", 1, "audit")
	expect(agent, path("builder=", manager), 1, "Core switch")
	expect(agent, "agent=me"+byTitle, 2, "Core switch", "VPN gateway")
	expect(agent, "agent=me&unfinished=true", 1, "Core switch")

	// Every word as it is not written there: PostgreSQL alone tells the two apart.
	expect(agent, "q=core+TWO", 1, "Core switch")
	expect(agent, "q=current*model", 1, "VPN gateway")
	expect(agent, "q=switch+model", 0)
	expect(agent, "q=Change%23"+made["audit"].Number, 1, "audit")

	admin.must(admin.api(http.MethodPut, "/settings/sysconfig/Change::Hook", map[string]any{"value": "RFC-"}),
		http.StatusOK, http.StatusNoContent)
	expect(agent, "q=rfc-"+made["audit"].Number, 1, "audit")

	var listed listOf[changeResponse]

	agent.must(agent.api(http.MethodGet, "/changes", nil), http.StatusOK).Data(t, &listed)

	for _, change := range listed.Items {
		var alone changeResponse

		agent.must(agent.api(http.MethodGet, path("/changes/", change.ID), nil), http.StatusOK).Data(t, &alone)

		if change.NextStateIDs == nil || !slices.Equal(change.NextStateIDs, alone.NextStateIDs) {
			t.Errorf("listed, %s may move on to %v, and on its own to %v", change.Title, change.NextStateIDs, alone.NextStateIDs)
		}
	}

	type standing struct {
		StateID uint `json:"stateId"`
		Ends    bool `json:"ends"`
		Count   uint `json:"count"`
	}

	counted := func(c *client, asked string) map[uint]standing {
		t.Helper()

		var counts listOf[standing]

		c.must(c.api(http.MethodGet, "/changes/breakdown?"+asked, nil), http.StatusOK).Data(t, &counts)

		found := map[uint]standing{}
		for _, count := range counts.Items {
			found[count.StateID] = count
		}

		return found
	}

	if counts := counted(agent, "agent=me"); len(counts) != 10 || counts[state("requested")] != (standing{state("requested"), false, 1}) ||
		counts[state("in-progress")] != (standing{state("in-progress"), false, 1}) ||
		counts[state("retracted")] != (standing{state("retracted"), true, 0}) {
		t.Errorf("what the agent has a work order in is counted as %+v", counts)
	}

	if counts := counted(admin, "q=audit"); counts[state("retracted")] != (standing{state("retracted"), true, 1}) ||
		counts[state("requested")].Count != 0 {
		t.Errorf("what says audit is counted as %+v", counts)
	}

	refused := func(asked, name string) {
		t.Helper()

		answer := agent.api(http.MethodGet, "/changes"+asked, nil)
		if answer.Status != http.StatusBadRequest || !slices.Equal(refusalOf(t, answer).Param, []string{name}) {
			t.Errorf("/changes%s was answered %d: %s", asked, answer.Status, answer.Body)
		}
	}

	for asked, name := range map[string]string{
		"sort=colour": "sort", "order=up": "order", "unfinished=no": "unfinished", "mine=1": "mine", "manager=none": "manager",
		"builder=Zoe": "builder", "agent=none": "agent", "state=open": "state", "category=1,x": "category", "impact=x": "impact",
		"priority=x": "priority", "id=1,x": "id", "limit=201": "limit", "page=-1": "page", "q=" + strings.Repeat("word+", 11): "q",
	} {
		refused("?"+asked, name)
	}

	refused("/breakdown?mine=yes", "mine")
}

// A change is made after another with that one's work orders, planned from the moment
// named, and a correction of what somebody has changed meanwhile is refused, on every
// database.
func TestAChangeIsMadeAfterAnotherAndKeptFromAStaleCorrectionOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)
	at := func(day, hour int) time.Time { return time.Date(2027, 1, day, hour, 0, 0, 0, time.UTC) }

	var first, second changeResponse

	admin.must(admin.api(http.MethodPost, "/changes", map[string]any{"title": "Patch the servers in January",
		"requestedAt": at(8, 12)}), http.StatusCreated, http.StatusOK).Data(t, &first)

	for _, order := range []map[string]any{
		{"title": "Check them", "plannedStartAt": at(11, 6), "plannedEndAt": at(11, 7)},
		{"title": "Patch them", "plannedStartAt": at(10, 20), "plannedEndAt": at(10, 23), "plannedMinutes": 180},
	} {
		admin.must(admin.api(http.MethodPost, path("/changes/", first.ID, "/work-orders"), order), http.StatusCreated,
			http.StatusOK)
	}

	admin.must(admin.api(http.MethodPost, "/changes", map[string]any{"title": "Patch the servers in February",
		"workOrdersOf": first.ID, "plannedStartAt": at(38, 20)}), http.StatusCreated, http.StatusOK).Data(t, &second)

	if second.WorkOrders != 2 || second.PlannedStartAt == nil || !second.PlannedStartAt.Equal(at(38, 20)) {
		t.Errorf("the change made after it is %+v, want its two work orders planned from the seventh of February", second)
	}

	var orders listOf[struct {
		Title          string    `json:"title"`
		PlannedStartAt time.Time `json:"plannedStartAt"`
		PlannedEndAt   time.Time `json:"plannedEndAt"`
		PlannedMinutes int       `json:"plannedMinutes"`
	}]

	admin.must(admin.api(http.MethodGet, path("/changes/", second.ID, "/work-orders"), nil), http.StatusOK).Data(t, &orders)

	if len(orders.Items) != 2 || orders.Items[0].Title != "Patch them" || orders.Items[0].PlannedMinutes != 180 ||
		!orders.Items[0].PlannedEndAt.Equal(at(38, 23)) || !orders.Items[1].PlannedStartAt.Equal(at(39, 6)) ||
		!orders.Items[1].PlannedEndAt.Equal(at(39, 7)) {
		t.Errorf("its work orders are %+v, want each as long after the first as it was", orders.Items)
	}

	refused := admin.api(http.MethodPost, "/changes", map[string]any{"title": "Patch nothing", "workOrdersOf": 4711})
	if refused.Status != http.StatusBadRequest || !slices.Equal(refusalOf(t, refused).Param, []string{"workOrdersOf"}) {
		t.Errorf("a change after one there is not was answered %d: %s", refused.Status, refused.Body)
	}

	route := path("/changes/", first.ID)

	type versioned struct {
		Version   string    `json:"version"`
		ChangedAt time.Time `json:"changedAt"`
	}

	var opened, saved versioned

	admin.must(admin.api(http.MethodGet, route, nil), http.StatusOK).Data(t, &opened)
	admin.must(admin.api(http.MethodPut, route, map[string]any{"requestedAt": at(8, 12), "version": opened.Version}),
		http.StatusOK).Data(t, &saved)

	if opened.Version == "" || saved != opened {
		t.Errorf("a correction that says the same answered %+v, want the change as it was: %+v", saved, opened)
	}

	admin.must(admin.api(http.MethodPut, route, map[string]any{"description": "Every one.", "version": opened.Version}),
		http.StatusOK).Data(t, &saved)

	if saved.Version == opened.Version {
		t.Error("a change that says something else has the version it had")
	}

	// The priority somebody gives it is taken away again for the one it was ranked at.
	priority := func(name string) uint { return catalogValue(t, admin, "ITSM::ChangeManagement::Priority", name) }

	for _, correction := range []struct {
		says map[string]any
		want uint
	}{
		{map[string]any{"priorityId": priority("5-very-high")}, priority("5-very-high")},
		{map[string]any{"clearPriority": true}, priority("3-normal")},
	} {
		var got struct {
			PriorityID uint `json:"priorityId"`
		}

		admin.must(admin.api(http.MethodPut, route, correction.says), http.StatusOK).Data(t, &got)

		if got.PriorityID != correction.want {
			t.Errorf("corrected with %v the change has the priority %d, want %d", correction.says, got.PriorityID, correction.want)
		}
	}

	stale := admin.api(http.MethodPut, route, map[string]any{"title": "Patch some", "version": opened.Version})
	if stale.Status != http.StatusConflict || refusalOf(t, stale).Code != "changedMeanwhile" {
		t.Errorf("a stale correction was answered %d: %s", stale.Status, stale.Body)
	}
}
