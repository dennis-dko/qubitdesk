//go:build browser

package browser

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// TestTheTilesAreArrangedOnlyWhileTheDashboardIsBeingCustomized walks the
// greeting's tiles through the way they are arranged now: nothing to arrange
// them with until "Customize dashboard" is pressed, that link itself only where
// the pointer or the keyboard is - and always on a touch screen, which has no
// pointer resting anywhere - and what a put-away said kept for a screen reader
// rather than written under the tiles.
//
// Every tile carried its handle and its cross all the time, with a paragraph on
// how to use them under the tiles, on a screen somebody opens to read figures.
func TestTheTilesAreArrangedOnlyWhileTheDashboardIsBeingCustomized(t *testing.T) {
	t.Parallel()

	// With a mouse, whatever the machine: on Linux without a display the browser
	// reports none, and the link is then drawn as on a touch screen.
	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyAdmin()

	p.run("open the greeting", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.waitShown("#glance-backup")

	for _, arranging := range []string{"#tile-grip-version", "#tile-hide-version", "#dashboard-foot"} {
		if p.visible(arranging) {
			t.Errorf("%s is on screen before anybody asked to customize the dashboard", arranging)
		}
	}

	p.pointAt("#site-footer")
	p.waitForOpacity("#dashboard-edit", "0")

	p.pointAt("#dashboard")
	p.waitForOpacity("#dashboard-edit", "1")

	p.run("customize the dashboard", p.click("#dashboard-edit"))

	for _, arranging := range []string{"#tile-grip-version", "#tile-hide-version", "#dashboard-foot"} {
		if !p.visible(arranging) {
			t.Errorf("%s is not on screen while the dashboard is being customized", arranging)
		}
	}

	var done string

	p.run("read what it says now", chromedp.Evaluate(`t('dashboard.done', 'Done')`, &done))

	if got := p.text("#dashboard-edit"); got != done {
		t.Errorf("while customizing, the link says %q, want %q", got, done)
	}

	p.run("put the changes away", p.click("#tile-hide-changes"))

	var said struct {
		Text   string  `json:"text"`
		Width  float64 `json:"width"`
		Height float64 `json:"height"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const said = document.querySelector('#dashboard-said');
		const box = said.getBoundingClientRect();
		return { text: said.textContent, width: box.width, height: box.height };
	})())`, &said)

	if said.Text == "" {
		t.Error("putting a tile away is said to nobody: the status line is empty")
	}

	if said.Width > 1 || said.Height > 1 {
		t.Errorf("what putting a tile away did is written on screen (%.0fx%.0f): the tile marked is "+
			"what a reader sees, and the sentence is for a screen reader", said.Width, said.Height)
	}

	p.run("finish customizing", p.click("#dashboard-edit"))

	for _, arranging := range []string{"#tile-grip-version", "#tile-hide-version", "#dashboard-foot", "#glance-changes"} {
		if p.visible(arranging) {
			t.Errorf("%s is still on screen once customizing is done", arranging)
		}
	}

	// The keyboard reaches it where the pointer is not.
	p.pointAt("#site-footer")
	p.waitForOpacity("#dashboard-edit", "0")
	p.run("reach it from the keyboard", chromedp.KeyEvent(kb.Tab),
		chromedp.Evaluate(`document.querySelector('#dashboard-edit').focus()`, nil))
	p.waitForOpacity("#dashboard-edit", "1")

	// A touch screen has no pointer resting on the tiles.
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`document.activeElement.blur()`, nil))

	var touch bool

	p.run("is it a touch screen", chromedp.Evaluate(`matchMedia('(hover: none)').matches`, &touch))

	if !touch {
		t.Fatal("the telephone is not told it has no pointer to hover with, so this proves nothing")
	}

	p.waitForOpacity("#dashboard-edit", "1")
}

// pointAt moves the mouse to the middle of what selector names.
func (p *page) pointAt(selector string) {
	p.t.Helper()

	var at struct {
		X float64 `json:"x"`
		Y float64 `json:"y"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const element = document.querySelector(%q);
		element.scrollIntoView({ block: 'center' });
		const r = element.getBoundingClientRect();
		return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
	})())`, selector), &at)

	p.run("point at "+selector, chromedp.MouseEvent(input.MouseMoved, at.X, at.Y))
}

// waitForOpacity waits until what selector names is drawn at the opacity given,
// past any transition on the way there.
func (p *page) waitForOpacity(selector, want string) {
	p.t.Helper()

	var got string

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		p.run("read the opacity of "+selector, chromedp.Evaluate(
			fmt.Sprintf(`getComputedStyle(document.querySelector(%q)).opacity`, selector), &got))

		if got == want {
			return
		}
	}

	p.t.Errorf("%s is drawn at opacity %s, want %s", selector, got, want)
}

