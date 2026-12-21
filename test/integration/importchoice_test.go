//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// What every row of an import would do, and which of them to write.
//
// Asked for by the maintainer on 2026-11-27, after asking what happens when the
// same file is imported a second time: roles and accounts were overwritten by
// name without a word. A preview now says of every row whether it would create
// something, change something or change nothing, and an import can be told which
// rows to leave out.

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

func TestARolesAndAnAccountsPreviewSayWhatEachRowWouldDo(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	a.signInAsAgent(admin, "Olaf", "olaf@example.com")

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
		{Name: "Auditor", Description: "reads tickets", Granted: []string{model.PermTicketRead}},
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
		{Name: "Wera", Email: "wera@example.com", Roles: strings.Join(agentRoles, ", ")},
		{Name: "Olaf Larsen", Email: "olaf@example.com", Roles: strings.Join(agentRoles, ", ")},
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

// rolesBook is a roles workbook of the rows given, every one granting what it
// names out of every permission there is.
func rolesBook(t *testing.T, rows ...spreadsheet.RoleRow) []byte {
	t.Helper()

	book, err := spreadsheet.WriteRoles("", model.AllPermissions(), rows)
	if err != nil {
		t.Fatalf("building the roles workbook: %v", err)
	}

	return book
}

// roleDescription is what the role of a name says it is for, or "" where there
// is no such role.
func roleDescription(t *testing.T, c *client, name string) string {
	t.Helper()

	var listed listOf[struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}]

	c.must(c.api(http.MethodGet, "/roles", nil), http.StatusOK).Data(t, &listed)

	for _, role := range listed.Items {
		if role.Name == name {
			return role.Description
		}
	}

	return ""
}

// One role kept and one new, both read the tickets.
func keptAndNew(t *testing.T, admin *client) []byte {
	t.Helper()

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{
		"name": "Reviewer", "description": "reads tickets", "permissions": []string{model.PermTicketRead},
	}), http.StatusCreated, http.StatusOK)

	return rolesBook(t,
		spreadsheet.RoleRow{Name: "Reviewer", Description: "reads every ticket", Granted: []string{model.PermTicketRead}},
		spreadsheet.RoleRow{Name: "Auditor", Description: "reads tickets", Granted: []string{model.PermTicketRead}},
	)
}

func TestAnImportThatChoosesNothingWritesEveryRowAsBefore(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)
	book := keptAndNew(t, admin)

	written, r := importChoosing(t, admin, "/roles/import", book, "false", "")
	if !accepted(r.Status) {
		t.Fatalf("importing: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 2 {
		t.Errorf("an import that chose nothing wrote %d rows, want both", written.Imported)
	}

	if got := roleDescription(t, admin, "Reviewer"); got != "reads every ticket" {
		t.Errorf("the kept role says %q after the import, want the file's", got)
	}

	if got := roleDescription(t, admin, "Auditor"); got != "reads tickets" {
		t.Errorf("the new role says %q, want it made from the file", got)
	}
}

func TestALeftOutRowIsNotWritten(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)
	book := keptAndNew(t, admin)

	written, r := importChoosing(t, admin, "/roles/import", book, "false", "2")
	if !accepted(r.Status) {
		t.Fatalf("importing with row 2 left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("leaving out one row of two wrote %d, want 1", written.Imported)
	}

	if got := roleDescription(t, admin, "Reviewer"); got != "reads tickets" {
		t.Errorf("the role whose row was left out says %q, want what it said before", got)
	}

	if got := roleDescription(t, admin, "Auditor"); got != "reads tickets" {
		t.Errorf("the new role says %q, want it made from the row that was chosen", got)
	}
}

func TestARefusedRowLeftOutNoLongerRefusesTheFile(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)

	book := rolesBook(t,
		spreadsheet.RoleRow{Name: "Auditor", Description: "reads tickets", Granted: []string{model.PermTicketRead}},
		spreadsheet.RoleRow{Name: "Idle", Description: "holds nothing"},
	)

	if _, r := importChoosing(t, admin, "/roles/import", book, "false", ""); r.Status != http.StatusConflict {
		t.Fatalf("a file with a refused row and no choice answered %d, want %d", r.Status, http.StatusConflict)
	}

	written, r := importChoosing(t, admin, "/roles/import", book, "false", "3")
	if !accepted(r.Status) {
		t.Fatalf("importing with the refused row left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("wrote %d rows, want the one that was chosen", written.Imported)
	}

	if got := roleDescription(t, admin, "Idle"); got != "" {
		t.Error("the refused row that was left out was written")
	}
}

func TestAChoiceThatIsNotOneOrThatLeavesNothingIsRefused(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)

	book := rolesBook(t,
		spreadsheet.RoleRow{Name: "Auditor", Description: "reads tickets", Granted: []string{model.PermTicketRead}})

	if _, r := importChoosing(t, admin, "/roles/import", book, "false", "two"); r.Status != http.StatusBadRequest {
		t.Errorf("a skip that names no row answered %d, want %d", r.Status, http.StatusBadRequest)
	}

	_, r := importChoosing(t, admin, "/roles/import", book, "false", "2")
	if r.Status != http.StatusBadRequest || refusalOf(t, r).Code != "importNothingChosen" {
		t.Errorf("leaving out every row answered %d, body %.200q; want %d with importNothingChosen",
			r.Status, r.Body, http.StatusBadRequest)
	}
}
