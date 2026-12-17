//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// Tab stays in the window on top, both ways round.
//
// Every window says it is modal - aria-modal on its card - and the page under it
// stayed in reach of the keyboard all the same: Tab from a window's last control
// walked on into the page behind the dimming, to controls nobody could see, and
// Enter pressed whatever it had found there. Found in the setup wizard, whose
// last button handed the focus to the Settings tab behind it, and true of every
// window, because none of them held the focus. One window for each way one is
// made: a form opened over its list, a question confirmDialog asks, and a
// window written in the markup.
func TestTabStaysInTheWindowOnTop(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// Two roles of the installation's own, because a role is the record here
	// that is corrected in a window over its list and deleted after a question;
	// the shipped three are only looked at, and an account with nothing to keep
	// is deleted without one.
	for _, name := range []string{"Attic", "Cellar"} {
		if status := p.askThePage("POST", "/roles",
			fmt.Sprintf(`JSON.stringify({ name: %q, description: 'Reads the tickets', permissions: ['tickets:read'] })`, name)); status != "201" {
			t.Fatalf("creating %s answered %s", name, status)
		}
	}

	p.run("open the roles", p.click(`.tab[data-view="roles"]`), chromedp.Evaluate(`refreshAll()`, nil))
	p.waitForText("#table-roles tbody", "Attic")
	p.waitForText("#table-roles tbody", "Cellar")

	// walk presses the key more often than the window has places to stop, and
	// fails on the first press that took the focus out of it.
	walk := func(window, what string, back bool) {
		t.Helper()

		var stops int

		p.evalJSON(fmt.Sprintf(`String([...document.querySelector(%q)
			.querySelectorAll('a[href], button, input, select, textarea, [tabindex]')]
			.filter((e) => !e.disabled && e.tabIndex >= 0 && e.getClientRects().length > 0).length)`,
			window), &stops)

		if stops == 0 {
			t.Fatalf("%s has no place to stop, so there is nothing to walk round", what)
		}

		press := chromedp.KeyEvent(kb.Tab)
		way := "Tab"

		if back {
			press = chromedp.KeyEvent(kb.Tab, chromedp.KeyModifiers(input.ModifierShift))
			way = "Shift+Tab"
		}

		for i := 1; i <= stops+2; i++ {
			var outside string

			p.run(fmt.Sprintf("press %s in %s", way, what), press, chromedp.Evaluate(fmt.Sprintf(`(() => {
				const at = document.activeElement;
				if (document.querySelector(%q).contains(at)) return '';

				return at === document.body ? 'the page itself'
					: at.tagName.toLowerCase() + (at.id ? '#' + at.id : '') + ' "' + (at.textContent || '').trim().slice(0, 30) + '"';
			})()`, window), &outside))

			if outside != "" {
				t.Errorf("%s: press %d of %s walked out of the window to %s", what, i, way, outside)

				return
			}
		}
	}

	p.run("correct a role", p.click(`#table-roles tbody [data-action="edit"]`),
		chromedp.WaitVisible(".form-overlay", chromedp.ByQuery))
	walk(".form-overlay", "the correction of a role", false)
	walk(".form-overlay", "the correction of a role", true)
	p.run("give it up", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".form-overlay")

	p.run("ask to delete a role", p.click(`#table-roles tbody [data-action="delete"]`),
		chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery))
	walk(".confirm-overlay", "the question before a deletion", false)
	walk(".confirm-overlay", "the question before a deletion", true)
	p.run("keep the role", chromedp.KeyEvent(kb.Escape))
	p.waitGone(".confirm-overlay")

	p.run("make a token", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#form-token", chromedp.ByID),
		chromedp.SendKeys(`#form-token input[name="name"]`, "Phone", chromedp.ByQuery),
		p.click(`#form-token button[type="submit"]`),
		chromedp.WaitVisible("#token-secret", chromedp.ByID))
	walk("#token-secret", "the window showing a new token", false)
	walk("#token-secret", "the window showing a new token", true)
}
