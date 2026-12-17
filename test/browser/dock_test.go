//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// On a telephone the places to go are a dock at the foot of the screen: the
// greeting, the places an agent uses most - the tickets, the overview and the
// knowledge base - and More, which opens every other place above it.
//
// The maintainer chose it on 2026-12-01 in the time recording this was cloned
// from, out of four drawn ways to do it, in place of the burger at the top of
// the screen: the places used most are one press away where a thumb reaches.
// More is the navigation's own toggle, so what it opens is the one list of
// places, less the ones the dock already shows. On a wide screen nothing of it
// is there.
func TestOnAPhoneTheDockHoldsThePlacesAThumbReaches(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

	var dock struct {
		Labels []string `json:"labels"`
		Gap    float64  `json:"gap"`
		Small  []string `json:"small"`
		Burger bool     `json:"burger"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const dock = document.querySelector('#dock');
		const parts = [...dock.children].filter((part) => part.getBoundingClientRect().width > 0);

		return {
			labels: parts.map((part) => part.innerText.trim().split('\n').pop()),
			gap: innerHeight - dock.getBoundingClientRect().bottom,
			small: parts.filter((part) => part.getBoundingClientRect().height < 44).map((part) => part.innerText.trim()),
			burger: document.querySelector('.topbar-row #nav-toggle') !== null,
		};
	})())`, &dock)

	if want := []string{"Start", "Tickets", "Overview", "Knowledge base", "More"}; !slices.Equal(dock.Labels, want) {
		t.Errorf("the dock holds %v, want %v", dock.Labels, want)
	}

	if dock.Gap < 0 || dock.Gap > 40 {
		t.Errorf("the dock ends %.0fpx above the foot of the screen, want it at the foot", dock.Gap)
	}

	if len(dock.Small) > 0 || dock.Burger {
		t.Errorf("too small to press: %v; a burger left in the bar: %v", dock.Small, dock.Burger)
	}

	p.run("the tickets", p.click(`.dock-item[data-view="tickets"]`))
	p.waitShown("#view-tickets")

	if p.attr(`.dock-item[data-view="tickets"]`, "aria-current") != "true" {
		t.Error("the dock does not mark the tickets as the place on screen")
	}

	// More: every other place, above the dock and under the bar.
	p.run("open More", p.click("#nav-toggle"))

	var more struct {
		Places []string `json:"places"`
		Above  bool     `json:"above"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const card = document.querySelector('#tabs').getBoundingClientRect();
		const dock = document.querySelector('#dock').getBoundingClientRect();
		const bar = document.querySelector('.topbar').getBoundingClientRect();

		return {
			places: [...document.querySelectorAll('#tabs > .tab')]
				.filter((tab) => tab.getBoundingClientRect().height > 0).map((tab) => tab.dataset.view),
			above: card.bottom <= dock.top && card.top >= bar.bottom - 1,
		};
	})())`, &more)

	// The places, apart from the account's own: those stand at the sheet's foot
	// with the account since 2026-12-03, its round in More's place.
	if want := []string{"customers", "assets", "changes"}; !slices.Equal(more.Places, want) || !more.Above {
		t.Errorf("More opens %v (between the bar and the dock: %v), want %v there", more.Places, more.Above, want)
	}

	p.run("choose the customers", p.click(`.tab[data-view="customers"]`))
	p.waitShown("#view-customers")

	if !strings.Contains(p.attr("#nav-toggle", "class"), "current") || p.attr("#nav-toggle", "aria-expanded") != "false" {
		t.Errorf("after choosing a place behind More, More reads class %q and aria-expanded %q, want it marked and closed",
			p.attr("#nav-toggle", "class"), p.attr("#nav-toggle", "aria-expanded"))
	}

	var covered bool

	p.run("the end of the screen", chromedp.Evaluate(`(() => {
		window.scrollTo(0, document.documentElement.scrollHeight);
		const foot = document.querySelector('.site-footer').getBoundingClientRect();
		return foot.bottom > document.querySelector('#dock').getBoundingClientRect().top + 1;
	})()`, &covered))

	if covered {
		t.Error("the end of the screen stays under the dock")
	}

	var steps []string

	p.run("read the tour's steps", chromedp.Evaluate(`applicableTourSteps().map((step) => step.target)`, &steps))

	if !slices.Contains(steps, "#dock") || slices.Contains(steps, "#tabs") {
		t.Errorf("on a telephone the tour points at %v, want the dock and not the tabs it does not show", steps)
	}

	p.run("a laptop", chromedp.EmulateViewport(1280, 800))

	if p.visible("#dock") || !p.visible(`.tab[data-view="tickets"]`) {
		t.Error("on a wide screen the dock is shown, or the tabs are not")
	}
}
