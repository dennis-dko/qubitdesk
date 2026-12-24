//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// A number no database holds is refused by what it was sent as, wherever a
// request counts or names a record: a page so far on that what comes before it
// cannot be counted, an offset past the largest a statement takes, and an id past
// the largest a row can have. None of them is the server's failure, and none is
// answered as though something else had been asked for.
func TestANumberNoDatabaseHoldsIsRefused(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)

	var contact struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Lea Hoffmann", "email": "lea@harbourline.example",
	}), http.StatusCreated).Data(t, &contact)

	customer := portalCustomer(t, a, admin, contact.ID, "lea@harbourline.example")
	openTicket(t, admin, theDesk(t, admin), "The only ticket", map[string]any{"contactId": contact.ID})

	refuses := func(asker *client, address, field string) {
		t.Helper()

		answer := asker.api(http.MethodGet, address, nil)
		if answer.Status != http.StatusBadRequest {
			t.Errorf("%s was answered with %d, want 400: %.200s", address, answer.Status, answer.Body)

			return
		}

		if named := refusalOf(t, answer).Param; !slices.Equal(named, []string{field}) {
			t.Errorf("%s was refused for %q, want %q", address, named, field)
		}
	}

	const (
		page = "9223372036854775807"
		past = "9223372036854775808"
	)

	for _, listing := range []string{
		"/tickets?", "/changes?", "/contacts?", "/organisations?", "/cmdb/items?",
		path("/cmdb/items?contact=", contact.ID, "&"),
	} {
		refuses(admin, listing+"limit=200&page="+page, "page")
	}

	refuses(customer, "/portal/tickets?limit=200&page="+page, "page")

	// The accounts are read whole and cut here, and a page past the last of them
	// is an empty one.
	var accounts listOf[struct{}]

	admin.must(admin.api(http.MethodGet, "/users?limit=200&page="+page, nil), http.StatusOK).Data(t, &accounts)

	if len(accounts.Items) != 0 {
		t.Errorf("a page past the last holds %d accounts, want none", len(accounts.Items))
	}

	refuses(admin, "/admin/changes?offset="+past, "offset")
	refuses(admin, "/tickets/"+past, "id")
	refuses(admin, "/tickets?contact="+past, "contact")
}
