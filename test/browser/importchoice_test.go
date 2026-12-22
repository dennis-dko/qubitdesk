//go:build browser

package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A checked file ticks the rows that would do something, and only the ticked
// ones are written.
//
// Asked for by the maintainer on 2026-11-27, after asking what happens when the
// same file is imported a second time, and taken further on 2026-11-30: a row
// that would change nothing is shown and cannot be ticked, so importing a file
// again writes nothing twice; a refused row cannot be ticked; and every row is
// marked in the colour of what it is. The time recording this was cloned from
// held this to its time entries and projects; here it is held to the roles,
// whose file can say every one of those things.

// rolesCard is the card the roles are imported on.
const rolesCard = `#view-roles .card:has(input[type="file"])`

// makeRoles creates roles of the installation's own from the signed-in page, each
// reading the tickets, with the description it is given.
func (p *page) makeRoles(described map[string]string) {
	p.t.Helper()

	for name, description := range described {
		if status := p.askThePage("POST", "/roles", fmt.Sprintf(
			`JSON.stringify({ name: %q, description: %q, permissions: ['tickets:read'] })`, name, description)); status != "201" {
			p.t.Fatalf("creating the role %s answered %s", name, status)
		}
	}
}

// checkRoles hands the roles' card a file and checks it, waiting for the row the
// last name is on.
func (p *page) checkRoles(file, last string) {
	p.t.Helper()

	p.run("check the file", p.openScreen("roles"),
		chromedp.WaitVisible(rolesCard, chromedp.ByQuery),
		chromedp.SetUploadFiles(rolesCard+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(rolesCard+` button[data-i18n="wb.preview"]`))
	p.waitForText(rolesCard+" table.import-preview tbody", last)
}

// previewRow is a row of an import's preview as somebody sees it.
type previewRow struct {
	Row      string `json:"row"`
	Ticked   bool   `json:"ticked"`
	Disabled bool   `json:"disabled"`
	Shown    bool   `json:"shown"`
	Says     string `json:"says"`
}

// readPreview reads the rows of the preview a selector names, by their line in
// the file, every page of it: a long preview shows ten rows at a time.
func (p *page) readPreview(table string) map[string]previewRow {
	p.t.Helper()

	var rows []previewRow

	p.evalJSON(`JSON.stringify([...pagers.get(document.querySelector('`+table+`')).rows].map((line) => {
		const box = line.querySelector('.import-pick');
		const cells = [...line.cells];

		return {
			row: cells[1]?.textContent.trim() ?? '',
			ticked: Boolean(box?.checked),
			disabled: Boolean(box?.disabled),
			shown: Boolean(box) && !box.hidden,
			says: cells[cells.length - 1]?.textContent.trim() ?? '',
		};
	}))`, &rows)

	byLine := map[string]previewRow{}
	for _, row := range rows {
		byLine[row.Row] = row
	}

	return byLine
}

// writeBook puts a workbook where the browser can be handed it.
func writeBook(t *testing.T, name string, book []byte, err error) string {
	t.Helper()

	if err != nil {
		t.Fatalf("building %s: %v", name, err)
	}

	path := filepath.Join(tempdir.New(t), name)
	if err := os.WriteFile(path, book, 0o600); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}

	return path
}

// askThePage sends a request from the signed-in page and answers its status.
func (p *page) askThePage(method, path, body string) string {
	p.t.Helper()

	var status string

	p.run(method+" "+path, chromedp.Evaluate(fmt.Sprintf(`(async () => {
		const csrf = document.cookie.split(';').map(c => c.trim())
			.find(c => c.startsWith('qubitdesk_csrf='))?.slice('qubitdesk_csrf='.length) ?? '';
		const r = await fetch('/api/v1%s', {
			method: %q,
			credentials: 'same-origin',
			headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
			body: %s,
		});
		return String(r.status);
	})()`, path, method, body), &status, awaitPromise))

	return status
}

