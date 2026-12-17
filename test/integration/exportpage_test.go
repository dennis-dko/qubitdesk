//go:build integration

package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// An export of the page on screen.
//
// Asked for by the maintainer on 2026-11-30: every export of a card that also
// imports asks whether to take everything or the page somebody has on screen.
// The tables of accounts and roles page in the browser, so their exports take
// the ids of the records on the page, and an export without them holds what it
// always held.
func TestATablesExportCanHoldTheRecordsOnThePage(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	a.signInAsAgent(admin, "Olaf", "olaf@example.com")
	a.signInAsAgent(admin, "Wera", "wera@example.com")

	var people listOf[struct {
		ID    float64 `json:"id"`
		Email string  `json:"email"`
	}]

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &people)

	var olaf float64

	for _, person := range people.Items {
		if person.Email == "olaf@example.com" {
			olaf = person.ID
		}
	}

	accounts := admin.must(admin.api(http.MethodGet, fmt.Sprintf("/users/export?ids=%.0f", olaf), nil), http.StatusOK)

	users, _, err := spreadsheet.ReadUsers(bytes.NewReader(accounts.Body))
	if err != nil {
		t.Fatalf("reading the accounts' export: %v", err)
	}

	if len(users) != 1 || users[0].Email != "olaf@example.com" {
		t.Errorf("the export of one account's id holds %+v, want Olaf alone", users)
	}

	everybody := admin.must(admin.api(http.MethodGet, "/users/export", nil), http.StatusOK)

	all, _, err := spreadsheet.ReadUsers(bytes.NewReader(everybody.Body))
	if err != nil {
		t.Fatalf("reading the accounts' whole export: %v", err)
	}

	if len(all) != len(people.Items) {
		t.Errorf("the accounts' export without ids holds %d accounts, want all %d", len(all), len(people.Items))
	}

	var roles listOf[struct {
		ID   float64 `json:"id"`
		Name string  `json:"name"`
	}]

	admin.must(admin.api(http.MethodGet, "/roles", nil), http.StatusOK).Data(t, &roles)

	first := roles.Items[0]
	exported := admin.must(admin.api(http.MethodGet, fmt.Sprintf("/roles/export?ids=%.0f", first.ID), nil), http.StatusOK)

	grid, _, err := spreadsheet.ReadRoles(bytes.NewReader(exported.Body), model.AllPermissions())
	if err != nil {
		t.Fatalf("reading the roles' export: %v", err)
	}

	if len(grid) != 1 || grid[0].Name != first.Name {
		t.Errorf("the export of one role's id holds %d roles, want %q alone", len(grid), first.Name)
	}

	if r := admin.api(http.MethodGet, "/users/export?ids=one", nil); r.Status != http.StatusBadRequest {
		t.Errorf("ids that are not ids answered %d, want %d", r.Status, http.StatusBadRequest)
	}
}
