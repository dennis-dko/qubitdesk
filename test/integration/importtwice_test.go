//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// A file that says the same thing twice.
//
// Asked about by the maintainer on 2026-11-30: whether a row repeated in the
// file is shown. It was not. A role or an account is matched by its name or its
// address, so two rows naming the same one cannot both be written: two rows for
// a new role were previewed as fine and stopped the import half-way, at the
// second, on the name being taken. The later row is refused now and says which
// row named it first.
func TestARowNamingWhatAnEarlierRowNamesIsRefused(t *testing.T) {
	t.Parallel()

	a, admin, _ := startWithWorker(t)
	a.signInAsAgent(admin, "Olaf", "olaf@example.com")

	roles, err := spreadsheet.WriteRoles("", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Auditor", Description: "reads tickets", Granted: []string{model.PermTicketRead}},
		{Name: "Auditor", Description: "reads reports", Granted: []string{model.PermReportRead}},
	})
	if err != nil {
		t.Fatalf("building the roles workbook: %v", err)
	}

	people, err := spreadsheet.WriteUsers("", []spreadsheet.UserRow{
		{Name: "Olaf Larsen", Email: "olaf@example.com", Roles: strings.Join(agentRoles, ", ")},
		{Name: "Olaf L.", Email: "Olaf@Example.com", Roles: strings.Join(agentRoles, ", ")},
	})
	if err != nil {
		t.Fatalf("building the accounts workbook: %v", err)
	}

	for _, file := range []struct {
		what   string
		path   string
		book   []byte
		states map[int]string
	}{
		{"the roles", "/roles/import", roles, map[int]string{2: "new", 3: "refused: duplicateInFile"}},
		{"the accounts", "/users/import", people, map[int]string{2: "changes", 3: "refused: duplicateInFile"}},
	} {
		preview, r := importChoosing(t, admin, file.path, file.book, "true", "")
		if !accepted(r.Status) {
			t.Fatalf("previewing %s: status %d, body %.300q", file.what, r.Status, r.Body)
		}

		expectStates(t, file.what, statesOf(preview), file.states)

		// Without a choice the file is refused whole, as any file with a refused
		// row is, rather than written twice over.
		if _, r := importChoosing(t, admin, file.path, file.book, "false", ""); r.Status != http.StatusConflict {
			t.Errorf("%s: importing the file with its repeated row answered %d, want %d",
				file.what, r.Status, http.StatusConflict)
		}
	}

	written, r := importChoosing(t, admin, "/roles/import", roles, "false", "3")
	if !accepted(r.Status) {
		t.Fatalf("importing the roles with the repeated row left out: status %d, body %.300q", r.Status, r.Body)
	}

	if written.Imported != 1 {
		t.Errorf("wrote %d roles, want the one the file names", written.Imported)
	}

	if got := roleDescription(t, admin, "Auditor"); got != "reads tickets" {
		t.Errorf("the role the file names twice says %q, want what its first row says", got)
	}
}
