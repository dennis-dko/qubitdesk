//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
)

// The items of a contact and of an organisation are those whose newest version
// names them, under the definitions that ship and on every database: whoever owns
// a computer, and whoever a place is asked after at. Asked for together, an item
// naming either is listed once, a page at a time; one handed on to somebody else
// is no longer the first one's.
func TestItemsAreListedByContactAndOrganisationOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)

	made := func(route, name string) uint {
		var record struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, route, map[string]any{"name": name}), http.StatusCreated).Data(t, &record)

		return record.ID
	}

	harbourline, lea, tom := made("/organisations", "Harbourline"), made("/contacts", "Lea Hoffmann"), made("/contacts", "Tom Fischer")

	names := func(id uint) []attributeValue {
		return []attributeValue{{Value: strconv.FormatUint(uint64(id), 10)}}
	}

	ownedBy := func(key string, id uint) func(data map[string][]attributeValue) {
		return func(data map[string][]attributeValue) { data["SectionOwner"][0].Sub[key] = names(id) }
	}

	laptop := itemOf(t, admin, "computer", "Laptop", ownedBy("OwnerContact", lea))
	itemOf(t, admin, "computer", "Loading bay screen", ownedBy("OwnerOrganisation", harbourline))
	itemOf(t, admin, "computer", "Tom's laptop", ownedBy("OwnerContact", tom))
	itemOf(t, admin, "location", "Depot", func(data map[string][]attributeValue) {
		data["SectionContacts"][0].Sub["ContactRole"] = []attributeValue{
			{Value: "Keys", Sub: map[string][]attributeValue{"Contact": names(lea)}},
		}
	})

	of := path("contact=", lea, "&organisation=", harbourline)

	expect := func(query string, total uint, want ...string) {
		t.Helper()

		var listed listOf[configItem]

		agent.must(agent.api(http.MethodGet, "/cmdb/items?"+query, nil), http.StatusOK).Data(t, &listed)

		var found []string
		for _, item := range listed.Items {
			found = append(found, item.Name)
		}

		if !slices.Equal(found, want) || listed.TotalCount != total {
			t.Errorf("%s lists %q of %d, want %q of %d", query, found, listed.TotalCount, want, total)
		}
	}

	expect(path("contact=", lea), 2, "Depot", "Laptop")
	expect(path("organisation=", harbourline), 1, "Loading bay screen")
	expect(of, 3, "Depot", "Laptop", "Loading bay screen")
	expect(of+"&limit=2&page=2", 3, "Loading bay screen")
	expect(path(of, "&class=", laptop.ClassID), 2, "Laptop", "Loading bay screen")

	handed := laptop.Version.Data
	handed["SectionOwner"][0].Sub["OwnerContact"] = names(tom)

	admin.must(admin.api(http.MethodPost, path("/cmdb/items/", laptop.ID, "/versions"), map[string]any{
		"name": laptop.Name, "deploymentStateId": laptop.DeploymentStateID, "incidentStateId": laptop.IncidentStateID,
		"data": handed,
	}), http.StatusCreated, http.StatusOK)

	expect(path("contact=", lea), 1, "Depot")
	expect(path("contact=", tom), 2, "Laptop", "Tom's laptop")

	if refused := agent.api(http.MethodGet, "/cmdb/items?contact=lea", nil); refused.Status != http.StatusBadRequest ||
		!slices.Equal(refusalOf(t, refused).Param, []string{"contact"}) {
		t.Errorf("a contact asked for by name was answered %d: %s", refused.Status, refused.Body)
	}
}
