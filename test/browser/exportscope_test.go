//go:build browser

package browser

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// An export that asks first: everything, or the page on screen.
//
// Asked for by the maintainer on 2026-11-30, for every card that imports and
// exports: pressing an export opens a small menu under it with the two, and
// choosing one exports it. The page is what the table is showing - the rows on
// screen of a table the browser pages.

// exportAs presses an export that asks first and chooses everything ("all") or
// the page on screen ("page") from its menu.
func (p *page) exportAs(button, scope string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		item := button + ` ~ .export-menu [data-scope="` + scope + `"]`

		if err := p.click(button).Do(ctx); err != nil {
			return err
		}

		return chromedp.Run(ctx,
			chromedp.WaitVisible(item, chromedp.ByQuery),
			chromedp.Click(item, chromedp.ByQuery))
	})
}

// focusAfterChoosing opens an export that asks first and makes the choice from
// the keyboard, and answers where the focus is once the menu has gone with the
// chosen item - which is the moment the focus could be lost.
func (p *page) focusAfterChoosing(button, scope string) string {
	p.t.Helper()

	item := button + ` ~ .export-menu [data-scope="` + scope + `"]`

	p.run("open "+button+" and choose from the keyboard",
		chromedp.Focus(button, chromedp.ByQuery),
		chromedp.KeyEvent(kb.Enter),
		chromedp.WaitVisible(item, chromedp.ByQuery),
		chromedp.Focus(item, chromedp.ByQuery),
		chromedp.KeyEvent(kb.Enter),
		chromedp.WaitNotVisible(item, chromedp.ByQuery))

	return p.whereFocusIs(button)
}

// exportsAsked is every address the page has fetched that contains part, in the
// order it fetched them. A browser notes 250 of them unless it is told to keep
// more, and signing in and loading every screen once comes to about that many.
func (p *page) exportsAsked(part string) []string {
	p.t.Helper()

	var asked []string

	p.evalJSON(fmt.Sprintf(`(performance.setResourceTimingBufferSize(5000), JSON.stringify(performance
		.getEntriesByType('resource').map((entry) => entry.name).filter((name) => name.includes(%q))))`, part), &asked)

	return asked
}

// TestAnExportAsksForEverythingOrThePageOnScreen presses the accounts' export:
// it asks rather than exports, and the page it is told to export is the ten
// accounts on screen, named by their ids.
func TestAnExportAsksForEverythingOrThePageOnScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Eleven more than the administrator, so that ten a page leaves a second one.
	for i := 1; i <= 11; i++ {
		if status := p.askThePage("POST", "/users", fmt.Sprintf(`JSON.stringify({ name: 'Agent %02d',
			email: 'agent%02d@example.com', role: 'Ticket Agent', password: 'agent-password-1' })`, i, i)); status != "201" {
			t.Fatalf("creating account %d answered %s", i, status)
		}
	}

	const card = `#view-users .card:has(input[type="file"])`
	const xlsx = card + ` [data-i18n="wb.export"]`

	p.run("open the accounts", p.openScreen("users"),
		chromedp.Evaluate(`refreshAll()`, nil))
	p.waitForRows("#table-users tbody tr", 12)
	p.run("show ten a page", p.chooseOption(card+` .pager select.pager-size`, "10"))
	p.waitForRows("#table-users tbody tr", 10)

	// Pressed, the export asks rather than exports.
	before := len(p.exportsAsked("/users/export"))

	p.run("press the export", p.click(xlsx))

	var menu struct {
		Items    []string `json:"items"`
		Expanded string   `json:"expanded"`
		Role     string   `json:"role"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const button = document.querySelector('`+xlsx+`');
		const menu = button.parentElement.querySelector('.export-menu');

		return {
			items: [...menu.querySelectorAll('[role="menuitem"]')].filter((item) => item.offsetParent !== null).map((item) => item.textContent.trim()),
			expanded: button.getAttribute('aria-expanded'),
			role: menu.getAttribute('role'),
		};
	})())`, &menu)

	if strings.Join(menu.Items, "|") != "Everything|Current page" || menu.Expanded != "true" || menu.Role != "menu" {
		t.Errorf("pressing the export shows %+v, want a menu of Everything and Current page, said to be open", menu)
	}

	if len(p.exportsAsked("/users/export")) != before {
		t.Error("pressing the export exported before anything was chosen")
	}

	p.run("close it", chromedp.KeyEvent("\u001b"))

	if p.visible(card + " .export-menu") {
		t.Error("Escape left the menu open")
	}

	// The workbook of the page names the records on it.
	p.run("the page as a workbook", p.exportAs(xlsx, "page"))
	p.waitFor("the workbook to be asked for", func() bool { return len(p.exportsAsked("/users/export")) > before })

	asked := p.exportsAsked("/users/export")
	query := asked[len(asked)-1]

	_, ids, _ := strings.Cut(query, "ids=")
	ids, _, _ = strings.Cut(ids, "&")

	if count := len(strings.Split(ids, ",")); ids == "" || count != 10 {
		t.Errorf("the workbook of the page was asked for as %q, want the ids of the 10 accounts on it", query)
	}

	// And everything is everything: no ids at all.
	p.run("everything as a workbook", p.exportAs(xlsx, "all"))
	p.waitFor("the second workbook to be asked for", func() bool { return len(p.exportsAsked("/users/export")) > before+1 })

	asked = p.exportsAsked("/users/export")

	if last := asked[len(asked)-1]; strings.Contains(last, "ids=") {
		t.Errorf("the workbook of everything was asked for as %q, as though it were a page", last)
	}
}

// TestChoosingAnExportFromTheKeyboardGivesTheFocusBack chooses the accounts'
// export from the keyboard: the chosen item goes with the menu, and a focused
// element that goes leaves the focus on the page, where the next Tab begins
// again at the top.
func TestChoosingAnExportFromTheKeyboardGivesTheFocusBack(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const xlsx = `#view-users .card:has(input[type="file"]) [data-i18n="wb.export"]`

	p.run("open the accounts", p.openScreen("users"),
		chromedp.WaitVisible(xlsx, chromedp.ByQuery))

	if focused := p.focusAfterChoosing(xlsx, "all"); focused != xlsx {
		t.Errorf("after choosing the export from the keyboard the focus is on %q rather than on "+
			"the export", focused)
	}
}
