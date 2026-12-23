//go:build browser

package browser

import (
	"fmt"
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

	if want := []string{"Start", "Tickets", "Overview", "FAQ", "More"}; !slices.Equal(dock.Labels, want) {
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

// Every place in the dock is written within its own room, and the marks above
// the words stand on one line. A place has a fifth of a telephone's width, and a
// word longer than that ran into its neighbours - the German "Wissensdatenbank"
// across "Übersicht" and "Mehr" - while a name of two words took two lines and
// lifted its mark above the others'. No English word is broken to get there:
// those that fit nowhere else are German, and German is hyphenated.
func TestTheDockWritesEveryPlaceInItsOwnRoom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, language := range []string{"en", "de"} {
		p.chooseLanguage(language)

		for _, width := range []int64{320, 360, 412} {
			p.run(fmt.Sprintf("a telephone %dpx wide", width),
				chromedp.EmulateViewport(width, 780, chromedp.EmulateMobile, chromedp.EmulateTouch),
				chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

			var dock struct {
				Spilled []string  `json:"spilled"`
				Broken  []string  `json:"broken"`
				Marks   []float64 `json:"marks"`
			}

			p.evalJSON(`JSON.stringify((() => {
				const places = [...document.querySelectorAll('#dock .dock-item')]
					.filter((place) => place.getBoundingClientRect().width > 0);
				const spilled = [];
				const broken = [];

				for (const place of places) {
					const room = place.getBoundingClientRect();

					for (const node of place.childNodes) {
						if (node.nodeType !== Node.TEXT_NODE || !node.textContent.trim()) continue;

						const words = document.createRange();
						words.selectNodeContents(node);

						for (const line of words.getClientRects()) {
							if (line.left < room.left - 0.5 || line.right > room.right + 0.5 || line.bottom > room.bottom + 0.5) {
								spilled.push(node.textContent.trim() + ': ' + Math.round(line.left) + '-' + Math.round(line.right)
									+ ' in ' + Math.round(room.left) + '-' + Math.round(room.right));
							}
						}

						for (const word of node.textContent.matchAll(/\S+/g)) {
							const one = document.createRange();
							one.setStart(node, word.index);
							one.setEnd(node, word.index + word[0].length);

							if (one.getClientRects().length > 1) broken.push(word[0]);
						}
					}
				}

				const marks = places.map((place) => place.querySelector('.dock-icon'))
					.filter((mark) => mark && mark.getBoundingClientRect().height > 0)
					.map((mark) => mark.getBoundingClientRect().top);

				return { spilled, broken, marks };
			})())`, &dock)

			if len(dock.Spilled) > 0 {
				t.Errorf("in %s at %dpx a place's words run past its room: %v", language, width, dock.Spilled)
			}

			if language == "en" && len(dock.Broken) > 0 {
				t.Errorf("in English at %dpx the dock breaks the words %v", width, dock.Broken)
			}

			if len(dock.Marks) > 0 && slices.Max(dock.Marks)-slices.Min(dock.Marks) > 1 {
				t.Errorf("in %s at %dpx the marks stand at %v, not on one line", language, width, dock.Marks)
			}
		}
	}
}

// TestWhatThePageScrollsToIsClearOfTheDock holds what comes into view by itself -
// the control a keyboard reaches next, a card that is asked for - to where it can
// be seen. A browser scrolls no further than until something is inside the
// window, and on a telephone the window's foot is under the dock.
func TestWhatThePageScrollsToIsClearOfTheDock(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("My account on a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`switchView('settings')`, nil))
	p.showTabOf("#language-picker")
	p.settled()

	var reading struct{ Behind, Left []string }

	// The focus goes to every control the page can put behind the dock.
	p.evalJSON(`JSON.stringify((() => {
		const dock = document.querySelector('#dock').getBoundingClientRect();
		const covered = (control) => control.getBoundingClientRect().bottom > dock.top;
		const Behind = [], Left = [];
		for (const control of document.querySelectorAll('#view-settings :is(button, select, input:not([type="hidden"]))')) {
			if (!control.checkVisibility() || control.disabled) continue;
			window.scrollBy(0, control.getBoundingClientRect().bottom - innerHeight + 4);
			if (!covered(control)) continue;
			const name = control.name || control.textContent.trim();
			control.focus();
			Behind.push(name);
			if (covered(control)) Left.push(name);
		}
		return { Behind, Left };
	})())`, &reading)

	if len(reading.Behind) < 3 {
		t.Fatalf("the page puts %q behind the dock, too few to tell anything by", reading.Behind)
	}

	if len(reading.Left) > 0 {
		t.Errorf("the focus went to %q behind the dock, and %q were left there", reading.Behind, reading.Left)
	}
}
