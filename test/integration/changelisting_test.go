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
// that says nothing in what the list runs by comes last either way; and what the listing
// does not know is refused by the name it was asked by.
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

// A correction says which version of the change it was made to, and is refused once
// somebody has changed that, on every database.
func TestAChangeIsKeptFromAStaleCorrectionOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)
	wanted := time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)

	var first changeResponse

	admin.must(admin.api(http.MethodPost, "/changes", map[string]any{"title": "Patch the servers in January",
		"requestedAt": wanted}), http.StatusCreated, http.StatusOK).Data(t, &first)

	route := path("/changes/", first.ID)

	type versioned struct {
		Version   string    `json:"version"`
		ChangedAt time.Time `json:"changedAt"`
	}

	var opened, saved versioned

	admin.must(admin.api(http.MethodGet, route, nil), http.StatusOK).Data(t, &opened)
	admin.must(admin.api(http.MethodPut, route, map[string]any{"requestedAt": wanted, "version": opened.Version}),
		http.StatusOK).Data(t, &saved)

	if opened.Version == "" || saved != opened {
		t.Errorf("a correction that says the same answered %+v, want the change as it was: %+v", saved, opened)
	}

	admin.must(admin.api(http.MethodPut, route, map[string]any{"description": "Every one.", "version": opened.Version}),
		http.StatusOK).Data(t, &saved)

	if saved.Version == opened.Version {
		t.Error("a change that says something else has the version it had")
	}

	stale := admin.api(http.MethodPut, route, map[string]any{"title": "Patch some", "version": opened.Version})
	if stale.Status != http.StatusConflict || refusalOf(t, stale).Code != "changedMeanwhile" {
		t.Errorf("a stale correction was answered %d: %s", stale.Status, stale.Body)
	}
}
