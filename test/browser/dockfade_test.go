//go:build browser

package browser

import (
	"context"
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// fadesWatched starts a record of whether the dock is ever faded, and whether it
// then took no presses, so that a fade lasting a moment is seen as well as one
// that stays.
const fadesWatched = `(() => {
	const dock = document.querySelector('#dock');
	window.dockFaded = false;
	window.dockPressable = true;

	new MutationObserver(() => {
		if (!dock.classList.contains('faded')) return;
		window.dockFaded = true;
		window.dockPressable = getComputedStyle(dock).pointerEvents !== 'none';
	}).observe(dock, { attributes: true, attributeFilter: ['class'] });
})()`

// fingerDrawn draws a finger along the left edge of the page from y by dy - up for
// a negative dy, which scrolls the page down - in eight steps, as touches the
// browser itself takes: what CDP's synthesized touch gesture sends a headless
// Chrome stops at the first touch and scrolls nothing, measured.
func fingerDrawn(y, dy float64) chromedp.Action {
	return chromedp.Tasks{fingerHeld(y, dy), fingerLifted()}
}

// fingerHeld is fingerDrawn with the finger left on the glass at the end.
func fingerHeld(y, dy float64) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		if err := fingerAt(8, y).Do(ctx); err != nil {
			return err
		}

		for step := 1; step <= 8; step++ {
			at := []*input.TouchPoint{{X: 8, Y: y + dy*float64(step)/8}}

			if err := input.DispatchTouchEvent(input.TouchMove, at).Do(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}

// fingerLifted takes every finger off the glass.
func fingerLifted() chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		return input.DispatchTouchEvent(input.TouchEnd, []*input.TouchPoint{}).Do(ctx)
	})
}

// fingerAt puts a finger on the glass at x, y and leaves it there.
func fingerAt(x, y float64) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		return input.DispatchTouchEvent(input.TouchStart, []*input.TouchPoint{{X: x, Y: y}}).Do(ctx)
	})
}

// fingerOn puts a finger on the middle of selector and leaves it there.
func fingerOn(selector string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		x, y, err := middleOf(ctx, selector)
		if err != nil {
			return err
		}

		return fingerAt(x, y).Do(ctx)
	})
}

// middleOf answers where on screen the middle of selector is.
func middleOf(ctx context.Context, selector string) (x, y float64, err error) {
	var at struct{ X, Y float64 }

	err = chromedp.Evaluate(`(() => {
		const r = document.querySelector('`+selector+`').getBoundingClientRect();
		return { X: r.x + r.width / 2, Y: r.y + r.height / 2 };
	})()`, &at).Do(ctx)

	return at.X, at.Y, err
}

// tapped is a finger landing on the middle of selector, wavering by two pixels
// as a finger on glass does, and leaving again: a tap as a telephone sends it.
func tapped(selector string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		x, y, err := middleOf(ctx, selector)
		if err != nil {
			return err
		}

		if err := fingerAt(x, y).Do(ctx); err != nil {
			return err
		}

		if err := input.DispatchTouchEvent(input.TouchMove, []*input.TouchPoint{{X: x + 2, Y: y + 2}}).Do(ctx); err != nil {
			return err
		}

		return fingerLifted().Do(ctx)
	})
}

// aPageToScroll opens the tickets screen with enough tickets on it to scroll on
// a telephone. The time recording this was cloned from measured these cases on
// its greeting, tall with its tiles; an agent's greeting here holds none.
func (p *page) aPageToScroll() {
	p.t.Helper()

	var made int

	p.awaitJSON(`(async () => {
		const queue = (await api('/queues')).items[0];
		for (let i = 1; i <= 24; i++) {
			await api('/tickets', { method: 'POST', body: JSON.stringify(
				{ title: 'Printer ' + i, queueId: queue.id, body: 'It jams.' }) });
		}
		switchView('tickets');
		await loadTickets();
		return document.querySelectorAll('#table-tickets tbody tr').length;
	})()`, &made)

	if made < 24 {
		p.t.Fatalf("the tickets screen lists %d tickets after twenty-four were opened", made)
	}

	p.run("the top of the tickets", chromedp.Evaluate(`window.scrollTo(0, 0)`, nil))
}

// fadesRead answers what fadesWatched has seen, two frames on, so that a fade
// a scroll has only just asked for is drawn before it is read.
const fadesRead = `(async () => {
	await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
	return { faded: window.dockFaded, pressable: window.dockPressable };
})()`

