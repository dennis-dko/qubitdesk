//go:build browser

package browser

import (
	"slices"
	"testing"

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

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Reviewer", Description: "Reads the tickets", Granted: []string{"tickets:read"}},
		{Name: "Planner", Description: "Reads the changes", Granted: []string{"changes:read"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	p := open(t)
	p.readyAdmin()
	p.checkRoles(file, "Planner")

	overlay := rolesCard + " .import-overlay"
	p.waitShown(overlay)

	var shown struct {
		Dialog  bool   `json:"dialog"`
		Covers  bool   `json:"covers"`
		Rows    int    `json:"rows"`
		File    string `json:"file"`
		Focused string `json:"focused"`
		Import  bool   `json:"import"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const overlay = document.querySelector('`+overlay+`');
		const r = overlay.getBoundingClientRect();
		const card = overlay.querySelector('[role="dialog"]');

		return {
			dialog: Boolean(card) && card.getAttribute('aria-modal') === 'true',
			covers: r.left <= 0 && r.top <= 0 && r.right >= innerWidth && r.bottom >= innerHeight,
			rows: overlay.querySelectorAll('table.import-preview tbody tr').length,
			file: overlay.querySelector('.import-file').textContent.trim(),
			focused: document.activeElement?.className ?? '',
			import: overlay.querySelector('button[data-i18n="wb.import"]').offsetParent !== null,
		};
	})())`, &shown)

	if !shown.Dialog || !shown.Covers {
		t.Errorf("the check is a modal dialog %v covering the window %v, want both", shown.Dialog, shown.Covers)
	}

	if shown.Rows != 2 || shown.File != "roles.xlsx" || !shown.Import {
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

	checkButton := rolesCard + ` button[data-i18n="wb.preview"]`
	giveUp := rolesCard + ` button[data-i18n="wb.clear"]`

	// Escape gives the file up with the check.
	p.run("close it", chromedp.KeyEvent("\u001b"))

	if p.visible(overlay) || p.visible(checkButton) || p.visible(giveUp) {
		t.Errorf("after Escape the check is open %v, and the card offers to check %v and to give up %v, want none of them",
			p.visible(overlay), p.visible(checkButton), p.visible(giveUp))
	}

	p.run("choose it again", chromedp.SetUploadFiles(rolesCard+` input[type="file"]`, []string{file}, chromedp.ByQuery))
	p.run("check it again", p.click(checkButton))
	p.waitShown(overlay)
	p.waitShown(overlay + ` button[data-i18n="wb.import"]`)
	p.run("import", p.click(overlay+` button[data-i18n="wb.import"]`))
	p.waitGone(overlay)

	var count int

	p.awaitJSON(`(async () => ((await api('/roles'))?.items ?? [])
		.filter((role) => role.name === 'Reviewer' || role.name === 'Planner').length)()`, &count)

	if count != 2 {
		t.Errorf("the import wrote %d roles, want the file's 2", count)
	}

	// The accounts' card opens its check the same way, and closes it by its way back.
	people, err := spreadsheet.WriteUsers("en", []spreadsheet.UserRow{
		{Name: "Carla Coral", Email: "carla@example.com", Roles: "Ticket Agent"},
	})
	peopleFile := writeBook(t, "users.xlsx", people, err)

	const card = `#view-users .card:has(input[type="file"])`

	p.run("check the accounts", p.openScreen("users"),
		chromedp.WaitVisible(card, chromedp.ByQuery),
		chromedp.SetUploadFiles(card+` input[type="file"]`, []string{peopleFile}, chromedp.ByQuery),
		p.click(card+` button[data-i18n="wb.preview"]`))
	p.waitShown(card + " .import-overlay")
	p.waitForText(card+" .import-overlay table.import-preview tbody", "Carla Coral")

	p.run("go back", p.click(card+" .import-overlay .import-close"))

	if p.visible(card + " .import-overlay") {
		t.Error("the accounts' check stayed open after its way back was pressed")
	}

	if p.visible(card+` button[data-i18n="wb.preview"]`) || p.visible(card+` button[data-i18n="wb.clear"]`) {
		t.Error("after the check's way back the card still offers to check the file and to give it up")
	}
}

// A file of roles is checked in the reader's words: each right by the title the
// legend gives it rather than by its identifier, and a shipped role by its name
// and purpose in the reader's language. Found by the maintainer on 2026-12-02 in
// the time recording this was cloned from: the check headed its columns with the
// rights' identifiers, and described the shipped roles in English on a German
// screen. A role of the file's own, or a description the file changes, is shown
// as the file has it, because that is what the import would write.
func TestARolesFileIsCheckedInTheReadersWords(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")

	var agent struct {
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}

	p.awaitJSON(`(async () => (await api('/roles')).items.find((role) => role.name === 'Ticket Agent Base Permission'))()`, &agent)

	book, err := spreadsheet.WriteRoles("en", model.AllPermissions(), []spreadsheet.RoleRow{
		{Name: "Ticket Agent Base Permission", Description: agent.Description, Granted: agent.Permissions},
		{Name: "reviewer", Description: "Reads the tickets", Granted: []string{"tickets:read"}},
	})
	file := writeBook(t, "roles.xlsx", book, err)

	p.run("check the roles", p.openScreen("roles"),
		chromedp.WaitVisible(rolesCard, chromedp.ByQuery),
		chromedp.SetUploadFiles(rolesCard+` input[type="file"]`, []string{file}, chromedp.ByQuery),
		p.click(rolesCard+` button[data-i18n="wb.preview"]`))
	p.waitShown(rolesCard + " .import-overlay")
	p.waitForText(rolesCard+" .import-overlay table.import-preview tbody", "reviewer")

	german := i18n.Dictionary("de")

	var check struct {
		Headings []string `json:"headings"`
		Shipped  []string `json:"shipped"`
		Own      []string `json:"own"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('`+rolesCard+` .import-overlay table.import-preview');
		const row = (word) => [...table.querySelectorAll('tbody tr')]
			.find((tr) => tr.textContent.includes(word));
		const words = (tr) => (tr ? [...tr.cells].map((td) => td.textContent.trim()) : []);
		return {
			headings: [...table.querySelectorAll('thead th')].map((th) => th.textContent.trim()),
			shipped: words(row('`+german["role.desc.Ticket Agent Base Permission"]+`') ?? row('Ticket Agent Base Permission')),
			own: words(row('reviewer')),
		};
	})())`, &check)

	if !slices.Contains(check.Headings, german["perm.tickets:read"]) || slices.Contains(check.Headings, "tickets:read") {
		t.Errorf("the check heads its columns %v, want the rights by their titles", check.Headings)
	}

	if !slices.Contains(check.Shipped, "Ticket Agent Base Permission") ||
		!slices.Contains(check.Shipped, german["role.desc.Ticket Agent Base Permission"]) {
		t.Errorf("the shipped role reads %v, want its name as it is and its purpose in German", check.Shipped)
	}

	if !slices.Contains(check.Own, "reviewer") || !slices.Contains(check.Own, "Reads the tickets") {
		t.Errorf("the file's own role reads %v, want it as the file has it", check.Own)
	}
}
