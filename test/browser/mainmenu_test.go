//go:build browser

package browser

import (
	"fmt"
	"math"
	"strconv"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// placesReading is where the places to go stand beside the page, in the window.
type placesReading struct {
	Left   float64 `json:"left"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
	Bottom float64 `json:"bottom"`

	// Bar is where the bar ends, Page where the page beside the places begins.
	Bar  float64 `json:"bar"`
	Page float64 `json:"page"`

	// Lines and Columns are how many heights and how many left edges the places have.
	Lines   int `json:"lines"`
	Columns int `json:"columns"`
	Places  int `json:"places"`

	// Out is every place that is cut off at the menu's edge.
	Out []string `json:"out"`
}

func (p *page) readPlaces() placesReading {
	p.t.Helper()

	var read placesReading

	p.drawn()
	p.evalJSON(`JSON.stringify((() => {
		const menu = document.querySelector('#tabs').getBoundingClientRect();
		const places = [...document.querySelectorAll('#tabs > .tab')].filter((place) => place.checkVisibility());
		const boxes = places.map((place) => place.getBoundingClientRect());

		return {
			left: menu.left, right: menu.right, top: menu.top, bottom: menu.bottom,
			bar: document.querySelector('.topbar').getBoundingClientRect().bottom,
			page: document.querySelector('main').getBoundingClientRect().left,
			lines: new Set(boxes.map((box) => Math.round(box.top))).size,
			columns: new Set(boxes.map((box) => Math.round(box.left))).size,
			places: places.length,
			out: places.filter((_, i) => boxes[i].top < menu.top || boxes[i].bottom > menu.bottom)
				.map((place) => place.dataset.view),
		};
	})())`, &read)

	return read
}

// aLongPage makes the page longer than any window it is shown in, whatever is on it.
const aLongPage = `document.querySelector('main').style.minHeight = '2400px'`

// scrollThePageTo scrolls the page once what it shows has arrived, because a screen being
// opened begins at its top.
func (p *page) scrollThePageTo(y int) {
	p.t.Helper()

	p.atRest()
	p.run("scroll the page", chromedp.Evaluate(fmt.Sprintf(`window.scrollTo(0, %d)`, y), nil))
	p.waitEvaluates("where the page is scrolled to", `String(window.scrollY)`, strconv.Itoa(y))
}

// The places to go stand down the left side, one under another, from the bar to the foot
// of the window, and stay there while the page beside them is scrolled. A telephone has
// no room beside the page: they are the sheet behind More.
func TestThePlacesStandAtTheLeftOfThePage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a screen longer than the window", chromedp.Evaluate(aLongPage, nil))

	for _, size := range [][2]int64{{1600, 900}, {1280, 800}, {901, 640}} {
		where := fmt.Sprintf("%dx%d", size[0], size[1])

		p.run(where, chromedp.EmulateViewport(size[0], size[1]), chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

		for _, scrolled := range []bool{false, true} {
			if scrolled {
				p.scrollThePageTo(400)
			}

			at := p.readPlaces()

			if at.Left != 0 || math.Abs(at.Top-at.Bar) > 1 || math.Abs(at.Bottom-float64(size[1])) > 1 {
				t.Errorf("%s, scrolled %v: the places stand from %.0f at the left and from %.0f to %.0f, want them at the window's edge from the bar (%.0f) to its foot",
					where, scrolled, at.Left, at.Top, at.Bottom, at.Bar)
			}

			if at.Places < 6 || at.Lines != at.Places || at.Columns != 1 || len(at.Out) > 0 {
				t.Errorf("%s, scrolled %v: %d places on %d lines in %d columns, cut off: %v; want one under another and every one whole",
					where, scrolled, at.Places, at.Lines, at.Columns, at.Out)
			}

			if at.Page < at.Right-0.5 {
				t.Errorf("%s, scrolled %v: the page begins at %.0f, under the places, which end at %.0f", where, scrolled, at.Page, at.Right)
			}
		}
	}

	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))

	if at := p.readPlaces(); p.visible("#tabs") || at.Page != 0 {
		t.Errorf("on a telephone the places are beside the page: shown %v, the page from %.0f", p.visible("#tabs"), at.Page)
	}
}

// A window too low for the bar to stay in it is one the places scroll in: they take its
// whole height once the bar has gone with the page, and the last of them can be reached.
func TestInALowWindowThePlacesScrollByThemselves(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a telephone held sideways", chromedp.EmulateViewport(932, 300), chromedp.Evaluate(aLongPage, nil))
	p.scrollThePageTo(400)

	if at := p.readPlaces(); at.Top != 0 || at.Bottom != 300 {
		t.Errorf("the places stand from %.0f to %.0f, want the window's whole height of 300", at.Top, at.Bottom)
	}

	var foot struct {
		Bottom   float64 `json:"bottom"`
		Pressed  string  `json:"pressed"`
		Sideways float64 `json:"sideways"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const last = document.querySelector('#places-names');
		last.scrollIntoView({ block: 'nearest', behavior: 'instant' });
		const box = last.getBoundingClientRect();
		const menu = last.parentElement;

		return {
			bottom: box.bottom,
			pressed: document.elementFromPoint((box.left + box.right) / 2, (box.top + box.bottom) / 2)?.closest('button')?.id ?? '',
			sideways: getComputedStyle(menu).overflowX === 'hidden' ? 0 : menu.scrollWidth - menu.clientWidth,
		};
	})())`, &foot)

	if foot.Bottom > 300 || foot.Pressed != "places-names" {
		t.Errorf("the last thing in the menu ends at %.0f of 300 and a press on it lands on %q", foot.Bottom, foot.Pressed)
	}

	if foot.Sideways != 0 {
		t.Errorf("the menu can be scrolled %.0fpx sideways, want it to scroll up and down alone", foot.Sideways)
	}
}

// nameOfThePlace is how a place's name stands: seen, and where beside its icon.
type nameOfThePlace struct {
	Seen  bool    `json:"seen"`
	After float64 `json:"after"`
	Said  string  `json:"said"`
}

func (p *page) readPlaceName(view string) nameOfThePlace {
	p.t.Helper()

	var read nameOfThePlace

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const place = document.querySelector('#tabs > .tab[data-view=%q]');
		const name = place.querySelector('.tab-name');

		return {
			seen: getComputedStyle(name).clipPath === 'none',
			after: name.getBoundingClientRect().left - place.querySelector('.tab-icon').getBoundingClientRect().right,
			said: name.textContent,
		};
	})())`, view), &read)

	return read
}