// On a telephone the dock fades out while somebody scrolls the page and comes
// back once it rests, and while it is gone a press goes to the page under it.
//
// Asked for by the maintainer on 2026-12-03, for the telephone and the app, so
// that what is being scrolled to is not read through the dock. Only a scroll
// somebody started: the page scrolls itself whenever a dock press opens a screen
// at its top, and a dock that faded for that went out under the finger that had
// pressed it. And not for somebody whose system asks for less motion: a dock
// coming and going with every scroll is the motion they asked to be spared.
func TestOnAPhoneTheDockFadesWhileThePageScrollsAndComesBackAtRest(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()
	p.aPageToScroll()

	var room float64

	p.evalJSON(`JSON.stringify(document.documentElement.scrollHeight - window.innerHeight)`, &room)

	if room < 400 {
		t.Fatalf("the tickets screen is only %.0fpx taller than the window; this case needs a page to scroll", room)
	}

	var watched struct {
		Faded     bool `json:"faded"`
		Pressable bool `json:"pressable"`
	}

	// The page scrolling itself, as a press on the dock makes it.
	p.run("watch the dock", chromedp.Evaluate(fadesWatched, nil))
	p.run("the page scrolls itself", chromedp.Evaluate(`window.scrollTo(0, 300)`, nil))
	p.awaitJSON(fadesRead, &watched)

	if watched.Faded {
		t.Error("the dock faded when the page scrolled itself, as it does under a press on the dock")
	}

	// A space typed into a field moves the caret, not the page, so the page
	// scrolling itself just after it is still not somebody scrolling.
	p.run("type a space into a field", chromedp.Evaluate(`(() => {
		const field = document.createElement('input');
		document.querySelector('section.view:not([hidden])').prepend(field);
		field.focus();
	})()`, nil), chromedp.KeyEvent(" "))
	p.run("watch the dock after typing", chromedp.Evaluate(fadesWatched, nil))
	p.run("the page scrolls itself after the space", chromedp.Evaluate(`window.scrollTo(0, 80)`, nil))
	p.awaitJSON(fadesRead, &watched)

	if watched.Faded {
		t.Error("the dock faded when the page scrolled itself after a space was typed into a field")
	}

	// A finger drawn up the page.
	p.run("watch the dock again", chromedp.Evaluate(fadesWatched, nil))
	p.run("a finger scrolls", fingerDrawn(600, -240))
	p.awaitJSON(fadesRead, &watched)

	if !watched.Faded || watched.Pressable {
		t.Errorf("while a finger scrolled the page the dock faded %v and took presses %v; want it faded and out of the way",
			watched.Faded, watched.Pressable)
	}

	p.waitEvaluates("the dock back once the page rests",
		`String(!document.querySelector('#dock').classList.contains('faded'))`, "true")
	p.waitEvaluates("the dock drawn in full again", `getComputedStyle(document.querySelector('#dock')).opacity`, "1")

	// Somebody who asked their system for less motion keeps the dock where it is.
	p.run("ask for less motion", emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{
		{Name: "prefers-reduced-motion", Value: "reduce"},
	}))
	p.run("watch the dock once more", chromedp.Evaluate(fadesWatched, nil))
	p.run("a finger scrolls again", fingerDrawn(300, 240))
	p.awaitJSON(fadesRead, &watched)

	if watched.Faded {
		t.Error("the dock faded for somebody who asked for less motion")
	}
}

// A tap on a place in the dock leaves the dock where it is, although the page
// then scrolls itself to the screen the tap opened.
//
// The case above has the page scroll itself with no finger at all. With one, the
// tap's own touch counted as the start of a scroll, so the dock went out under
// the finger that had pressed it and came back half a second later.
func TestOnAPhoneATapOnTheDockLeavesItWhereItIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()
	p.aPageToScroll()

	p.run("the tickets scrolled down", chromedp.Evaluate(`window.scrollTo(0, 500)`, nil))
	p.waitEvaluates("the tickets scrolled down", `String(window.scrollY > 0)`, "true")

	var watched struct {
		Faded bool `json:"faded"`
	}

	p.run("watch the dock", chromedp.Evaluate(fadesWatched, nil))
	// The greeting, which holds no tiles for an agent, because it is shorter than
	// the window: what scrolls the page here is the screen ending above the place
	// the list was scrolled to. The overview and the knowledge base are long
	// enough to stay where they were.
	p.run("tap the greeting in the dock", tapped(`#dock .dock-item[data-view="welcome"]`))
	p.waitShown("#view-welcome")

	// The page has to have scrolled itself after the tap, or this case is not
	// looking at what the fault needed.
	p.waitEvaluates("the greeting opened at its top", `String(window.scrollY)`, "0")
	p.awaitJSON(fadesRead, &watched)

	if watched.Faded {
		t.Error("the dock faded under a tap on one of its places, as the page scrolled to the screen it opened")
	}
}

