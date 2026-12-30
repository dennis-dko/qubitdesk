//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// The walk through opens what it is about to point at.
//
// The bar folds on a screen too narrow to hold it: the navigation lives behind
// the burger there, and so do the appearance picker, the language and the way
// out. A step whose target is inside that fold has nothing to ring -
// getBoundingClientRect answers all zeros for an element with no box - so the
// spotlight becomes a twelve-pixel square in the top left corner of the screen
// and the bubble beside it explains something nobody can see.
//
// Measured on a 390px screen before this was fixed: the second step,
// "Everything lives up here", ringed 12x12 at (-6,-6) while the navigation it
// describes was folded away behind the burger.
//
// The claim is about every step rather than about that one, because what the
// tour has to know is that the bar folds - not which of its controls happen to
// be inside the fold today.
func TestNoTourStepPointsAtSomethingFoldedAway(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("a telephone", chromedp.EmulateViewport(390, 760))

	p.startTheTour()

	var total int

	p.evalJSON(`JSON.stringify(tour.steps.length)`, &total)

	// However many steps an administrator is offered. What this needs is a walk
	// that reaches the bar's own controls, which are its first and its last.
	if total < 5 {
		t.Fatalf("the walk came to %d steps, so it is not the one this is about", total)
	}

	for step := 1; step <= total; step++ {
		ring := p.tourRing()

		switch {
		case !ring.Shown:
			t.Errorf("step %d of %d, %q, points at %s, which has no box on the screen",
				step, total, ring.Title, ring.Target)
		case !ring.Around:
			t.Errorf("step %d of %d, %q, rings %s while %s is %s",
				step, total, ring.Title, fmtBox(ring.Ring), ring.Target,
				fmtBox(ring.Where))
		}

		if step == total {
			break
		}

		// From script, as the walk over every telephone is advanced. A press scrolls
		// the page first where Next stands in the room kept free over the dock, and
		// the bubble goes back to its place on the screen a frame later: a press quicker
		// than that frame came up beside the button, and the walk stayed where it was.
		p.run("next step", chromedp.Evaluate(`document.querySelector('#tour-next').click()`, nil))
		p.waitChanged("#tour-title", ring.Title)
	}
}

// startTheTour asks for the walk, which readyAdmin has recorded as seen, once the
// page has drawn itself at the width it has now.
//
// Its steps are chosen as it starts, by what is on the screens, and what a width
// leaves out is put away only when the page next draws. Started in between, the
// walk on a telephone still held the step about the charts over the assets, and
// pointed at nothing when it came to them.
func (p *page) startTheTour() {
	p.t.Helper()

	p.drawn()
	p.run("start the tour", chromedp.Evaluate(`startTour()`, nil))
	p.run("wait for it", chromedp.WaitVisible("#tour-bubble", chromedp.ByQuery))
}

// box is a rectangle read out of the page.
type box struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// tourRingReading is where the spotlight and the bubble are, and what the step
// they belong to is about.
type tourRingReading struct {
	Title   string  `json:"title"`
	Target  string  `json:"target"`
	Shown   bool    `json:"shown"`
	Around  bool    `json:"around"`
	Ring    box     `json:"ring"`
	Where   box     `json:"where"`
	ScrollY float64 `json:"scrollY"`

	// The bubble, the screen it has to fit on, and whether its words fit inside
	// it. In the same reading as the ring, so the wait for the page to be at rest
	// covers both: placeTour moves them in the same frame.
	Bubble     box     `json:"bubble"`
	ViewWidth  float64 `json:"viewWidth"`
	ViewHeight float64 `json:"viewHeight"`
	Crammed    bool    `json:"crammed"`
}

