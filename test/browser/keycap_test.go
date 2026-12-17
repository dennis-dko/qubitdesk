//go:build browser

package browser

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// keyCap is a cap on the screen: its key, its middle, and whether it is the
// blue one, the key that works with Ctrl held.
type keyCap struct {
	Text string  `json:"text"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Left float64 `json:"left"`
	Blue bool    `json:"blue"`
	In   bool    `json:"in"`
}

// readKeyCaps reads the caps standing on the screen.
func (p *page) readKeyCaps() []keyCap {
	p.t.Helper()

	var caps []keyCap

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#key-caps .key-cap')].map((cap) => {
		const r = cap.getBoundingClientRect();
		return {
			text: cap.textContent, x: r.left + r.width / 2, y: r.top + r.height / 2, left: r.left,
			blue: cap.classList.contains('with-control'),
			in: r.left >= 0 && r.top >= 0 && r.right <= innerWidth && r.bottom <= innerHeight,
		};
	}))`, &caps)

	return caps
}

// keysOf names the keys of caps, in the order they were drawn.
func keysOf(caps []keyCap) []string {
	keys := make([]string, len(caps))

	for i, c := range caps {
		keys[i] = c.Text
	}

	return keys
}

// capOn finds the cap for a key, and whether there is one.
func capOn(caps []keyCap, key string) (keyCap, bool) {
	i := slices.IndexFunc(caps, func(c keyCap) bool { return c.Text == key })
	if i < 0 {
		return keyCap{}, false
	}

	return caps[i], true
}

// cornerOf is where a cap's middle stands on a control's top right corner.
func (p *page) cornerOf(selector string) (x, y float64) {
	p.t.Helper()

	var at struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const r = document.querySelector(%q).getBoundingClientRect();
		return { x: r.right - 6, y: r.top + 2 };
	})())`, selector), &at)

	return at.X, at.Y
}

// farEndOf is where the cap showing key stands on a field: inside the field's
// far end and level with its middle, because its corner would stand on the
// label above it.
func (p *page) farEndOf(selector, key string) (x, y float64) {
	p.t.Helper()

	var at struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const r = document.querySelector(%q).getBoundingClientRect();
		const cap = [...document.querySelectorAll('#key-caps .key-cap')].find((c) => c.textContent === %q);
		return { x: r.right - 8 - (cap?.offsetWidth ?? 0) / 2, y: r.top + r.height / 2 };
	})())`, selector, key), &at)

	return at.X, at.Y
}

// holdControl presses Ctrl and keeps it down, as somebody holding it does;
// letGoOfControl lets it go.
func holdControl() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		return input.DispatchKeyEvent(input.KeyRawDown).WithKey("Control").WithCode("ControlLeft").
			WithWindowsVirtualKeyCode(17).WithModifiers(input.ModifierCtrl).Do(ctx)
	})
}

func letGoOfControl() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		return input.DispatchKeyEvent(input.KeyUp).WithKey("Control").WithCode("ControlLeft").
			WithWindowsVirtualKeyCode(17).Do(ctx)
	})
}

// heldCaps holds Ctrl long enough for the caps, reads them and lets go.
func (p *page) heldCaps() []keyCap {
	p.t.Helper()

	p.run("hold Ctrl", holdControl(), chromedp.Sleep(600*time.Millisecond))
	caps := p.readKeyCaps()
	p.run("let go of Ctrl", letGoOfControl())

	return caps
}

// near says whether a cap stands where it was meant to, to the rounding of a
// pixel.
func near(c keyCap, x, y float64) bool {
	return math.Abs(c.X-x) < 1.5 && math.Abs(c.Y-y) < 1.5
}