// While a finger rests on the page the dock stays away, however long the page
// has been still under it, and it comes back once the finger is lifted.
//
// Asked for by the maintainer on 2026-12-07. Somebody who stops scrolling with
// the finger still on the glass is reading what they scrolled to, and the dock
// came back over it as soon as the page had been still for DOCK_REST_MS.
func TestOnAPhoneTheDockStaysAwayWhileAFingerRestsOnThePage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()
	p.aPageToScroll()

	var room float64

	p.evalJSON(`JSON.stringify(document.documentElement.scrollHeight - window.innerHeight)`, &room)

	if room < 400 {
		t.Fatalf("the tickets screen is only %.0fpx taller than the window; this case needs a page to scroll", room)
	}

	p.run("note whether the dock comes back", chromedp.Evaluate(`(() => {
		const dock = document.querySelector('#dock');
		let faded = false;
		window.dockBack = false;

		new MutationObserver(() => {
			const now = dock.classList.contains('faded');
			if (faded && !now) window.dockBack = true;
			faded = now;
		}).observe(dock, { attributes: true, attributeFilter: ['class'] });
	})()`, nil))
	p.run("a finger scrolls and stays on the glass", fingerHeld(600, -240))

	var held struct {
		Faded bool `json:"faded"`
		Back  bool `json:"back"`
	}

	// Three times as long as the page has to be still for the dock to come back.
	p.awaitJSON(`(async () => {
		await new Promise((done) => setTimeout(done, 3 * DOCK_REST_MS));
		return { faded: document.querySelector('#dock').classList.contains('faded'), back: window.dockBack };
	})()`, &held)

	if !held.Faded || held.Back {
		t.Errorf("with a finger resting on the page the dock was faded %v and had come back %v; want it away throughout",
			held.Faded, held.Back)
	}

	p.run("the finger lifted", fingerLifted())
	p.waitEvaluates("the dock back once the finger is lifted",
		`String(!document.querySelector('#dock').classList.contains('faded'))`, "true")
}

// A finger pressed on the page for a while makes the dock give way as a scroll
// does, and the dock comes back once the finger is lifted. A short tap does
// nothing to it, and neither does a finger pressing one of the dock's own places,
// which is somebody about to go there.
//
// Asked for by the maintainer on 2026-12-07: away while scrolling and while
// pressing for longer.
func TestOnAPhoneALongPressOnThePageMakesTheDockGiveWay(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyWorker()

	var watched struct {
		Faded     bool `json:"faded"`
		Pressable bool `json:"pressable"`
	}

	// Read once twice as long as a press has to last has passed.
	afterAPress := `(async () => {
		await new Promise((done) => setTimeout(done, 2 * DOCK_PRESS_MS));
		return { faded: window.dockFaded, pressable: window.dockPressable };
	})()`

	p.run("watch the dock", chromedp.Evaluate(fadesWatched, nil))
	p.run("a short tap on the page", fingerAt(8, 400), fingerLifted())
	p.awaitJSON(afterAPress, &watched)

	if watched.Faded {
		t.Error("the dock faded for a short tap on the page")
	}

	p.run("watch the dock again", chromedp.Evaluate(fadesWatched, nil))
	p.run("a finger presses the page", fingerAt(8, 400))
	p.awaitJSON(afterAPress, &watched)

	if !watched.Faded || watched.Pressable {
		t.Errorf("with a finger pressed on the page the dock faded %v and took presses %v; want it faded and out of the way",
			watched.Faded, watched.Pressable)
	}

	p.run("the finger lifted", fingerLifted())
	p.waitEvaluates("the dock back once the finger is lifted",
		`String(!document.querySelector('#dock').classList.contains('faded'))`, "true")

	p.run("watch the dock under a press of its own", chromedp.Evaluate(fadesWatched, nil))
	p.run("a finger presses the overview in the dock", fingerOn(`#dock .dock-item[data-view="overview"]`))
	p.awaitJSON(afterAPress, &watched)
	p.run("that finger lifted", fingerLifted())

	if watched.Faded {
		t.Error("the dock faded under a finger pressing one of its own places")
	}

	p.run("ask for less motion", emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{
		{Name: "prefers-reduced-motion", Value: "reduce"},
	}))
	p.run("watch the dock once more", chromedp.Evaluate(fadesWatched, nil))
	p.run("a finger presses the page again", fingerAt(8, 400))
	p.awaitJSON(afterAPress, &watched)
	p.run("lifted again", fingerLifted())

	if watched.Faded {
		t.Error("the dock faded under a pressing finger for somebody who asked for less motion")
	}
}
