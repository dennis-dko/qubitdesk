//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// Saving an entry without having changed anything keeps it, on every database.
// MySQL counts the rows a statement changed rather than the ones it found, so
// an entry saved as it stood was answered as one that is not there.
//
// Saved three times, because a change and a work order keep when they were last
// written, in whole seconds on MySQL: of three saves in a row two fall within
// one second, and the second of those changes nothing at all.
func TestSavingAnEntryAsItStandsKeepsIt(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)

	made := func(list string, body map[string]any) uint {
		t.Helper()

		var entry struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, list, body), http.StatusCreated, http.StatusOK).Data(t, &entry)

		return entry.ID
	}

	search := map[string]any{"name": "Overdue", "query": "overdue=true", "shared": true}
	searchID := made("/me/ticket-searches", search)
	widget := map[string]any{"searchId": searchID, "kind": "count", "title": "Too late"}
	mailbox := map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": 1143, "username": "support", "password": "a-password",
		"security": "none", "folder": "INBOX", "queueId": theDesk(t, admin), "active": false,
	}
	change := map[string]any{"title": "Replace the core switch"}
	changeID := made("/changes", change)
	order := map[string]any{"title": "Mount it"}

	for _, entry := range []struct {
		what, path string
		body       map[string]any
	}{
		{"a saved search", path("/me/ticket-searches/", searchID), search},
		{"a widget", path("/me/dashboard-widgets/", made("/me/dashboard-widgets", widget)), widget},
		{"a mailbox", path("/mail-accounts/", made("/mail-accounts", mailbox)), mailbox},
		{"a change", path("/changes/", changeID), change},
		{"a work order", path("/work-orders/", made(path("/changes/", changeID, "/work-orders"), order)), order},
	} {
		for range 3 {
			if saved := admin.api(http.MethodPut, entry.path, entry.body); saved.Status != http.StatusOK {
				t.Errorf("%s saved as it stands was answered %d %s", entry.what, saved.Status, saved.Body)

				break
			}
		}
	}
}