// tourRing answers where the spotlight and the bubble are once the step has
// stopped moving.
//
// Two things move after a step is rendered, and both of them have caught this
// case out. placeTour measures two animation frames later - the delay is what
// lets a view that has just been switched to settle - so a reading taken the
// moment the bubble's title changed is the previous step's ring. And the step
// scrolls its target to the middle of the screen with behavior: 'smooth', which
// is a few hundred milliseconds of everything on the page moving: a press on
// Next during it computes the button's position, then lands where the button no
// longer is, and the walk sits on the same step until the case gives up.
//
// So this waits for the page to be at rest - two identical readings, the scroll
// position included - rather than for a guessed length of time. It gives up
// after a few seconds so that a step which never settles is reported rather
// than waited out.
//
// Identical is only evidence of rest when the page has drawn in between, and
// the pause here is taken on this side of the wire: a reading that arrives
// while the page is busy - a view that has just been switched to is laying
// itself out - waits its turn, and the next one can run straight after it,
// before a single frame. Two readings of a scroll that had not begun were then
// taken for a page at rest. Measured on one that was: the walk was judged at a
// scroll position of 5,119 with its target 5,026 pixels above the screen, and
// 600 milliseconds later the page was still travelling. So every reading waits
// for two frames inside the page first - see readTourRing.
func (p *page) tourRing() tourRingReading {
	p.t.Helper()

	deadline := time.Now().Add(5 * time.Second)

	var last tourRingReading

	for {
		now := p.readTourRing()

		if now == last || time.Now().After(deadline) {
			return now
		}

		last = now

		time.Sleep(80 * time.Millisecond)
	}
}

// readTourRing takes one reading of the spotlight, the bubble and the step they
// belong to, once the page has drawn twice.
//
// Two frames, because that is what stands between a scroll and the bubble
// following it: the page moves, the scroll is reported, and placeTour answers
// it. A reading between those sees the screen where the scroll has put it and
// the bubble where the last report left it - a few pixels off the bottom of a
// screen it is, a frame later, wholly on.
func (p *page) readTourRing() tourRingReading {
	p.t.Helper()

	var (
		raw     string
		reading tourRingReading
	)

	p.run("read where the tour is", chromedp.Evaluate(`(async () => {
		await new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(drawn)));

		const step = tour.steps[tour.index];
		const target = document.querySelector(step.target);
		const spot = document.querySelector('#tour-spotlight').getBoundingClientRect();
		const seen = target ? target.getBoundingClientRect() : new DOMRect();
		const bubble = document.querySelector('#tour-bubble');
		const card = bubble.getBoundingClientRect();

		// The room placeTour leaves around what it rings - and across, the
		// screen's edges, which the ring stops at, so what it has to be around is
		// the part of the target on the screen.
		const pad = 6;
		const near = (a, b) => Math.abs(a - b) <= 2;
		const screen = document.documentElement.clientWidth;

		return JSON.stringify({
			title: document.querySelector('#tour-title').textContent,
			target: step.target,
			shown: seen.width > 0 && seen.height > 0,
			around: near(spot.left, Math.max(0, seen.left - pad))
				&& near(spot.right, Math.min(screen, seen.right + pad))
				&& near(spot.top + pad, seen.top)
				&& near(spot.height - pad * 2, seen.height),
			ring: { left: spot.left, top: spot.top, width: spot.width, height: spot.height },
			where: { left: seen.left, top: seen.top, width: seen.width, height: seen.height },
			scrollY: window.scrollY,
			bubble: { left: card.left, top: card.top, width: card.width, height: card.height },
			viewWidth: document.documentElement.clientWidth,
			viewHeight: window.innerHeight,
			crammed: bubble.scrollHeight > bubble.clientHeight + 1,
		});
	})()`, &raw, awaitPromise))

	if err := json.Unmarshal([]byte(raw), &reading); err != nil {
		p.t.Fatalf("reading where the tour is: %v\n\n%.400s", err, raw)
	}

	return reading
}

// fmtBox writes a rectangle the way a failure wants to read it.
func fmtBox(b box) string {
	return fmt.Sprintf("%.0fx%.0f at %.0f,%.0f", b.Width, b.Height, b.Left, b.Top)
}
