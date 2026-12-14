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
// The time entries' page is a window of the listing in the listing's order, so
// their export takes the listing's limit, offset, sort and order; the tables of
// projects, accounts and roles page in the browser, so their exports take the
// ids of the records on the page. Neither changes what an export without them
// holds.

func TestAnEntriesExportCanHoldThePageOnScreen(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	for day := 1; day <= 5; day++ {
		worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
			"date": fmt.Sprintf("2026-08-%02d", day), "durationHours": day, "description": fmt.Sprintf("Day %d", day),
		}), http.StatusCreated, http.StatusOK)
	}

	read := func(path string) []spreadsheet.Row {
		t.Helper()

		exported := worker.must(worker.api(http.MethodGet, path, nil), http.StatusOK)

		rows, problems, err := spreadsheet.Read(bytes.NewReader(exported.Body))
		if err != nil || len(problems) > 0 {
			t.Fatalf("reading the export of %s: %v %v", path, err, problems)
		}

		return rows
	}

	if all := read("/timesheets/export"); len(all) != 5 {
		t.Errorf("the export without a page holds %d entries, want all 5", len(all))
	}

	// The second page of two, oldest first: the third and fourth day.
	page := read("/timesheets/export?sort=date&order=asc&limit=2&offset=2")

	if len(page) != 2 || page[0].Description != "Day 3" || page[1].Description != "Day 4" {
		var said []string
		for _, row := range page {
			said = append(said, row.Description)
		}

		t.Errorf("the export of the second page holds %v, want Day 3 and Day 4", said)
	}

	if r := worker.api(http.MethodGet, "/timesheets/export?limit=-1", nil); r.Status != http.StatusBadRequest {
		t.Errorf("a limit that is not one answered %d, want %d", r.Status, http.StatusBadRequest)
	}
}

func TestATablesExportCanHoldTheRecordsOnThePage(t *testing.T) {
	t.Parallel()

	a, admin, worker := startWithWorker(t)
	a.signInAsUser(admin, "Olaf", "olaf@example.com")

	var ids []float64

	for _, name := range []string{"Attic", "Cellar", "Roof"} {
		var created struct {
			ID float64 `json:"id"`
		}

		worker.must(worker.api(http.MethodPost, "/projects", map[string]any{
			"name": name, "startDate": "2026-09-01",
		}), http.StatusCreated, http.StatusOK).Data(t, &created)

		ids = append(ids, created.ID)
	}

	projects := worker.must(worker.api(http.MethodGet,
		fmt.Sprintf("/projects/export?ids=%.0f,%.0f", ids[0], ids[2]), nil), http.StatusOK)

	rows, _, err := spreadsheet.ReadProjects(bytes.NewReader(projects.Body))
	if err != nil {
		t.Fatalf("reading the projects' export: %v", err)
	}

	if len(rows) != 2 || rows[0].Name != "Attic" || rows[1].Name != "Roof" {
		t.Errorf("the export of two projects' ids holds %+v, want Attic and Roof", rows)
	}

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

	if all := worker.must(worker.api(http.MethodGet, "/projects/export", nil), http.StatusOK); len(all.Body) == 0 {
		t.Error("the projects' export without ids is empty")
	}

	if r := worker.api(http.MethodGet, "/projects/export?ids=one", nil); r.Status != http.StatusBadRequest {
		t.Errorf("ids that are not ids answered %d, want %d", r.Status, http.StatusBadRequest)
	}
}
