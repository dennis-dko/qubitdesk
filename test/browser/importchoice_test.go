//go:build browser

package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// A checked file ticks the rows that would do something, and only the ticked
// ones are written.
//
// Asked for by the maintainer on 2026-11-27, after asking what happens when the
// same file is imported a second time, and taken further on 2026-11-30: a row
// that would change nothing, or record a time entry that is recorded already,
// is shown and cannot be ticked, so importing a file again writes nothing
// twice; a refused row cannot be ticked; a row repeating an earlier one of the
// file starts unticked; and every row is marked in the colour of what it is.

// refusalsDrawn starts a record of every row of the time entries' preview that is
// ever drawn as refused, by its line in the file, so that a refusal on screen for
// no longer than a request is seen as well as one that stays.
const refusalsDrawn = `(() => {
	window.refusedRowsDrawn = [];

	const note = () => {
		for (const line of document.querySelectorAll('#table-workbook tbody tr.state-refused')) {
			const number = line.cells[1]?.textContent.trim();
			if (number && !window.refusedRowsDrawn.includes(number)) window.refusedRowsDrawn.push(number);
		}
	};

	new MutationObserver(note).observe(document.querySelector('#table-workbook'),
		{ subtree: true, childList: true, attributes: true, attributeFilter: ['class'] });
})()`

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

	path := filepath.Join(t.TempDir(), name)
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

func TestAnEntryRecordedAlreadyCannotBeTickedAndADayMakesRoomForTheTicked(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, time.August, 3, 0, 0, 0, 0, time.UTC)

	book, err := spreadsheet.Write([]spreadsheet.Row{
		{Date: day, Hours: 4, Description: "Build"},
		{Date: day, Hours: 3, Description: "Review"},
		{Date: day, Hours: 2, Description: "Plan"},
	})
	file := writeBook(t, "entries.xlsx", book, err)

	p := open(t)
	p.readyWorker()

	// A day of eight hours, four of which are recorded already.
	var id string

	p.evalJSON(`JSON.stringify(String(me.user.id))`, &id)

	if status := p.askThePage("PUT", "/users/"+id+"/working-times", `JSON.stringify({ maxDailyHours: 8 })`); status != "200" {
		t.Fatalf("setting the day's ceiling answered %s", status)
	}

	if status := p.askThePage("POST", "/timesheets",
		`JSON.stringify({ date: '2026-08-03', durationHours: 4, description: 'Build' })`); status != "201" {
		t.Fatalf("booking the recorded hours answered %s", status)
	}

	p.run("check the file", p.click(`.tab[data-view="timesheets"]`),
		p.click(`#timesheets-tabs [data-card-tab="entries"]`),
		chromedp.WaitVisible("#wb-actions", chromedp.ByID),
		chromedp.SetUploadFiles("#wb-file", []string{file}, chromedp.ByQuery),
		chromedp.Evaluate(refusalsDrawn, nil),
		p.click("#wb-preview"))

	// Asked for what is ticked, the three hours fit and the two after them do
	// not. The check before that counted the recorded four hours a second time
	// and refused both new rows, and its answer is not one the card shows.
	p.waitEvaluates("the three new hours fit once the recorded ones are left out", `(() => {
		const said = [...document.querySelectorAll('#table-workbook tbody tr')].map((line) => line.cells[line.cells.length - 1].textContent.trim());
		return said.slice(0, 2).join('|');
	})()`, "already recorded|new")

	var drawnRefused []string

	p.evalJSON(`JSON.stringify(window.refusedRowsDrawn)`, &drawnRefused)

	if slices.Contains(drawnRefused, "3") {
		t.Errorf("row 3 was drawn as refused before the answer for what is ticked came back "+
			"(rows drawn refused: %v); the three hours fit that day, and the card flashed a refusal "+
			"nobody would meet", drawnRefused)
	}

	p.expectAligned(t, "#table-workbook")

	rows := p.readPreview("#table-workbook")
	expectRow(t, rows, "2", false, true, "already recorded")
	expectRow(t, rows, "3", true, false, "new")

	if row := rows["4"]; row.Ticked || !row.Disabled {
		t.Errorf("row 4 is ticked %v and can be ticked %v in a day the ticked rows fill, want neither", row.Ticked, !row.Disabled)
	}

	// Unticked, the three hours make room, and the two hours that could not be
	// ticked come back ticked, because nobody unticked them.
	p.run("untick the three hours", chromedp.Click(`#table-workbook tbody tr:nth-child(2) .import-pick`, chromedp.ByQuery))
	p.waitEvaluates("the two hours are ticked once there is room", `String(document.querySelector('#table-workbook tbody tr:last-child .import-pick').checked)`, "true")

	if said := p.text("#wb-summary"); said != "Chosen to import: 1 · can be imported: 2 of 3" {
		t.Errorf("the card says %q, want what is chosen", said)
	}

	p.run("import", p.click("#wb-import"))
	p.waitGone("#wb-preview-wrap")

	var count int

	p.awaitJSON(`(async () => (await api('/timesheets?from=2026-08-03&to=2026-08-03'))?.items?.length ?? -1)()`, &count)

	if count != 2 {
		t.Errorf("the day holds %d entries after the import, want the recorded one and the one ticked", count)
	}
}