// expectAligned holds a preview's headings to its cells: as many of one as of
// the other. The tick boxes' heading was once removed by the selection a table
// gets for deleting rows, which took it for its own, and every heading then stood
// over the cell to the left of its column.
func (p *page) expectAligned(t *testing.T, table string) {
	t.Helper()

	var counts struct {
		Head int `json:"head"`
		Row  int `json:"row"`
	}

	p.evalJSON(`JSON.stringify({
		head: document.querySelector('`+table+` thead tr').cells.length,
		row: document.querySelector('`+table+` tbody tr').cells.length,
	})`, &counts)

	if counts.Head != counts.Row {
		t.Errorf("%s has %d headings over rows of %d cells", table, counts.Head, counts.Row)
	}
}

func expectRow(t *testing.T, rows map[string]previewRow, line string, ticked, disabled bool, says string) {
	t.Helper()

	row, ok := rows[line]

	switch {
	case !ok:
		t.Errorf("the preview has no row %s: %+v", line, rows)
	case row.Ticked != ticked || row.Disabled != disabled || row.Says != says:
		t.Errorf("row %s is ticked %v, can be ticked %v and says %q; want ticked %v, can be ticked %v, saying %q",
			line, row.Ticked, !row.Disabled, row.Says, ticked, !disabled, says)
	case row.Shown == row.Disabled:
		// Asked for by the maintainer on 2026-12-01: a box nobody can tick is
		// not shown at all, rather than greyed out.
		t.Errorf("row %s shows its tick box %v and can be ticked %v; want the box exactly where it can be ticked",
			line, row.Shown, !row.Disabled)
	}
}

