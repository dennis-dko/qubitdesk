//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// What every row of an import would do, and which of them to write.
//
// Asked for by the maintainer on 2026-11-27, after asking what happens when the
// same file is imported a second time: projects, roles and accounts were
// overwritten by name without a word, and time entries were recorded again, every
// time. A preview now says of every row whether it would create something,
// change something or change nothing, and of a time entry whether it is recorded
// already; and an import can be told which rows to leave out.

type chosenRow struct {
	Row         int    `json:"row"`
	Problem     string `json:"problem"`
	ProblemCode string `json:"problemCode"`
	State       string `json:"state"`
}

type chosenResult struct {
	Rows     []chosenRow `json:"rows"`
	Imported int         `json:"imported"`
}

// importChoosing sends a file to an import with the rows to leave out. An empty
// skip is not sent at all, which is what every client did before there was a
// choice to make.
func importChoosing(t *testing.T, c *client, path string, book []byte, dryRun, skip string) (chosenResult, response) {
	t.Helper()

	fields := map[string]string{"dryRun": dryRun}
	if skip != "" {
		fields["skip"] = skip
	}

	r := c.upload(path, "file", "import.xlsx", book, fields)

	var out chosenResult
	if accepted(r.Status) {
		r.Data(t, &out)
	}

	return out, r
}

// statesOf reads every row's state by its line in the file, a refused row's as
// the code it was refused with.
func statesOf(result chosenResult) map[int]string {
	states := map[int]string{}

	for _, row := range result.Rows {
		if row.Problem != "" {
			states[row.Row] = "refused: " + row.ProblemCode

			continue
		}

		states[row.Row] = row.State
	}

	return states
}

func expectStates(t *testing.T, what string, got map[int]string, want map[int]string) {
	t.Helper()

	for row, state := range want {
		if got[row] != state {
			t.Errorf("%s: row %d is %q, want %q (all rows: %v)", what, row, got[row], state, got)
		}
	}
}

func TestAProjectsPreviewSaysWhatEachRowWouldDo(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPost, "/projects", map[string]any{
		"name": "Roof", "startDate": "2026-08-01", "description": "tiles",
	}), http.StatusCreated, http.StatusOK)
	worker.must(worker.api(http.MethodPost, "/projects", map[string]any{
		"name": "Cellar", "startDate": "2026-08-02",
	}), http.StatusCreated, http.StatusOK)

	book, err := spreadsheet.WriteProjects("", []spreadsheet.ProjectRow{
		{Name: "Roof", Description: "tiles", StartDate: mustDay(t, "2026-08-01"), Status: "active"},
		{Name: "Cellar", Description: "dry", StartDate: mustDay(t, "2026-08-02"), Status: "active"},
		{Name: "Attic", StartDate: mustDay(t, "2026-09-01"), Status: "active"},
	})
	if err != nil {
		t.Fatalf("building the workbook: %v", err)
	}

	preview, r := importChoosing(t, worker, "/projects/import", book, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing: status %d, body %.300q", r.Status, r.Body)
	}

	expectStates(t, "the projects preview", statesOf(preview),
		map[int]string{2: "unchanged", 3: "changes", 4: "new"})
}

func TestARolesAndAnAccountsPreviewSayWhatEachRowWouldDo(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	a.signInAsUser(admin, "Olaf", "olaf@example.com")

	// Every role exported and read back describes every role as it is.
	exported := admin.must(admin.api(http.MethodGet, "/roles/export", nil), http.StatusOK)

	back, r := importChoosing(t, admin, "/roles/import", exported.Body, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing the roles' own export: status %d, body %.300q", r.Status, r.Body)
	}

	for row, state := range statesOf(back) {
		if state != "unchanged" {
			t.Errorf("row %d of the roles' own export is %q, want unchanged", row, state)
		}
	}

	roles, err := spreadsheet.WriteRoles("", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Auditor", Description: "reads projects", Granted: []string{model.PermProjectRead}},
	})
	if err != nil {
		t.Fatalf("building the roles workbook: %v", err)
	}

	added, r := importChoosing(t, admin, "/roles/import", roles, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing a new role: status %d, body %.300q", r.Status, r.Body)
	}

	expectStates(t, "a new role", statesOf(added), map[int]string{2: "new"})

	people, err := spreadsheet.WriteUsers("", []spreadsheet.UserRow{
		{Name: "Wera", Email: "wera@example.com", Role: "user"},
		{Name: "Olaf Larsen", Email: "olaf@example.com", Role: "user"},
	})
	if err != nil {
		t.Fatalf("building the accounts workbook: %v", err)
	}

	accounts, r := importChoosing(t, admin, "/users/import", people, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing accounts: status %d, body %.300q", r.Status, r.Body)
	}

	expectStates(t, "the accounts preview", statesOf(accounts),
		map[int]string{2: "unchanged", 3: "changes"})
}

func TestAnEntryRecordedAlreadyIsSaidToBe(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
		"date": "2026-08-03", "durationHours": 2, "description": "Planning",
	}), http.StatusCreated, http.StatusOK)

	book := workbookOf(t,
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 1.5, Description: "Review"},
	)

	preview, r := importChoosing(t, worker, "/timesheets/import", book, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing: status %d, body %.300q", r.Status, r.Body)
	}

	// One entry recorded, so one row is it; the second identical row is a second
	// entry, as two identical meetings in a day are.
	expectStates(t, "the entries preview", statesOf(preview),
		map[int]string{2: "exists", 3: "new", 4: "new"})
}

