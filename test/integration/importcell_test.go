//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// An empty cell in the projects sheet leaves the start date alone.
//
// The card the import sits on promises that an empty cell leaves its value
// alone, so that nothing is lost by a column somebody deleted. The description
// and the end date kept the promise; the start did not, because the write handed
// an existing project the empty cell as a start date of nothing.
func TestAnEmptyStartCellLeavesAProjectsStartAlone(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	var project projectResponse
	worker.must(worker.api(http.MethodPost, "/projects", map[string]any{
		"name": "Roof", "startDate": "2026-08-01",
	}), http.StatusCreated, http.StatusOK).Data(t, &project)

	book, err := spreadsheet.WriteProjects("", []spreadsheet.ProjectRow{
		{Name: "Roof", Description: "tiles", Status: "active"},
	})
	if err != nil {
		t.Fatalf("building the workbook: %v", err)
	}

	if _, r := importSheet(t, worker, "/projects/import", book, "false"); !accepted(r.Status) {
		t.Fatalf("importing a row with an empty start: status %d, body %.300q", r.Status, r.Body)
	}

	var read struct {
		Description string `json:"description"`
		StartDate   string `json:"startDate"`
	}

	worker.must(worker.api(http.MethodGet, fmt.Sprintf("/projects/%d", project.ID), nil),
		http.StatusOK).Data(t, &read)

	if read.Description != "tiles" {
		t.Errorf("the description is %q after the import, want the row's %q", read.Description, "tiles")
	}

	if !strings.HasPrefix(read.StartDate, "2026-08-01") {
		t.Errorf("the start is %q after importing a row that left it empty, want 2026-08-01", read.StartDate)
	}
}