func TestARoleRowThatChangesNothingCannotBeTicked(t *testing.T) {
	t.Parallel()

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Reviewer", Description: "Reads the tickets", Granted: []string{"tickets:read"}},
		{Name: "Auditor", Description: "Reads the tickets too", Granted: []string{"tickets:read"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	p := open(t)
	p.readyAdmin()
	p.makeRoles(map[string]string{"Reviewer": "Reads the tickets"})
	p.checkRoles(file, "Auditor")

	p.expectAligned(t, rolesCard+" table.import-preview")

	rows := p.readPreview(rolesCard + " table.import-preview")
	expectRow(t, rows, "2", false, true, "unchanged")
	expectRow(t, rows, "3", true, false, "new")

	// Nothing ticked, nothing to import - and the line says so rather than "0 of 2".
	p.run("untick the new row", chromedp.Click(rolesCard+` tbody tr:last-child .import-pick`, chromedp.ByQuery))

	if p.visible(rolesCard + ` button[data-i18n="wb.import"]`) {
		t.Error("the import is offered with no row ticked")
	}

	if said := p.text(rolesCard + " .import-summary"); said != "Nothing chosen to import yet: tick what should be imported." {
		t.Errorf("the card says %q with nothing ticked", said)
	}

	// Every row that can be, from the heading: not the one that changes nothing.
	p.run("tick every row", chromedp.Click(rolesCard+` thead .import-pick-all`, chromedp.ByQuery))

	if said := p.text(rolesCard + " .import-summary"); said != "Chosen to import: 1 · can be imported: 1 of 2" {
		t.Errorf("the card says %q with every row ticked", said)
	}
}

// TestEveryRowOfAnImportIsMarkedInTheColourOfWhatItIs checks a file with one row
// of every kind a role can be: changing nothing, changing something, new, and
// refused. Each row's edge and the mark in its last cell are in a colour of
// their own, and the line over the table counts the kinds in the same colours.
// Asked about by the maintainer on 2026-11-30: the preview said what each row
// would do in grey words, and only a refused row had a colour.
func TestEveryRowOfAnImportIsMarkedInTheColourOfWhatItIs(t *testing.T) {
	t.Parallel()

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Reviewer", Description: "Reads the tickets", Granted: []string{"tickets:read"}},
		{Name: "Auditor", Description: "Reads the tickets and asks about them", Granted: []string{"tickets:read"}},
		{Name: "Planner", Description: "Reads the changes", Granted: []string{"changes:read"}},
		{Name: "Idle", Description: "Holds nothing"},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	p := open(t)
	p.readyAdmin()
	p.makeRoles(map[string]string{"Reviewer": "Reads the tickets", "Auditor": "Reads the tickets"})
	p.checkRoles(file, "Idle")

	rows := p.readPreview(rolesCard + " table.import-preview")
	expectRow(t, rows, "2", false, true, "unchanged")
	expectRow(t, rows, "3", true, false, "changes")
	expectRow(t, rows, "4", true, false, "new")

	if row := rows["5"]; row.Ticked || !row.Disabled {
		t.Errorf("the refused row is ticked %v and can be ticked %v, want neither", row.Ticked, !row.Disabled)
	}

	var marks []struct {
		Kind  string `json:"kind"`
		Edge  string `json:"edge"`
		Mark  string `json:"mark"`
		Count string `json:"count"`
	}

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('`+rolesCard+` table.import-preview tbody tr')].map((line) => {
		const kind = [...line.classList].find((name) => name.startsWith('state-')) ?? '';
		const mark = line.querySelector('.import-state');
		const counted = document.querySelector('`+rolesCard+` .import-legend .' + kind);

		return {
			kind,
			edge: getComputedStyle(line.cells[0]).boxShadow,
			mark: mark ? getComputedStyle(mark).color : '',
			count: counted ? getComputedStyle(counted).color + ' ' + counted.textContent.trim() : '',
		};
	}))`, &marks)

	kinds := []string{"state-unchanged", "state-changes", "state-new", "state-refused"}
	edges := map[string]string{}

	for i, mark := range marks {
		if i >= len(kinds) || mark.Kind != kinds[i] {
			t.Errorf("row %d is marked %q, want the kinds %v in order", i+2, mark.Kind, kinds)

			continue
		}

		if other, taken := edges[mark.Edge]; taken {
			t.Errorf("%s has the edge %s, the same as %s", mark.Kind, mark.Edge, other)
		}

		edges[mark.Edge] = mark.Kind

		// The line over the table counts the kind in the colour of the row's mark;
		// a refused row says why rather than wearing a mark.
		if mark.Kind != "state-refused" && (mark.Count == "" || !strings.HasPrefix(mark.Count, mark.Mark+" ")) {
			t.Errorf("%s's mark is %s, and the line over the table counts it as %q", mark.Kind, mark.Mark, mark.Count)
		}
	}

	if said := p.text(rolesCard + " .import-legend"); said != "1 new1 changes1 unchanged1 cannot be imported" {
		t.Errorf("the line over the table says %q, want one of each kind in the order new, changes, unchanged, refused", said)
	}

	if said := p.text(rolesCard + " .import-summary"); said != "Chosen to import: 2 · can be imported: 2 of 4" {
		t.Errorf("the card says %q, want the new row and the changed one chosen", said)
	}
}

// A file none of whose rows can be imported says so, and offers nothing to tick
// or to press.
//
// Asked about by the maintainer on 2026-12-01: "Chosen to import: 0 of 2" over a
// table of rows that all change nothing read as though something had gone wrong
// with the ticks, and a column of boxes nobody could tick said nothing at all.
func TestAFileWithNothingToImportSaysSo(t *testing.T) {
	t.Parallel()

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Reviewer", Description: "Reads the tickets", Granted: []string{"tickets:read"}},
		{Name: "Auditor", Description: "Reads the tickets too", Granted: []string{"tickets:read"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	p := open(t)
	p.readyAdmin()
	p.makeRoles(map[string]string{"Reviewer": "Reads the tickets", "Auditor": "Reads the tickets too"})
	p.checkRoles(file, "Auditor")

	rows := p.readPreview(rolesCard + " table.import-preview")
	expectRow(t, rows, "2", false, true, "unchanged")
	expectRow(t, rows, "3", false, true, "unchanged")

	if said := p.text(rolesCard + " .import-summary"); said != "No row of this file can be imported; the table says why for each." {
		t.Errorf("a file of nothing to import says %q", said)
	}

	if p.visible(rolesCard + ` thead .import-pick-all`) {
		t.Error("the heading offers to tick every row of a file none of whose rows can be ticked")
	}

	if p.visible(rolesCard + ` button[data-i18n="wb.import"]`) {
		t.Error("the import is offered for a file with nothing to import")
	}
}
