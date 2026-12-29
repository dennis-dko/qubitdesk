//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// configItemCount is how many items of a class are in the same two states.
type configItemCount struct {
	ClassID           uint `json:"classId"`
	DeploymentStateID uint `json:"deploymentStateId"`
	IncidentStateID   uint `json:"incidentStateId"`
	Count             uint `json:"count"`
}

// The assets are listed in the order asked for and narrowed by their class and
// their states, and counted as they are narrowed, on every database: what is
// critical, and what is still in use, by what the general catalog says a state
// means. Whoever reads one class lists and counts that one, and an asset of an
// account that is gone comes last by who changed it. What the listing does not know
// is refused by the name it was asked by.
func TestAssetsAreListedAndCountedAsTheyAreAskedForOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	keeper := a.signInAsGrantedAdministrator(admin, "Zoe Keeper", "zoe@example.com")
	leaving := a.signInAsGrantedAdministrator(admin, "Adam Leaver", "adam@example.com")

	state := func(class, name string) uint { return catalogID(t, admin, "/general-catalog?class="+class, name) }
	deployed := func(name string) uint { return state("ITSM::ConfigItem::DeploymentState", name) }
	doing := func(name string) uint { return state("ITSM::Core::IncidentState", name) }

	stands := func(c *client, item configItem, deployment, incident uint) {
		t.Helper()

		c.must(c.api(http.MethodPost, path("/cmdb/items/", item.ID, "/versions"), map[string]any{
			"name": item.Name, "deploymentStateId": deployment, "incidentStateId": incident, "data": item.Version.Data,
		}), http.StatusCreated, http.StatusOK)
	}

	laptop := itemOf(t, admin, "computer", "laptop", nil)
	printer := itemOf(t, admin, "hardware", "Printer", nil)
	server := itemOf(t, admin, "computer", "Server", nil)
	depot := itemOf(t, admin, "location", "Depot", nil)

	stands(leaving, server, deployed("production"), doing("incident"))
	stands(admin, laptop, deployed("production"), doing("operational"))
	stands(keeper, depot, deployed("planned"), doing("warning"))
	stands(admin, printer, deployed("retired"), doing("incident"))

	expect := func(c *client, query string, total uint, want ...string) {
		t.Helper()

		var listed listOf[configItem]

		c.must(c.api(http.MethodGet, "/cmdb/items?"+query, nil), http.StatusOK).Data(t, &listed)

		var found []string
		for _, item := range listed.Items {
			found = append(found, item.Name)
		}

		if !slices.Equal(found, want) || listed.TotalCount != total {
			t.Errorf("%s lists %q of %d, want %q of %d", query, found, listed.TotalCount, want, total)
		}
	}

	counted := func(c *client, query string) []configItemCount {
		t.Helper()

		var counts listOf[configItemCount]

		c.must(c.api(http.MethodGet, "/cmdb/items/breakdown?"+query, nil), http.StatusOK).Data(t, &counts)

		return counts.Items
	}

	expect(admin, "", 4, "Depot", "laptop", "Printer", "Server")
	expect(admin, "order=desc", 4, "Server", "Printer", "laptop", "Depot")
	expect(admin, "sort=name&limit=3&page=2", 4, "Server")
	expect(admin, "sort=number", 4, "laptop", "Printer", "Server", "Depot")
	expect(admin, "sort=class", 4, "laptop", "Server", "Printer", "Depot")
	expect(admin, "sort=deploymentState", 4, "Depot", "laptop", "Server", "Printer")
	expect(admin, "sort=incidentState&order=desc", 4, "Depot", "laptop", "Printer", "Server")

	expect(admin, "critical=true", 3, "Depot", "Printer", "Server")
	expect(admin, "critical=true&inUse=true", 2, "Depot", "Server")
	expect(admin, path("class=", laptop.ClassID, ",", depot.ClassID, "&inUse=true&sort=class&order=desc"), 3,
		"Depot", "laptop", "Server")
	expect(admin, path("incidentState=", doing("incident"), "&deploymentState=", deployed("production")), 1, "Server")
	expect(admin, "q=TER+prin", 1, "Printer")
	expect(admin, "q=s*r", 1, "Server")
	expect(admin, path("q=", printer.Number, "+PRINTER"), 1, "Printer")
	expect(admin, "q=A%23"+printer.Number, 1, "Printer")
	expect(admin, path("id=", server.ID, ",", depot.ID), 2, "Depot", "Server")
	expect(admin, path("id=", server.ID, ",", depot.ID, "&incidentState=", doing("incident")), 1, "Server")

	admin.must(admin.api(http.MethodPut, "/settings/sysconfig/Asset::Hook", map[string]any{"value": "INV-"}),
		http.StatusOK, http.StatusNoContent)
	expect(admin, "q=inv-"+printer.Number, 1, "Printer")

	if got, want := counted(admin, "critical=true"), []configItemCount{
		{laptop.ClassID, deployed("production"), doing("incident"), 1},
		{printer.ClassID, deployed("retired"), doing("incident"), 1},
		{depot.ClassID, deployed("planned"), doing("warning"), 1},
	}; !slices.Equal(got, want) {
		t.Errorf("the critical assets are counted as %+v, want %+v", got, want)
	}

	var people listOf[userResponse]

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &people)

	gone := people.Items[slices.IndexFunc(people.Items, func(user userResponse) bool { return user.Name == "Adam Leaver" })]

	expect(admin, "sort=changedBy", 4, "Server", "laptop", "Printer", "Depot")
	admin.must(admin.api(http.MethodDelete, path("/users/", gone.ID), nil), http.StatusNoContent, http.StatusOK)
	expect(admin, "sort=changedBy", 4, "laptop", "Printer", "Depot", "Server")
	expect(admin, "sort=changedBy&order=desc", 4, "Depot", "laptop", "Printer", "Server")

	// By the moments themselves rather than by name: MySQL keeps them to the second,
	// and assets changed in the same one come by name.
	for query, before := range map[string]int{"sort=changed": 1, "sort=changed&order=desc": -1} {
		var listed listOf[struct {
			ChangedAt time.Time `json:"changedAt"`
		}]

		admin.must(admin.api(http.MethodGet, "/cmdb/items?"+query, nil), http.StatusOK).Data(t, &listed)

		for i := 1; i < len(listed.Items); i++ {
			if listed.Items[i-1].ChangedAt.Compare(listed.Items[i].ChangedAt) == before {
				t.Errorf("%s lists what was changed at %v before what was changed at %v", query,
					listed.Items[i-1].ChangedAt, listed.Items[i].ChangedAt)
			}
		}
	}

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{
		"name": "Computer Reader", "permissions": []string{"assets:read"},
		"classes": []map[string]any{{"classId": laptop.ClassID, "level": "read"}},
	}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Cora", "email": "cora@example.com", "roles": []string{"Computer Reader"}, "password": "another-password-1",
	}), http.StatusCreated, http.StatusOK)

	reader := a.newClient()
	reader.signIn("cora@example.com", "another-password-1")

	expect(reader, "", 2, "laptop", "Server")
	expect(reader, path("class=", printer.ClassID), 0)
	expect(reader, path("id=", server.ID, ",", depot.ID), 1, "Server")

	if got := counted(reader, ""); len(got) != 2 || got[0].ClassID != laptop.ClassID || got[1].ClassID != laptop.ClassID {
		t.Errorf("whoever reads the computers has the assets counted as %+v", got)
	}

	for asked, name := range map[string]string{
		"sort=colour": "sort", "order=up": "order", "critical=yes": "critical", "inUse=false": "inUse",
		"class=computer": "class", "deploymentState=x": "deploymentState", "incidentState=-1": "incidentState",
		"q=" + strings.Repeat("word+", 11): "q", "id=laptop": "id",
	} {
		refused := admin.api(http.MethodGet, "/cmdb/items?"+asked, nil)
		if refused.Status != http.StatusBadRequest || !slices.Equal(refusalOf(t, refused).Param, []string{name}) {
			t.Errorf("%s was answered %d: %s", asked, refused.Status, refused.Body)
		}
	}
}
