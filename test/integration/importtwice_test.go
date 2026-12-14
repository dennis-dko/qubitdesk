//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// A file that says the same thing twice.
//
// Asked about by the maintainer on 2026-11-30: whether a row repeated in the
// file is shown, as one recorded already is. It was not. A project, a role or
// an account is matched by its name or its address, so two rows naming the same
// one cannot both be written: two rows for a new project were previewed as two
// new projects and written as two of the same name, the second hidden behind
// the first from every later import; two for a new role were previewed as fine
// and stopped the import half-way, at the second, on the name being taken. The
// later row is refused now and says which row named it first. A time entry has
// no name, and two identical ones can be two meetings, so a repeated entry is
// written as before and says which row it repeats.

// sameAsRow is a preview's row with the row it repeats.
type sameAsRow struct {
	Row         int    `json:"row"`
	Problem     string `json:"problem"`
	ProblemCode string `json:"problemCode"`
	State       string `json:"state"`
	SameAs      int    `json:"sameAs"`
}

func TestARowNamingWhatAnEarlierRowNamesIsRefused(t *testing.T) {
	t.Parallel()

	a, admin, worker := startWithWorker(t)
	a.signInAsUser(admin, "Olaf", "olaf@example.com")

	projects, err := spreadsheet.WriteProjects("", []spreadsheet.ProjectRow{
		{Name: "Attic", StartDate: mustDay(t, "2026-09-01"), Status: "active"},
		{Name: "Cellar", StartDate: mustDay(t, "2026-09-01"), Status: "active"},
		{Name: "attic", Description: "the second word on it", StartDate: mustDay(t, "2026-09-02"), Status: "active"},
	})
	if err != nil {
		t.Fatalf("building the projects workbook: %v", err)
	}

	roles, err := spreadsheet.WriteRoles("", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Auditor", Description: "reads projects", Granted: []string{model.PermProjectRead}},
		{Name: "Auditor", Description: "reads reports", Granted: []string{model.PermReportReadOwn}},
	})
	if err != nil {
		t.Fatalf("building the roles workbook: %v", err)
	}

	people, err := spreadsheet.WriteUsers("", []spreadsheet.UserRow{
		{Name: "Olaf Larsen", Email: "olaf@example.com", Role: "user"},
		{Name: "Olaf L.", Email: "Olaf@Example.com", Role: "user"},
	})
	if err != nil {
		t.Fatalf("building the accounts workbook: %v", err)
	}

	for _, file := range []struct {
		what     string
		who      *client
		path     string
		book     []byte
		repeated int
		states   map[int]string
	}{
		{"the projects", worker, "/projects/import", projects, 4,
			map[int]string{2: "new", 3: "new", 4: "refused: duplicateInFile"}},
		{"the roles", admin, "/roles/import", roles, 3,
			map[int]string{2: "new", 3: "refused: duplicateInFile"}},
		{"the accounts", admin, "/users/import", people, 3,
			map[int]string{2: "changes", 3: "refused: duplicateInFile"}},
	} {
		preview, r := importChoosing(t, file.who, file.path, file.book, "true", "")
		if !accepted(r.Status) {
			t.Fatalf("previewing %s: status %d, body %.300q", file.what, r.Status, r.Body)
		}

		expectStates(t, file.what, statesOf(preview), file.states)

		// Without a choice the file is refused whole, as any file with a refused
		// row is, rather than written twice over.
		if _, r := importChoosing(t, file.who, file.path, file.book, "false", ""); r.Status != http.StatusConflict {
			t.Errorf("%s: importing the file with its repeated row answered %d, want %d",
				file.what, r.Status, http.StatusConflict)
		}
	}

	written, r := importChoosing(t, worker, "/projects/import", projects, "false", "4")
	if !accepted(r.Status) {
		t.Fatalf("importing the projects with the repeated row left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 2 {
		t.Errorf("wrote %d projects, want the two the file names", written.Imported)
	}

	var listed listOf[projectResponse]

	worker.must(worker.api(http.MethodGet, "/projects", nil), http.StatusOK).Data(t, &listed)

	attics := 0

	for _, project := range listed.Items {
		if project.Name == "Attic" || project.Name == "attic" {
			attics++
		}
	}

	if attics != 1 {
		t.Errorf("the worker has %d projects called Attic, want one", attics)
	}
}

func TestAnEntryTheFileHasTwiceSaysWhichRowItRepeats(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	worker.must(worker.api(http.MethodPost, "/timesheets", map[string]any{
		"date": "2026-08-03", "durationHours": 2, "description": "Planning",
	}), http.StatusCreated, http.StatusOK)

	book := workbookOf(t,
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-04"), Hours: 1.5, Description: "Review"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-03"), Hours: 2, Description: "Planning"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-04"), Hours: 1.5, Description: "Review"},
		spreadsheet.Row{Date: mustDay(t, "2026-08-04"), Hours: 1, Description: "Review"},
	)

	r := worker.upload("/timesheets/import", "file", "import.xlsx", book, map[string]string{"dryRun": "true"})
	if !accepted(r.Status) {
		t.Fatalf("previewing: status %d, body %.300q", r.Status, r.Body)
	}

	var preview struct {
		Rows []sameAsRow `json:"rows"`
	}

	r.Data(t, &preview)

	// One Planning is recorded, so the first row is it and the second is a
	// second entry; the second Review repeats the first one in the file, and the
	// hour of Review on the same day is a different entry.
	want := map[int]struct {
		state  string
		sameAs int
	}{
		2: {"exists", 0},
		3: {"new", 0},
		4: {"new", 2},
		5: {"new", 3},
		6: {"new", 0},
	}

	for _, row := range preview.Rows {
		expected := want[row.Row]

		if row.Problem != "" || row.State != expected.state || row.SameAs != expected.sameAs {
			t.Errorf("row %d is %q repeating row %d (problem %q), want %q repeating row %d",
				row.Row, row.State, row.SameAs, row.Problem, expected.state, expected.sameAs)
		}
	}
}