// With a mouse a tile is dragged by its face, not only by its handle, and a
// copy of it is carried under the pointer meanwhile.
//
// Asked for by the maintainer on 2026-12-02: the tiles were to be moved freely
// by drag and drop, where only a handle of six dots took hold of one, and
// nothing moved with the pointer but the order. The handle stays for the
// keyboard and for a finger, whose drag on a tile's face scrolls the page.
func TestATileIsDraggedByItsFaceWithAMouse(t *testing.T) {
	t.Parallel()

	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyAdmin()

	p.run("open the greeting", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.waitShown("#glance-changes")
	p.atRest()
	p.run("customize the dashboard", p.click("#dashboard-edit"))

	order := func() []string {
		var names []string

		p.run("read the order", chromedp.Evaluate(`[...document.querySelectorAll('#dashboard > .tile')]
			.filter((tile) => tile.getBoundingClientRect().height > 0).map((tile) => tile.dataset.tile)`, &names))

		return names
	}

	// The copy carried under the pointer is a clone of the tile, and whatever the
	// script set on it as a style a policy refusing inline styles would refuse on
	// the copy. Listened for rather than assumed.
	p.run("listen for refusals", chromedp.Evaluate(`window.refused = [];
		document.addEventListener('securitypolicyviolation', (event) => refused.push(event.violatedDirective));`, nil))

	var way struct {
		FromX float64 `json:"fromX"`
		FromY float64 `json:"fromY"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const from = document.querySelector('#glance-version-title').getBoundingClientRect();
		const to = document.querySelector('#glance-changes').getBoundingClientRect();
		return { fromX: from.left + from.width / 2, fromY: from.top + from.height / 2,
			x: to.left + to.width / 2, y: to.top + to.height / 2 };
	})())`, &way)

	moves := []chromedp.Action{chromedp.MouseEvent(input.MousePressed, way.FromX, way.FromY,
		chromedp.ButtonType(input.Left), chromedp.ClickCount(1))}

	const steps = 6

	for step := 1; step <= steps; step++ {
		share := float64(step) / steps

		moves = append(moves, chromedp.MouseEvent(input.MouseMoved,
			way.FromX+(way.X-way.FromX)*share, way.FromY+(way.Y-way.FromY)*share, chromedp.ButtonType(input.Left)))
	}

	p.run("take the version by its face and carry it onto the changes", moves...)

	var carried struct {
		Copies int  `json:"copies"`
		Under  bool `json:"under"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const copies = document.querySelectorAll('.tile-ghost');
		const box = copies[0]?.getBoundingClientRect();
		return { copies: copies.length,
			under: Boolean(box) && box.left <= %[1]f && %[1]f <= box.right && box.top <= %[2]f && %[2]f <= box.bottom };
	})())`, way.X, way.Y), &carried)

	p.run("let go", chromedp.MouseEvent(input.MouseReleased, way.X, way.Y,
		chromedp.ButtonType(input.Left), chromedp.ClickCount(1)))

	if carried.Copies != 1 || !carried.Under {
		t.Errorf("while the version is carried there are %d copies of it, one under the pointer: %v - want one, under the pointer",
			carried.Copies, carried.Under)
	}

	if names := order(); slices.Index(names, "version") < slices.Index(names, "changes") {
		t.Errorf("dragging the version by its face onto the changes left the order %v, want the version after the changes", names)
	}

	var after struct {
		Copies  int      `json:"copies"`
		Refused []string `json:"refused"`
	}

	p.evalJSON(`JSON.stringify({ copies: document.querySelectorAll('.tile-ghost').length, refused })`, &after)

	if after.Copies != 0 {
		t.Errorf("%d copies of the version are still on screen after it was let go", after.Copies)
	}

	if len(after.Refused) > 0 {
		t.Errorf("carrying the version was refused by the page's policy: %v", after.Refused)
	}
}

// Escape in the middle of a drag puts the tiles back as they stood, a tile put
// away still put away.
//
// The arrangement to go back to was taken by name alone, without the marks of
// the tiles put away, so every one of them came back with the Escape - found on
// 2026-12-02 while tiles put away were given their place on the board, where a
// tile losing its mark is seen at once.
func TestEscapeInADragKeepsATilePutAway(t *testing.T) {
	t.Parallel()

	p := openWithBrowser(t, []chromedp.ExecAllocatorOption{aMouse})
	p.readyAdmin()

	p.run("open the greeting", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.waitShown("#glance-changes")
	p.atRest()
	p.run("customize the dashboard", p.click("#dashboard-edit"))
	p.run("put the changes away", p.click("#tile-hide-changes"))

	var way struct {
		X  float64 `json:"x"`
		Y  float64 `json:"y"`
		DX float64 `json:"dx"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const grip = document.querySelector('#tile-grip-version').getBoundingClientRect();
		const to = document.querySelector('#glance-backup').getBoundingClientRect();
		const x = grip.left + grip.width / 2;
		return { x, y: grip.top + grip.height / 2, dx: to.left + to.width / 2 - x };
	})())`, &way)

	moves := []chromedp.Action{chromedp.MouseEvent(input.MousePressed, way.X, way.Y,
		chromedp.ButtonType(input.Left), chromedp.ClickCount(1))}

	const steps = 6

	for step := 1; step <= steps; step++ {
		moves = append(moves, chromedp.MouseEvent(input.MouseMoved,
			way.X+way.DX*float64(step)/steps, way.Y, chromedp.ButtonType(input.Left)))
	}

	moves = append(moves, chromedp.KeyEvent(kb.Escape), chromedp.MouseEvent(input.MouseReleased,
		way.X+way.DX, way.Y, chromedp.ButtonType(input.Left), chromedp.ClickCount(1)))

	p.run("carry the version by its handle and give up with Escape", moves...)

	var state struct {
		First string `json:"first"`
		Away  bool   `json:"away"`
	}

	p.evalJSON(`JSON.stringify({
		first: document.querySelector('#dashboard > .tile:not([hidden])').dataset.tile,
		away: document.querySelector('#glance-changes').classList.contains('put-away'),
	})`, &state)

	if state.First != "version" {
		t.Errorf("after the Escape the %s tile stands first, want the version back in its place", state.First)
	}

	if !state.Away {
		t.Error("the changes tile put away came back with the Escape that gave up moving another tile")
	}
}