func TestAProjectRowThatChangesNothingCannotBeTicked(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)

	book, err := spreadsheet.WriteProjects("en", []spreadsheet.ProjectRow{
		{Name: "Roof", StartDate: start},
		{Name: "Attic", StartDate: start},
	})
	file := writeBook(t, "projects.xlsx", book, err)

	p := open(t)
	p.readyWorker()

	if status := p.askThePage("POST", "/projects", `JSON.stringify({ name: 'Roof', startDate: '2026-09-01' })`); status != "201" {
		t.Fatalf("creating the project answered %s", status)
	}

	const card = `#view-projects .card:has(input[type="file"])`

	p.run("check the file", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitForText(card+" table.import-preview tbody", "Attic")

	p.expectAligned(t, card+" table.import-preview")

	rows := p.readPreview(card + " table.import-preview")
	expectRow(t, rows, "2", false, true, "unchanged")
	expectRow(t, rows, "3", true, false, "new")

	// Nothing ticked, nothing to import - and the line says so rather than "0 of 2".
	p.run("untick the new row", chromedp.Click(card+` tbody tr:last-child .import-pick`, chromedp.ByQuery))

	if p.visible(card + ` button[data-i18n="wb.import"]`) {
		t.Error("the import is offered with no row ticked")
	}

	if said := p.text(card + " .import-summary"); said != "Nothing chosen to import yet: tick what should be imported." {
		t.Errorf("the card says %q with nothing ticked", said)
	}

	// Every row that can be, from the heading: not the one that changes nothing.
	p.run("tick every row", chromedp.Click(card+` thead .import-pick-all`, chromedp.ByQuery))

	if said := p.text(card + " .import-summary"); said != "Chosen to import: 1 · can be imported: 1 of 2" {
		t.Errorf("the card says %q with every row ticked", said)
	}
}