func TestAnImportThatChoosesNothingWritesEveryRowAsBefore(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
		"date": "2026-08-03", "durationHours": 2, "description": "Planning",
	}), http.StatusCreated, http.StatusOK)

	book := workbookOf(t,
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 1.5, Description: "Review"},
	)

	written, r := importChoosing(t, worker, "/timesheets/import", book, "false", "")
	if !accepted(r.Status) {
		t.Fatalf("importing: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 2 {
		t.Errorf("an import that chose nothing wrote %d rows, want both", written.Imported)
	}

	if got := entriesOn(t, worker, "2026-08-03"); got != 3 {
		t.Errorf("the day holds %d entries, want 3", got)
	}
}

func TestALeftOutRowIsNotWritten(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
		"date": "2026-08-03", "durationHours": 2, "description": "Planning",
	}), http.StatusCreated, http.StatusOK)

	book := workbookOf(t,
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 1.5, Description: "Review"},
	)

	written, r := importChoosing(t, worker, "/timesheets/import", book, "false", "2")
	if !accepted(r.Status) {
		t.Fatalf("importing with row 2 left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("leaving out one row of two wrote %d, want 1", written.Imported)
	}

	if got := entriesOn(t, worker, "2026-08-03"); got != 2 {
		t.Errorf("the day holds %d entries, want the one recorded and the one imported", got)
	}
}

func TestALeftOutEntryTakesNoRoomInTheDay(t *testing.T) {
	t.Parallel()

	_, admin, worker := startWithWorker(t)

	admin.must(admin.api(http.MethodPut, "/settings/operational",
		map[string]any{"maxDailyHours": 8}), http.StatusOK)

	worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
		"date": "2026-08-03", "durationHours": 4, "description": "Build",
	}), http.StatusCreated, http.StatusOK)

	// The four hours again, which fit the day on their own, and three new ones,
	// which fit only if those four are not recorded a second time.
	book := workbookOf(t,
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 4, Description: "Build"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 3, Description: "Review"},
	)

	all, r := importChoosing(t, worker, "/timesheets/import", book, "true", "")
	if !accepted(r.Status) {
		t.Fatalf("previewing: status %d, body %.300q", r.Status, r.Body)
	}

	expectStates(t, "with nothing left out", statesOf(all),
		map[int]string{2: "exists", 3: "refused: overDailyLimit"})

	chosen, r := importChoosing(t, worker, "/timesheets/import", book, "true", "2")
	if !accepted(r.Status) {
		t.Fatalf("previewing with row 2 left out: status %d, body %.300q", r.Status, r.Body)
	}

	expectStates(t, "with the recorded row left out", statesOf(chosen),
		map[int]string{2: "exists", 3: "new"})

	written, r := importChoosing(t, worker, "/timesheets/import", book, "false", "2")
	if !accepted(r.Status) {
		t.Fatalf("importing with row 2 left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("wrote %d rows, want the one that was chosen", written.Imported)
	}
}

func TestARefusedRowLeftOutNoLongerRefusesTheFile(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	book, err := spreadsheet.WriteProjects("", []spreadsheet.ProjectRow{
		{Name: "Attic", StartDate: mustDay(t, "2026-09-01"), Status: "active"},
		{Name: "Shed", StartDate: mustDay(t, "2026-09-01"), Status: "half-done"},
	})
	if err != nil {
		t.Fatalf("building the workbook: %v", err)
	}

	if _, r := importChoosing(t, worker, "/projects/import", book, "false", ""); r.Status != http.StatusConflict {
		t.Fatalf("a file with a refused row and no choice answered %d, want %d", r.Status, http.StatusConflict)
	}

	written, r := importChoosing(t, worker, "/projects/import", book, "false", "3")
	if !accepted(r.Status) {
		t.Fatalf("importing with the refused row left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("wrote %d rows, want the one that was chosen", written.Imported)
	}

	var listed listOf[projectResponse]

	worker.must(worker.api(http.MethodGet, "/projects", nil), http.StatusOK).Data(t, &listed)

	for _, project := range listed.Items {
		if project.Name == "Shed" {
			t.Error("the refused row that was left out was written")
		}
	}
}

func TestAChoiceThatIsNotOneOrThatLeavesNothingIsRefused(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	book, err := spreadsheet.WriteProjects("", []spreadsheet.ProjectRow{
		{Name: "Attic", StartDate: mustDay(t, "2026-09-01"), Status: "active"},
	})
	if err != nil {
		t.Fatalf("building the workbook: %v", err)
	}

	if _, r := importChoosing(t, worker, "/projects/import", book, "false", "two"); r.Status != http.StatusBadRequest {
		t.Errorf("a skip that names no row answered %d, want %d", r.Status, http.StatusBadRequest)
	}

	_, r := importChoosing(t, worker, "/projects/import", book, "false", "2")
	if r.Status != http.StatusBadRequest || refusalOf(t, r).Code != "importNothingChosen" {
		t.Errorf("leaving out every row answered %d, body %.200q; want %d with importNothingChosen",
			r.Status, r.Body, http.StatusBadRequest)
	}
}

// entriesOn counts the entries a worker has on a day.
func entriesOn(t *testing.T, c *client, day string) int {
	t.Helper()

	var listed listOf[timesheetResponse]

	c.must(c.api(http.MethodGet, "/timesheets?from="+day+"&to="+day, nil), http.StatusOK).Data(t, &listed)

	return len(listed.Items)
}