// A place is an icon, and its name stands beside it while it is pointed at or has the
// focus: somebody who does not know the icon yet reads it, and nobody else gives up any
// of the page for it.
func TestAPlaceSaysItsNameAsItIsPointedAt(t *testing.T) {
	t.Parallel()

	// In the window the browser came with, because a size set on it takes the mouse away again.
	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyAdmin()

	if at := p.readPlaceName("assets"); at.Seen || at.Said != "Assets" {
		t.Errorf("a place nobody points at reads %q, seen %v; want its name there and not seen", at.Said, at.Seen)
	}

	x, y := p.cornerOf(`#tabs > .tab[data-view="assets"]`)

	p.run("point at a place", input.DispatchMouseEvent(input.MouseMoved, x-20, y+20))
	p.waitEvaluates("the name of the place pointed at",
		`getComputedStyle(document.querySelector('#tabs > .tab[data-view="assets"] .tab-name')).clipPath`, "none")

	if at := p.readPlaceName("assets"); at.After < 10 {
		t.Errorf("the name of the place pointed at begins %.0fpx after its icon, want it beside it", at.After)
	}

	p.run("point elsewhere", input.DispatchMouseEvent(input.MouseMoved, 900, 500))
	p.waitEvaluates("the name gone again",
		`String(getComputedStyle(document.querySelector('#tabs > .tab[data-view="assets"] .tab-name')).clipPath !== 'none')`, "true")

	// From the keyboard, which points at nothing.
	p.run("to the place before it", chromedp.Focus(`#tabs > .tab[data-view="tickets"]`, chromedp.ByQuery), chromedp.KeyEvent(kb.Tab))

	if at := p.readPlaceName("assets"); !at.Seen || at.After < 10 {
		t.Errorf("the place with the focus: name seen %v, %.0fpx after its icon; want it beside it", at.Seen, at.After)
	}

	if at := p.readPlaceName("tickets"); at.Seen {
		t.Error("the name of the place the focus left still stands there")
	}
}

// Whoever would rather read the places than know their icons has the names beside them for
// good: at a press, for that account in this browser alone, and in its language.
func TestTheNamesOfThePlacesAreShownForWhoeverAsksForThem(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, "names@example.com", "a-long-enough-password", "Superuser")
	p.run("a laptop", chromedp.EmulateViewport(1280, 800))

	narrow := p.readPlaces()

	p.run("show the names", p.click("#places-names"))

	named := func(what, hide string) {
		t.Helper()

		at := p.readPlaces()

		if at.Right < narrow.Right+40 || at.Page < at.Right-0.5 || at.Columns != 1 || at.Lines != at.Places {
			t.Errorf("%s: the menu is %.0fpx wide (%.0f without names), the page begins at %.0f, %d places on %d lines",
				what, at.Right, narrow.Right, at.Page, at.Places, at.Lines)
		}

		for _, view := range []string{"overview", "tickets", "customers", "changes"} {
			if name := p.readPlaceName(view); !name.Seen || name.After < 6 || name.After > 20 {
				t.Errorf("%s: the name of %s is seen %v, %.0fpx after its icon; want every name beside its icon", what, view, name.Seen, name.After)
			}
		}

		if said := p.text("#places-names"); said != hide {
			t.Errorf("%s: the button under the places says %q, want %q", what, said, hide)
		}
	}

	named("at the press", "Hide the names")

	p.reload()
	named("after a reload", "Hide the names")

	p.chooseLanguage("de")
	named("in German", "Namen ausblenden")
	p.saveShot(t, "mainmenu.png")

	// Another account at the same browser has not asked for them.
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("names@example.com", "a-long-enough-password")
	p.waitGone("#login-screen")
	p.settleWelcome()

	if at := p.readPlaces(); at.Right != narrow.Right || p.readPlaceName("tickets").Seen {
		t.Errorf("another account finds the menu %.0fpx wide with its names, want the %.0fpx of the icons alone", at.Right, narrow.Right)
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(harness.AdminEmail, adminPassword)
	p.waitGone("#login-screen")
	p.settled()

	named("signed in again", "Namen ausblenden")

	p.run("hide the names", p.click("#places-names"))

	if at := p.readPlaces(); at.Right != narrow.Right {
		t.Errorf("with the names hidden again the menu is %.0fpx wide, want %.0f", at.Right, narrow.Right)
	}
}
