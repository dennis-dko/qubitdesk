//go:build browser

package browser

import (
	"slices"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// TestCheckingAFileOpensItsCheckOverTheScreen holds the check of an import to
// the window it opens in.
//
// Asked for by the maintainer on 2026-11-30: pressing "Daten prüfen" opens a
// window over the screen holding what the file would do - the rows, their
// ticks and the import itself - where the check used to stand under the card's
// buttons, as long as the file. The way back takes the focus, importing closes
// it, and a notice is drawn over it rather than behind it. Giving it up - its
// way back, Escape or a press beside it - gives the file up with it, so the card
// stands as it did before a file was chosen: the maintainer found on 2026-12-02
// that it went on offering to check a file he had given up.
func TestCheckingAFileOpensItsCheckOverTheScreen(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, time.August, 3, 0, 0, 0, 0, time.UTC)

	book, err := spreadsheet.Write([]spreadsheet.Row{
		{Date: day, Hours: 2, Description: "Planning"},
		{Date: day, Hours: 1.5, Description: "Review"},
	})
	file := writeBook(t, "entries.xlsx", book, err)

	p := open(t)
	p.readyWorker()

	p.run("check the file", p.click(`.tab[data-view="timesheets"]`),
		p.click(`#timesheets-tabs [data-card-tab="entries"]`),
		chromedp.WaitVisible("#wb-actions", chromedp.ByID),
		chromedp.SetUploadFiles("#wb-file", []string{file}, chromedp.ByQuery),
		p.click("#wb-preview"))
	p.waitShown("#wb-dialog")

	var shown struct {
		Dialog  bool   `json:"dialog"`
		Covers  bool   `json:"covers"`
		Rows    int    `json:"rows"`
		File    string `json:"file"`
		Focused string `json:"focused"`
		Import  bool   `json:"import"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const overlay = document.querySelector('#wb-dialog');
		const r = overlay.getBoundingClientRect();
		const card = overlay.querySelector('[role="dialog"]');

		return {
			dialog: Boolean(card) && card.getAttribute('aria-modal') === 'true',
			covers: r.left <= 0 && r.top <= 0 && r.right >= innerWidth && r.bottom >= innerHeight,
			rows: overlay.querySelectorAll('#table-workbook tbody tr').length,
			file: overlay.querySelector('.import-file').textContent.trim(),
			focused: document.activeElement?.className ?? '',
			import: overlay.querySelector('#wb-import').offsetParent !== null,
		};
	})())`, &shown)

	if !shown.Dialog || !shown.Covers {
		t.Errorf("the check is a modal dialog %v covering the window %v, want both", shown.Dialog, shown.Covers)
	}

	if shown.Rows != 2 || shown.File != "entries.xlsx" || !shown.Import {
		t.Errorf("the check holds %d rows of %q with the import offered %v, want the file's 2 rows, its name and the import",
			shown.Rows, shown.File, shown.Import)
	}

	if shown.Focused != "secondary import-close" {
		t.Errorf("the focus is on %q when the check opens, want the way back", shown.Focused)
	}

	// A notice is drawn over the check, so a refusal is read where it happens.
	var noticeOnTop bool

	p.run("say something", chromedp.Evaluate(`toast('A notice over the check')`, nil))
	// Asked of its cross, which takes a press: the rest of a notice lets presses
	// through to what is under it, and so answers no question about what is on top.
	p.evalJSON(`JSON.stringify((() => {
		const cross = [...document.querySelectorAll('#toast .toast-close')].pop();
		const r = cross.getBoundingClientRect();

		return cross.contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
	})())`, &noticeOnTop)

	if !noticeOnTop {
		t.Error("a notice is drawn behind the check")
	}

	// Escape gives the file up with the check.
	p.run("close it", chromedp.KeyEvent("\u001b"))

	if p.visible("#wb-dialog") || p.visible("#wb-preview") || p.visible("#wb-clear") {
		t.Errorf("after Escape the check is open %v, and the card offers to check %v and to give up %v, want none of them",
			p.visible("#wb-dialog"), p.visible("#wb-preview"), p.visible("#wb-clear"))
	}

	p.run("choose it again", chromedp.SetUploadFiles("#wb-file", []string{file}, chromedp.ByQuery))
	p.run("check it again", p.click("#wb-preview"))
	p.waitShown("#wb-dialog")
	p.waitShown("#wb-import")
	p.run("import", p.click("#wb-import"))
	p.waitGone("#wb-dialog")

	var count int

	p.awaitJSON(`(async () => (await api('/timesheets?from=2026-08-03&to=2026-08-03'))?.items?.length ?? -1)()`, &count)

	if count != 2 {
		t.Errorf("the import wrote %d entries, want the file's 2", count)
	}

	// The tables' cards open theirs the same way, and close it by its way back.
	projects, err := spreadsheet.WriteProjects("en", []spreadsheet.ProjectRow{
		{Name: "Attic", StartDate: day},
	})
	projectFile := writeBook(t, "projects.xlsx", projects, err)

	const card = `#view-projects .card:has(input[type="file"])`

	p.run("check the projects", p.click(`.tab[data-view="projects"]`),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{projectFile}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitShown(card + " .import-overlay")
	p.waitForText(card+" .import-overlay table.import-preview tbody", "Attic")

	p.run("go back", p.click(card+" .import-overlay .import-close"))

	if p.visible(card + " .import-overlay") {
		t.Error("the projects' check stayed open after its way back was pressed")
	}

	if p.visible(card+` button[data-i18n="wb.preview"]`) || p.visible(card+` button[data-i18n="wb.clear"]`) {
		t.Error("after the check's way back the card still offers to check the file and to give it up")
	}
}

// A file of roles is checked in the reader's words: each right by the title the
// legend gives it rather than by its identifier, and a shipped role by its name
// and purpose in the reader's language. Found by the maintainer on 2026-12-02:
// the check headed its columns "timesheets:read:own" and the like, and described
// the shipped roles in English on a German screen. A role of the file's own, or
// a description the file changes, is shown as the file has it, because that is
// what the import would write.
func TestARolesFileIsCheckedInTheReadersWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	var user struct {
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}

	p.awaitJSON(`(async () => (await api('/roles')).items.find((role) => role.name === 'user'))()`, &user)

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "user", Description: user.Description, Granted: user.Permissions},
		{Name: "reviewer", Description: "Reads their own time", Granted: []string{"timesheets:read:own"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	const card = `#view-roles .card:has(input[type="file"])`

	p.run("check the roles", p.click(`.tab[data-view="roles"]`),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitShown(card + " .import-overlay")
	p.waitForText(card+" .import-overlay table.import-preview tbody", "reviewer")

	german := i18n.Dictionary("de")

	var check struct {
		Headings []string `json:"headings"`
		Shipped  []string `json:"shipped"`
		Own      []string `json:"own"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('`+card+` .import-overlay table.import-preview');
		const row = (word) => [...table.querySelectorAll('tbody tr')]
			.find((tr) => tr.textContent.includes(word));
		const words = (tr) => (tr ? [...tr.cells].map((td) => td.textContent.trim()) : []);
		return {
			headings: [...table.querySelectorAll('thead th')].map((th) => th.textContent.trim()),
			shipped: words(row('`+german["role.desc.user"]+`') ?? row('user')),
			own: words(row('reviewer')),
		};
	})())`, &check)

	if !slices.Contains(check.Headings, german["perm.timesheets:read:own"]) || slices.Contains(check.Headings, "timesheets:read:own") {
		t.Errorf("the check heads its columns %v, want the rights by their titles", check.Headings)
	}

	if !slices.Contains(check.Shipped, german["role.name.user"]) || !slices.Contains(check.Shipped, german["role.desc.user"]) {
		t.Errorf("the shipped role reads %v, want its name and purpose in German", check.Shipped)
	}

	if !slices.Contains(check.Own, "reviewer") || !slices.Contains(check.Own, "Reads their own time") {
		t.Errorf("the file's own role reads %v, want it as the file has it", check.Own)
	}
}
