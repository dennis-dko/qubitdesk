//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// besideTheList reads what stands in sight beside a list to be picked, each line with how many
// records it stands for, and the one picked behind a star.
func besideTheList(picks string) string {
	return strings.ReplaceAll(`[...document.querySelectorAll('PICKS .lane-pick')].filter((pick) => pick.checkVisibility()).map((pick) =>
		(pick.getAttribute('aria-current') === 'true' ? '*' : '') + pick.querySelector('.lane-name').textContent + ' ' +
			pick.querySelector('.lane-count').textContent).join(' | ')`, "PICKS", picks)
}

// pickBeside picks one of the lines beside a list.
func (p *page) pickBeside(picks, name string) {
	p.t.Helper()

	p.run("pick "+name, chromedp.Evaluate(`[...document.querySelectorAll('`+picks+` .lane-pick')]
		.find((pick) => pick.querySelector('.lane-name').textContent === `+jsString(name)+`).click()`, nil))
}

// The assets, the articles of the FAQ, the customers and the changes have the whole of a wide
// window, as the tickets do: beside what they are picked by there is all there is to know of one
// on a line, in letters as small as theirs.
func TestAListOfRecordsHasTheWholeWindow(t *testing.T) {
	t.Parallel()

	for _, list := range []struct{ place, made, holds string }{
		{"assets", theHarboursAssets, "Web server"},
		{"faq", aFiledFAQ, "Paper jams"},
		{"customers", theHarboursCustomers, "Harbour Logistics"},
		{"changes", theHarboursChanges, "Replace the core switch"},
	} {
		t.Run(list.place, func(t *testing.T) {
			t.Parallel()

			p := open(t)
			p.readyAdmin()
			p.makeThroughTheAPI(list.made)
			p.run("a wide window", chromedp.EmulateViewport(1920, 1000))
			p.run("open the list", p.openScreen(list.place))
			p.waitForText("#view-"+list.place+" tbody", list.holds)

			var at struct {
				Wide, Side, Main, Box, Table int
				Letters, Tickets             string
			}

			p.evalJSON(`JSON.stringify((() => {
				const at = (selector) => document.querySelector('#view-`+list.place+` ' + selector);
				const box = at('tbody').closest('.table-wrap');

				return { Wide: Math.round((at('.lanes') ?? at('.card')).getBoundingClientRect().width), Side: Math.ceil(at('.lane-side')?.getBoundingClientRect().right ?? 0),
					Main: Math.floor(box.closest('.card').getBoundingClientRect().left), Box: box.clientWidth, Table: box.scrollWidth,
					Letters: getComputedStyle(at('tbody td')).fontSize, Tickets: getComputedStyle(document.querySelector('#table-tickets')).fontSize };
			})())`, &at)

			if at.Wide < 1800 || at.Side > at.Main || at.Table > at.Box+1 {
				t.Errorf("in a window 1920 pixels wide the list and what it is picked by have %d of them, the latter ends at %d and the list begins at %d, "+
					"its line %d wide in a box of %d", at.Wide, at.Side, at.Main, at.Table, at.Box)
			}

			if at.Letters != at.Tickets {
				t.Errorf("a line is written in letters of %s, want %s as in the tickets' list", at.Letters, at.Tickets)
			}

			p.saveShot(t, list.place+"-list.png")
		})
	}
}