// TestEveryRowOfAnImportIsMarkedInTheColourOfWhatItIs checks a file with one row
// of every kind a time entry can be: recorded already, new, repeating the new
// one, and refused. Each row's edge and the mark in its last cell are in a
// colour of their own, the line over the table counts the kinds in the same
// colours, and the repeated row says which row it repeats and starts unticked
// while it can still be ticked. Asked about by the maintainer on 2026-11-30:
// the preview said what each row would do in grey words, and only a refused
// row had a colour.
func TestEveryRowOfAnImportIsMarkedInTheColourOfWhatItIs(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, time.August, 3, 0, 0, 0, 0, time.UTC)

	book, err := spreadsheet.Write([]spreadsheet.Row{
		{Date: day, Hours: 2, Description: "Planning"},
		{Date: day, Hours: 1.5, Description: "Review"},
		{Date: day, Hours: 1.5, Description: "Review"},
		{Date: day, Hours: 1, Project: "Nowhere", Description: "Lost"},
	})
	file := writeBook(t, "entries.xlsx", book, err)

	p := open(t)
	p.readyWorker()

	if status := p.askThePage("POST", "/timesheets",
		`JSON.stringify({ date: '2026-08-03', durationHours: 2, description: 'Planning' })`); status != "201" {
		t.Fatalf("booking the recorded hours answered %s", status)
	}

	p.run("check the file", p.click(`.tab[data-view="timesheets"]`),
		p.click(`#timesheets-tabs [data-card-tab="entries"]`),
		chromedp.WaitVisible("#wb-actions", chromedp.ByID),
		chromedp.SetUploadFiles("#wb-file", []string{file}, chromedp.ByQuery),
		p.click("#wb-preview"))
	p.waitForText("#table-workbook tbody", "Lost")

	rows := p.readPreview("#table-workbook")
	expectRow(t, rows, "2", false, true, "already recorded")
	expectRow(t, rows, "3", true, false, "new")
	expectRow(t, rows, "4", false, false, "repeats row 3 of the file")

	if row := rows["5"]; row.Ticked || !row.Disabled {
		t.Errorf("the refused row is ticked %v and can be ticked %v, want neither", row.Ticked, !row.Disabled)
	}

	var marks []struct {
		Kind  string `json:"kind"`
		Edge  string `json:"edge"`
		Mark  string `json:"mark"`
		Count string `json:"count"`
	}

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#table-workbook tbody tr')].map((line) => {
		const kind = [...line.classList].find((name) => name.startsWith('state-')) ?? '';
		const mark = line.querySelector('.import-state');
		const counted = document.querySelector('#wb-legend .' + kind);

		return {
			kind,
			edge: getComputedStyle(line.cells[0]).boxShadow,
			mark: mark ? getComputedStyle(mark).color : '',
			count: counted ? getComputedStyle(counted).color + ' ' + counted.textContent.trim() : '',
		};
	}))`, &marks)

	kinds := []string{"state-exists", "state-new", "state-duplicate", "state-refused"}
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

	if said := p.text("#wb-legend"); said != "1 new1 repeated in the file1 already recorded1 cannot be imported" {
		t.Errorf("the line over the table says %q, want one of each kind in the order new, repeated, recorded, refused", said)
	}

	// The repeated row can be ticked: two identical entries can be two meetings.
	p.run("tick the repeated row", chromedp.Click(`#table-workbook tbody tr:nth-child(3) .import-pick`, chromedp.ByQuery))

	if said := p.text("#wb-summary"); said != "Chosen to import: 2 · can be imported: 2 of 4" {
		t.Errorf("the card says %q with the repeated row ticked", said)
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

	start := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)

	book, err := spreadsheet.WriteProjects("en", []spreadsheet.ProjectRow{
		{Name: "Roof", StartDate: start},
		{Name: "Attic", StartDate: start},
	})
	file := writeBook(t, "projects.xlsx", book, err)

	p := open(t)
	p.readyWorker()

	for _, name := range []string{"Roof", "Attic"} {
		if status := p.askThePage("POST", "/projects",
			`JSON.stringify({ name: '`+name+`', startDate: '2026-09-01' })`); status != "201" {
			t.Fatalf("creating %s answered %s", name, status)
		}
	}

	const card = `#view-projects .card:has(input[type="file"])`

	p.run("check the file", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitForText(card+" table.import-preview tbody", "Attic")

	rows := p.readPreview(card + " table.import-preview")
	expectRow(t, rows, "2", false, true, "unchanged")
	expectRow(t, rows, "3", false, true, "unchanged")

	if said := p.text(card + " .import-summary"); said != "No row of this file can be imported; the table says why for each." {
		t.Errorf("a file of nothing to import says %q", said)
	}

	if p.visible(card + ` thead .import-pick-all`) {
		t.Error("the heading offers to tick every row of a file none of whose rows can be ticked")
	}

	if p.visible(card + ` button[data-i18n="wb.import"]`) {
		t.Error("the import is offered for a file with nothing to import")
	}
}