// Ctrl held alone a moment puts each key on what it acts on, in a cap at its
// corner, and the caps stay once Ctrl is let go, until the next key - which does
// what it does - or press. A tap of Ctrl, and Ctrl on its way to Ctrl+C, bring
// none up. Asked for by the maintainer on 2026-12-07 with the legend, and chosen
// from pictures of the caps over the real screens.
func TestHoldingCtrlShowsTheKeysOnTheControls(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.chooseLanguage("de")
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.atRest()
	// The ticket form stands under the list; a cap stands only on what is in sight.
	p.run("the ticket form in sight", chromedp.Evaluate(
		`document.querySelector('#form-ticket').scrollIntoView({ block: 'center' }); true`, nil))
	p.run("with nothing in hand", chromedp.Evaluate(`document.activeElement?.blur(); true`, nil))

	p.run("tap Ctrl", holdControl(), letGoOfControl(), chromedp.Sleep(600*time.Millisecond))

	if caps := p.readKeyCaps(); len(caps) != 0 {
		t.Errorf("a tap of Ctrl brought up the caps %q", keysOf(caps))
	}

	p.run("copy", holdControl(), chromedp.KeyEvent("c", chromedp.KeyModifiers(input.ModifierCtrl)),
		chromedp.Sleep(600*time.Millisecond))
	copying := p.readKeyCaps()
	p.run("let go of Ctrl", letGoOfControl())

	if len(copying) != 0 {
		t.Errorf("Ctrl on its way to Ctrl+C brought up the caps %q", keysOf(copying))
	}

	var places []string

	p.evalJSON(`JSON.stringify(offeredPlaces().slice(0, 9).map((tab) => tab.dataset.view))`, &places)

	if len(places) < 2 {
		t.Fatalf("the worker has the places %q, too few to press a second", places)
	}

	held := p.heldCaps()

	for i, place := range places {
		digit := fmt.Sprint(i + 1)
		c, ok := capOn(held, digit)
		x, y := p.cornerOf(fmt.Sprintf(`#tabs .tab[data-view=%q]`, place))

		if !ok || !near(c, x, y) {
			t.Errorf("the place under %s has a cap %v at %.0f,%.0f, want one on its corner at %.0f,%.0f",
				digit, ok, c.X, c.Y, x, y)
		}
	}

	for _, key := range []string{"0", "N"} {
		if _, ok := capOn(held, key); !ok {
			t.Errorf("no cap for %s among %q", key, keysOf(held))
		}
	}

	// A heading's cap stands after its words, where its corner would cover the
	// last of them.
	var words struct {
		Right  float64 `json:"right"`
		Middle float64 `json:"middle"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const range = document.createRange();
		range.selectNodeContents(document.querySelector('#ticket-form-title'));
		const r = range.getBoundingClientRect();
		return { right: r.right, middle: r.top + r.height / 2 };
	})())`, &words)

	if n, ok := capOn(held, "N"); ok && (n.Left < words.Right || math.Abs(n.Y-words.Middle) > 1.5) {
		t.Errorf("the ticket form's heading has its cap at %.0f,%.0f, want it after its words, which end at %.0f, and level with them at %.0f",
			n.Left, n.Y, words.Right, words.Middle)
	}

	for _, c := range held {
		if !c.In || c.Blue {
			t.Errorf("the cap %q stands inside the window: %v, and is blue: %v", c.Text, c.In, c.Blue)
		}
	}

	// Let go, the caps stay for the key pressed without Ctrl, which takes them
	// away and does what it does.
	if after := p.readKeyCaps(); len(after) != len(held) {
		t.Errorf("letting go of Ctrl left the caps %q of %q", keysOf(after), keysOf(held))
	}

	// Drawn over the controls, a cap is never what a press on one of them lands on.
	var inTheWay []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#key-caps .key-cap')].filter((cap) => {
		const r = cap.getBoundingClientRect();
		return document.querySelector('#key-caps').contains(document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2));
	}).map((cap) => cap.textContent))`, &inTheWay)

	if len(inTheWay) != 0 {
		t.Errorf("the caps %q stand in the way of a press on what is under them", inTheWay)
	}

	// A place other than the one on screen, so that the key is seen to move.
	digit, place := "1", places[0]
	if place == "tickets" {
		digit, place = "2", places[1]
	}

	p.run("press "+digit, chromedp.KeyEvent(digit))

	if caps, view := p.readKeyCaps(), p.shownView(); len(caps) != 0 || view != place {
		t.Errorf("%s left the caps %q and the screen %q, want them gone and the place %q",
			digit, keysOf(caps), view, place)
	}

	// In a field the keys of a single character are typed, and the one cap is the
	// blue one on the button Ctrl+S presses.
	p.run("back to the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.atRest()
	p.run("into the title", chromedp.Evaluate(`(() => {
		document.querySelector('#form-ticket').scrollIntoView({ block: 'center' });
		document.querySelector('#form-ticket input[name="title"]').focus({ preventScroll: true });
		return true;
	})()`, nil))

	typing := p.heldCaps()
	x, y := p.cornerOf("#ticket-submit")

	if len(typing) != 1 || !typing[0].Blue || typing[0].Text != "Strg+S" || !near(typing[0], x, y) {
		t.Errorf("in a field the caps are %+v, want the one blue Strg+S on the ticket form's button at %.0f,%.0f",
			typing, x, y)
	}

	p.run("a press beside it", chromedp.MouseClickXY(4, 450))

	if caps := p.readKeyCaps(); len(caps) != 0 {
		t.Errorf("a press left the caps %q", keysOf(caps))
	}
}

// Under a window the keys of a single character act on nothing, and the caps
// say what does: Escape on the window's corner, and Ctrl+S on the button that
// saves its form. With those keys switched off at the legend, the two are all
// there ever is.
func TestHoldingCtrlOverAWindowShowsWhatClosesAndSavesIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.showView("users")
	p.run("start a new account", p.startCreating("user"))
	p.waitShown("#form-user")
	p.run("into its name", chromedp.Focus(`#form-user input[name="name"]`, chromedp.ByQuery))

	over := p.heldCaps()
	escape, closes := capOn(over, "Esc")
	save, saves := capOn(over, "Strg+S")
	ex, ey := p.cornerOf(".form-overlay .form-popup")
	sx, sy := p.cornerOf("#user-submit")

	if len(over) != 2 || !closes || !saves || !near(escape, ex, ey) || !near(save, sx, sy) || !save.Blue || escape.Blue {
		t.Errorf("over the window the caps are %+v, want Esc on its corner at %.0f,%.0f and a blue Strg+S on its Save at %.0f,%.0f",
			over, ex, ey, sx, sy)
	}

	p.run("close it", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#form-user")

	// Switched off, a screen with nothing in hand shows nothing at all.
	p.pressOnThePage("?")
	p.waitShown("#shortcuts-card")
	p.run("switch them off", p.click(`#shortcuts-card label.switch:has([name="singleKeys"])`))
	p.run("save", p.click("#shortcuts-card button[type=submit]"))
	p.waitEvaluates("the keys to be off", `String(singleKeysOn())`, "false")
	p.showView("users")
	p.run("with nothing in hand", chromedp.Evaluate(`document.activeElement?.blur(); true`, nil))

	if off := p.heldCaps(); len(off) != 0 {
		t.Errorf("with the keys of a single character switched off the caps are %q, want none", keysOf(off))
	}

	p.run("start another", p.startCreating("user"))
	p.waitShown("#form-user")
	p.run("into its name", chromedp.Focus(`#form-user input[name="name"]`, chromedp.ByQuery))

	if got := keysOf(p.heldCaps()); !slices.Equal(got, []string{"Strg+S", "Esc"}) {
		t.Errorf("switched off, over the window the caps are %q, want Strg+S and Esc", got)
	}

	p.run("close it", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#form-user")

	// A window Escape does not close - a restart being waited out - has no cap
	// for it.
	p.run("wait out a restart", chromedp.Evaluate(`document.querySelector('#restart-overlay').hidden = false; true`, nil))

	if waiting := p.heldCaps(); len(waiting) != 0 {
		t.Errorf("over a restart being waited out the caps are %q, want none", keysOf(waiting))
	}
}

// The keys can stand on the controls always, for whoever switches that on at
// the legend: kept for the account in this browser, following the screen as it
// changes and staying through a press, and never on a screen worked with a
// finger, which has no keys to press.
func TestTheKeysCanStandOnTheControlsAlways(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	p.pressOnThePage("?")
	p.waitShown("#shortcuts-card")

	if caps := p.readKeyCaps(); len(caps) != 0 {
		t.Fatalf("caps stand on the controls before anybody asked for them: %q", keysOf(caps))
	}

	shown := func(keys ...string) func() bool {
		return func() bool {
			caps := p.readKeyCaps()

			for _, key := range keys {
				if _, ok := capOn(caps, key); !ok {
					return false
				}
			}

			return true
		}
	}

	p.run("always", p.click(`#shortcuts-card label.switch:has([name="keyCapsAlways"])`))
	p.run("save", p.click("#shortcuts-card button[type=submit]"))
	p.waitFor("the caps to come up", shown("0", "1"))

	p.run("a press beside the card", chromedp.MouseClickXY(4, 450))

	if !shown("0", "1")() {
		t.Error("a press took away the caps shown always")
	}

	const search = `#form-ticket-filter input[name="q"]`

	// From the top: the time recording this was cloned from passed through a
	// screen shorter than the window on its way, which took the page back up,
	// and the legend is far enough down My account to leave the search above
	// the window otherwise.
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets'); window.scrollTo(0, 0); true`, nil))
	p.waitFor("the search's key", shown("/"))

	onTheSearch := func() bool {
		c, ok := capOn(p.readKeyCaps(), "/")
		x, y := p.farEndOf(search, "/")

		return ok && near(c, x, y)
	}

	// A banner coming up pushes the screen down with no scroll, no resize and no
	// focus moving, and the caps follow what they stand on. From the top, where
	// the browser keeps nothing in place by scrolling, and with the pointer beside
	// the cards: a field sliding under it takes its border in a transition, whose
	// end draws the caps again whether or not the banner did.
	p.run("from the top", chromedp.MouseEvent(input.MouseMoved, 1240, 880),
		chromedp.Evaluate(`window.scrollTo(0, 0), true`, nil))
	p.waitFor("the search's cap on its corner", onTheSearch)
	p.run("a banner comes up", chromedp.Evaluate(`(() => {
		const banner = document.createElement('div');
		banner.className = 'banner';
		banner.id = 'pushing-down';
		banner.textContent = 'A state worth knowing';
		document.querySelector('#standing-notices').append(banner);
		return true;
	})()`, nil))
	p.waitFor("the search's cap to follow it down", onTheSearch)
	p.run("the banner goes", chromedp.Evaluate(`document.querySelector('#pushing-down').remove(), true`, nil))

	// A control scrolled under the bar can be seen by nobody, and has no cap.
	p.run("a lower window", chromedp.EmulateViewport(1280, 600))
	p.waitFor("the search's key", shown("/"))

	var under bool

	p.run("scroll the search under the bar", chromedp.Evaluate(`(() => {
		const button = document.querySelector('`+search+`');
		const bar = document.querySelector('.topbar').getBoundingClientRect();
		const r = button.getBoundingClientRect();
		window.scrollBy(0, r.top + r.height / 2 - bar.bottom / 2);
		const now = button.getBoundingClientRect();
		const hit = document.elementFromPoint(now.left + now.width / 2, now.top + now.height / 2);
		return now.top + now.height / 2 > 0 && !(hit === button || button.contains(hit));
	})()`, &under))

	if !under {
		t.Fatal("the search field could not be scrolled under the bar, so this case cannot see its cap go")
	}

	p.waitFor("the search's key to go under the bar", func() bool {
		_, ok := capOn(p.readKeyCaps(), "/")
		return !ok
	})

	p.run("back to a laptop's height", chromedp.EmulateViewport(1280, 900))

	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settled()
	p.waitFor("the caps after a reload", shown("0", "1"))

	var finger bool

	// Asked of an object of its own: in Chromium, reading FINGER_ONLY's matches
	// between the change and its event takes the event away, and the page with it.
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`matchMedia('(hover: none) and (pointer: coarse)').matches`, &finger))

	if !finger {
		t.Fatal("the telephone emulated here is not worked with a finger, so this case cannot see the caps go")
	}

	p.waitFor("the caps to go on a telephone", func() bool { return len(p.readKeyCaps()) == 0 })
}
