//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// signInHolding makes a role holding these rights alone, an account holding the
// role, and a client signed in as it.
func signInHolding(t *testing.T, a *app, admin *client, role string, permissions ...string) *client {
	t.Helper()

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{"name": role,
		"permissions": permissions}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{"name": role, "email": role + "@example.com",
		"role": role, "password": role + "-password-1"}), http.StatusCreated, http.StatusOK)

	signedIn := a.newClient()
	signedIn.signIn(role+"@example.com", role+"-password-1")

	return signedIn
}

// Communication is set up with a right of its own, and the text modules with
// another: an account holding communication:write alone makes notifications,
// one holding textmodules:write alone makes text modules, each reads what its
// criteria and queues can name, and neither right - nor the right to set the
// queues up - writes what the other one does.
func TestCommunicationIsSetUpWithARightOfItsOwn(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	communicator := signInHolding(t, a, admin, "communicator", "communication:write")
	texter := signInHolding(t, a, admin, "texter", "textmodules:write")
	keeper := signInHolding(t, a, admin, "queuekeeper", "queues:write")

	for _, tc := range []struct {
		path    string
		body    map[string]any
		writer  *client
		refused []*client
	}{
		{"/notification-definitions", map[string]any{"name": "Opened", "events": []string{"TicketCreate"},
			"recipients": []string{"AgentOwner"},
			"messages":   []map[string]any{{"language": "en", "subject": "New", "body": "Opened."}}},
			communicator, []*client{texter, keeper}},
		{"/response-templates", map[string]any{"name": "Thanks", "body": "Thank you."},
			texter, []*client{communicator, keeper}},
	} {
		tc.writer.must(tc.writer.api(http.MethodPost, tc.path, tc.body), http.StatusCreated, http.StatusOK)

		for _, other := range tc.refused {
			if refused := other.api(http.MethodPost, tc.path, tc.body); refused.Status != http.StatusForbidden {
				t.Errorf("another right wrote %s with %d, want 403", tc.path, refused.Status)
			}
		}
	}

	communicator.must(communicator.api(http.MethodGet, "/automation/choices", nil), http.StatusOK)
	texter.must(texter.api(http.MethodGet, "/automation/choices", nil), http.StatusOK)
}

// The knowledge base's categories are kept with a right of their own: whoever
// holds faqcategories:write files a heading, and whoever writes the articles
// with faq:write does not.
func TestTheKnowledgeBasesCategoriesAreKeptWithARightOfTheirOwn(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	librarian := signInHolding(t, a, admin, "librarian", "faqcategories:write", "faq:read")
	writer := signInHolding(t, a, admin, "writer", "faq:write", "faq:read")

	librarian.must(librarian.api(http.MethodPost, "/faq/categories", map[string]any{"name": "Printing"}),
		http.StatusCreated, http.StatusOK)

	if refused := writer.api(http.MethodPost, "/faq/categories", map[string]any{"name": "Scanning"}); refused.Status != http.StatusForbidden {
		t.Errorf("the right to write the articles filed a category with %d, want 403", refused.Status)
	}
}
