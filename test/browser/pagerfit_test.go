//go:build browser

package browser

import (
	"fmt"
	"math"
	"testing"

	"github.com/chromedp/chromedp"
)

// pagerReading is where a pager's steps and its page stand against the pager's
// own box, once the page has drawn at its width.
type pagerReading struct {
	Left  float64     `json:"left"`
	Right float64     `json:"right"`
	Parts []pagerPart `json:"parts"`
}

// pagerPart is one step between pages, or the page standing between them.
type pagerPart struct {
	Name   string  `json:"name"`
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Middle float64 `json:"middle"`
}

// readPager measures the pager a selector names once the window is as wide as
// it was asked to be, and two frames later, so that what fits the pager has had
// its turn: an emulated width arrives in a frame of its own, not with the call
// that asked for it.
func (p *page) readPager(nav string, width int64) pagerReading {
	p.t.Helper()

	var reading pagerReading

	p.awaitJSON(`(async () => {
		const frame = () => new Promise((drawn) => requestAnimationFrame(drawn));
		for (let waited = 0; innerWidth !== `+fmt.Sprint(width)+` && waited < 120; waited++) await frame();
		await frame();
		await frame();
		const nav = document.querySelector('`+nav+`');
		const box = nav.getBoundingClientRect();
		const parts = [...nav.querySelectorAll('[data-page], .pager-page')].map((part) => {
			const r = part.getBoundingClientRect();
			return { name: part.dataset.page ?? 'page', left: r.left, right: r.right, middle: (r.top + r.bottom) / 2 };
		});
		return { left: box.left, right: box.right, parts };
	})()`, &reading)

	if len(reading.Parts) != 5 {
		p.t.Fatalf("the pager has %d steps and pages, want the four steps and the page", len(reading.Parts))
	}

	return reading
}

// part is the step or page of a reading by its name.
func (r pagerReading) part(name string) pagerPart {
	for _, part := range r.Parts {
		if part.Name == name {
			return part
		}
	}

	return pagerPart{}
}

// Every step between a table's pages stands inside the pager however narrow
// the screen is, and where the steps fit on one line they stay the row they
// were.
//
// The four steps and the page between them are one row at the pager's right,
// and where that row was wider than the pager it ran out past the pager's left
// edge: at 320 pixels the first step stood half off the screen in either
// language, and at 360 it reached over the card's edge. Nothing scrolls
// sideways when that happens - the row runs out to the left, where nothing
// scrolls - so TestNothingIsWiderThanTheScreen cannot see it, and the step is
// simply out of reach. Only a table long enough for a second page shows the
// steps at all, which is why a look as an account with a handful of rows never
// met it.
func TestEveryPageStepStandsInsideThePager(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	const nav = `.card:has(#table-organisation) .pager`

	p.run("open the customers", p.click(`.tab[data-view="customers"]`),
		chromedp.WaitVisible("#table-organisation", chromedp.ByID))

	var made int

	p.awaitJSON(`(async () => {
		for (let i = 1; i <= 30; i++) {
			await api('/organisations', { method: 'POST', body: JSON.stringify({ name: 'Organisation ' + String(i).padStart(2, '0') }) });
		}
		await loadCustomers();
		return document.querySelectorAll('#table-organisation tbody tr').length;
	})()`, &made)

	p.waitShown(nav + ` .pager-buttons`)

	for _, language := range []string{"en", "de"} {
		p.run("a laptop", chromedp.EmulateViewport(1280, 900))
		p.chooseLanguage(language)
		p.run("open the customers", p.click(`.tab[data-view="customers"]`),
			chromedp.WaitVisible(nav+` .pager-buttons`, chromedp.ByQuery))

		// Where the row fits, it is the row it always was: the page between the
		// steps back and the steps on, all on one line.
		wide := p.readPager(nav, 1280)
		previous, page, next := wide.part("previous"), wide.part("page"), wide.part("next")

		for _, part := range wide.Parts {
			if math.Abs(part.Middle-page.Middle) > 1 {
				t.Errorf("in %s on a laptop, %s stands on another line than the page", language, part.Name)
			}
		}

		if previous.Right > page.Left || page.Right > next.Left {
			t.Errorf("in %s on a laptop, the page no longer stands between the steps back and on: "+
				"previous ends at %.0f, the page runs %.0f..%.0f, next starts at %.0f",
				language, previous.Right, page.Left, page.Right, next.Left)
		}

		for _, width := range []int64{390, 360, 320} {
			p.run(fmt.Sprintf("a telephone %d pixels wide", width),
				chromedp.EmulateViewport(width, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

			for _, fault := range p.readPager(nav, width).faults() {
				t.Errorf("in %s at %d pixels, %s", language, width, fault)
			}
		}
	}

	// And when the words change while the screen does not. At 384 pixels the
	// steps and the English page fit on one line and the German page does not.
	// Narrowed to it in English, the pager is one row; switched to German there,
	// nothing changes size but the page's own words, so nothing but drawing the
	// pager can notice - in this machine's faces, at least: where the English
	// page does not fit either, the row is already two lines and this asks no
	// more than the widths above did.
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.chooseLanguage("en")
	p.run("a telephone 384 pixels wide",
		chromedp.EmulateViewport(384, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))

	for _, fault := range p.readPager(nav, 384).faults() {
		t.Errorf("in en at 384 pixels, %s", fault)
	}

	p.chooseLanguage("de")

	for _, fault := range p.readPager(nav, 384).faults() {
		t.Errorf("switched to de at 384 pixels, %s", fault)
	}
}

// faults says which steps or page stand outside the pager, and whether the
// four steps have come apart.
func (r pagerReading) faults() []string {
	var found []string

	for _, part := range r.Parts {
		if part.Left < r.Left-0.5 || part.Right > r.Right+0.5 {
			found = append(found, fmt.Sprintf("%s stands at %.0f..%.0f, outside the pager's %.0f..%.0f",
				part.Name, part.Left, part.Right, r.Left, r.Right))
		}
	}

	first := r.part("first")

	for _, step := range []string{"previous", "next", "last"} {
		if math.Abs(r.part(step).Middle-first.Middle) > 1 {
			found = append(found, "the steps are split over two lines")

			break
		}
	}

	return found
}
