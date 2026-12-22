//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// Every account hangs on a contact over HTTP: an agent made by the
// administrator is found among the contacts under their name and address, as
// an account of the staff's and not as one signing in to the portal. Whoever
// keeps the contacts gives that contact a telephone, but renames it not and
// deletes it not, and gives it no portal: the account is administered where
// accounts are.
func TestEveryAccountHangsOnAContactOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)

	var found struct {
		Items []struct {
			ID               uint   `json:"id"`
			Name             string `json:"name"`
			Email            string `json:"email"`
			HasAccount       bool   `json:"hasAccount"`
			HasPortalAccount bool   `json:"hasPortalAccount"`
		} `json:"items"`
	}

	agent.must(agent.api(http.MethodGet, "/contacts?q=wera", nil), http.StatusOK).Data(t, &found)

	if len(found.Items) != 1 || found.Items[0].Name != "Wera" || found.Items[0].Email != "wera@example.com" ||
		!found.Items[0].HasAccount || found.Items[0].HasPortalAccount {
		t.Fatalf("Wera's contact reads %+v; want her name and address, an account of the staff's", found.Items)
	}

	wera := found.Items[0].ID

	agent.must(agent.api(http.MethodPut, path("/contacts/", wera), map[string]any{"phone": "+49 30 1"}), http.StatusOK)

	renamed := agent.api(http.MethodPut, path("/contacts/", wera), map[string]any{"lastName": "Somebody"})
	if renamed.Status != http.StatusConflict || errorCode(t, renamed) != "contactFollowsItsAccount" {
		t.Errorf("renaming Wera's contact was answered %d %s, want 409 contactFollowsItsAccount", renamed.Status, renamed.Body)
	}

	deleted := agent.api(http.MethodDelete, path("/contacts/", wera), nil)
	if deleted.Status != http.StatusConflict || errorCode(t, deleted) != "contactHangsOnAnAccount" {
		t.Errorf("deleting Wera's contact was answered %d %s, want 409 contactHangsOnAnAccount", deleted.Status, deleted.Body)
	}

	portal := agent.api(http.MethodPut, path("/contacts/", wera, "/portal-access"), map[string]any{"password": "initial-password-1"})
	if portal.Status != http.StatusConflict {
		t.Errorf("giving Wera's contact the portal was answered %d %s, want 409", portal.Status, portal.Body)
	}

	var users struct {
		Items []struct {
			ID    uint   `json:"id"`
			Email string `json:"email"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &users)

	for _, user := range users.Items {
		if user.Email != "wera@example.com" {
			continue
		}

		admin.must(admin.api(http.MethodPut, path("/users/", user.ID), map[string]any{"name": "Wera Wolf"}), http.StatusOK)
	}

	agent.must(agent.api(http.MethodGet, "/contacts?q=wera", nil), http.StatusOK).Data(t, &found)

	if len(found.Items) != 1 || found.Items[0].Name != "Wera Wolf" {
		t.Errorf("renaming Wera's account left her contact as %+v; want it following the account", found.Items)
	}
}
