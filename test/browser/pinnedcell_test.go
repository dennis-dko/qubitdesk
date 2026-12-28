//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// Going through a table that scrolls both ways from the keyboard, forth and back, what
// has the focus stands clear of the headings and of the rows' actions, which stay where
// they are and lie over whatever passes beneath them. The browser brings it no further
// than to the edge of the box, which is where they are: the heading of the list's last
// column had the focus and was not to be seen.
func TestWhatHasTheFocusInATableStandsClearOfItsPinnedCells(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 16; i++) await send('/tickets', { title: 'Ticket ' + i, queueId: desk.id, body: 'It broke.' });`)
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForRows("#table-tickets tbody tr", 16)
	p.waitEvaluates("whether the list is wider than its box",
		`String(document.querySelector('#table-tickets').classList.contains('claiming'))`, "true")

	// What each press of the key ends on is looked at once the page has done with it. The
	// rows are begun with the box at its start: at its end it could not scroll any further.
	p.run("begin with the list's first heading", chromedp.Evaluate(`(() => {
		const table = document.querySelector('#table-tickets');
		const box = table.closest('.table-wrap');
		const at = (node) => node.getBoundingClientRect();
		let aside = 0, inRows = false;

		window.seen = { Focused: 0, Drifted: 0, Covered: [] };
		document.addEventListener('focusin', ({ target }) => {
			if (!table.contains(target)) return;

			seen.Focused += 1;
			if (!inRows && target.closest('tbody')) [inRows, box.scrollLeft] = [true, 0];
			else if (target.closest('.actions') && box.scrollLeft !== aside) seen.Drifted += 1;
			aside = box.scrollLeft;

			const under = target.closest('thead') ? 0 : at(table.tHead.rows[0].cells[0]).bottom - at(target).top;
			const beside = target.closest('.actions') ? 0 : at(target).right - at(table.tHead.querySelector('.actions')).left;
			const by = Math.max(under, beside);

			// A box scrolls by whole pixels, so what stands at its end may lie a part of
			// one under the cells pinned there.
			if (by >= 1) seen.Covered.push((target.textContent.trim() || target.getAttribute('aria-label')) + ' by ' + by.toFixed(1) + 'px');
		});
		table.querySelector('button').focus();
	})()`, nil))

	const presses = 42

	for range presses {
		p.run("on", chromedp.KeyEvent(kb.Tab))
	}

	for range presses {
		p.run("back", chromedp.KeyEvent(kb.Tab, chromedp.KeyModifiers(input.ModifierShift)))
	}

	var seen struct {
		Focused, Drifted int
		Covered          []string
	}

	p.evalJSON(`JSON.stringify(seen)`, &seen)

	if len(seen.Covered) > 0 || seen.Focused <= 2*presses {
		t.Errorf("%d of %d controls of the list lie under its pinned cells with the focus on them: %q",
			len(seen.Covered), seen.Focused, seen.Covered)
	}

	if seen.Drifted > 0 {
		t.Errorf("the list scrolled sideways for %d controls that never leave their place", seen.Drifted)
	}

	p.run("the heading at the list's end", p.click(`#table-tickets th[data-sort="age"] .sort-toggle`))
	p.waitEvaluates("what the list is sorted by",
		`document.querySelector('#table-tickets th[aria-sort="ascending"]')?.dataset.sort ?? ''`, "age")

	p.saveShot(t, "pinnedcell.png")
}
