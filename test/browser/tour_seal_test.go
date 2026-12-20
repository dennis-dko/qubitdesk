//go:build browser

package browser

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	cdppage "github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// Nothing on the page can be used while the tour is running - including the
// thing the tour is pointing at.
//
// The spotlight is one element with an enormous shadow and it carries
// pointer-events: none, so that it does not swallow presses meant for the
// control it rings. The consequence was that every press landed: on the
// highlighted control, and on everything under the dimming as well. A tour
// explaining a card while somebody presses its buttons is a tour narrating a
// screen that has moved on without it.
func TestTheTourTakesThePageOutOfReachWhileItRuns(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// An account is walked through on its first sign-in, so the tour may already
	// be up - but this asks for it rather than relying on that, because what is
	// being tested is the sealing and not when the walk begins. The administrator,
	// because it has tabs to press besides the one it is on.
	p.run("start the tour", chromedp.Evaluate(`startTour()`, nil))

	p.run("wait for it", chromedp.WaitVisible("#tour-bubble", chromedp.ByQuery))

	onStep := p.text("#tour-title")
	if onStep == "" {
		t.Fatal("the tour is up but has no step, so there is nothing to point at")
	}

	// A tab is the plainest thing on the page and the easiest to prove: pressing
	// one changes the view, and the view is readable from here.
	before := p.currentView()

	// Not p.click: that waits for the element to be clickable and would fail as
	// a timeout rather than as an answer. This dispatches the press wherever the
	// tab is and lets whatever is on top of it receive it.
	p.run("try to press a tab", chromedp.Evaluate(`
		(() => {
			const tab = document.querySelector('#tabs .tab[data-view="customers"]');
			if (!tab) return 'no tab';

			const box = tab.getBoundingClientRect();
			const x = box.left + box.width / 2;
			const y = box.top + box.height / 2;

			// What is actually at that point. During the tour it should be the
			// blocker rather than the tab.
			const on = document.elementFromPoint(x, y);

			on?.dispatchEvent(new MouseEvent('click', {
				bubbles: true, clientX: x, clientY: y,
			}));

			return on?.id || on?.className || 'nothing';
		})()`, nil))

	// Given a moment to have gone wrong.
	time.Sleep(400 * time.Millisecond)

	if after := p.currentView(); after != before {
		t.Errorf("pressing a tab during the tour moved from %q to %q", before, after)
	}

	// And the highlighted control itself, which is the half that was asked
	// about. The title is the first step's target and it navigates.
	p.run("try to press the highlighted control", chromedp.Evaluate(`
		(() => {
			const box = document.querySelector('#app-title').getBoundingClientRect();
			const x = box.left + box.width / 2;
			const y = box.top + box.height / 2;

			document.elementFromPoint(x, y)?.dispatchEvent(new MouseEvent('click', {
				bubbles: true, clientX: x, clientY: y,
			}));
		})()`, nil))

	time.Sleep(400 * time.Millisecond)

	if after := p.currentView(); after != before {
		t.Errorf("pressing the highlighted control during the tour moved from %q "+
			"to %q", before, after)
	}

	// The keyboard is the other way in, and a blocker does nothing about it: Tab
	// used to walk into the page behind and Enter pressed what it found.
	var reachable bool

	p.run("is the page still in the tab order", chromedp.Evaluate(`
		(() => {
			const tab = document.querySelector('#tabs .tab[data-view="customers"]');
			if (!tab) return false;

			tab.focus();

			return document.activeElement === tab;
		})()`, &reachable))

	if reachable {
		t.Error("the page behind the tour can still be reached with the keyboard")
	}

	// What must still work: the tour's own controls, which are the way out.
	p.run("next step", p.click("#tour-next"))

	if next := p.waitChanged("#tour-title", onStep); next == onStep {
		t.Errorf("the tour's own Next stopped working; still on %q", onStep)
	}

	// The title changes the moment Next is pressed, and the bubble moves to the
	// new step two frames later. A press on the way out aimed in between lands
	// where Next has come to stand, and the tour goes on instead of ending.
	p.tourRing()
	p.run("leave the tour", p.click("#tour-end"))
	p.waitGone("#tour-bubble")

	// And afterwards the page is a page again.
	p.run("press a tab", p.openScreen("roles"))

	deadline := time.Now().Add(waitPatience)
	for time.Now().Before(deadline) {
		if p.currentView() == "roles" {
			return
		}

		time.Sleep(150 * time.Millisecond)
	}

	t.Errorf("the page was left sealed after the tour ended; it shows %q",
		p.currentView())
}

// The walk through is put away however late its bubble appears.
//
// markTourSeen asked whether the bubble was showing straight after a reload, and
// moved on when it was not. The walk begins in the turn that marks the page
// loaded and seals the page at once, but draws its bubble two frames later - so
// a case that asked in between found nothing to put away and spent the rest of
// its time pressing the blocker: the ticket case's sign-out waited two and a
// half minutes on main's CI on 2026-12-03, with nothing in its log but a
// deadline. The bubble is held back here, so that in between is where every
// run looks rather than one in many.
func TestTheWalkThroughIsPutAwayHoweverLateItsBubbleAppears(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	// By request rather than through the form, so that the account arrives with
	// the reload below - as a ticket's does - and is walked through on it.
	var status string

	p.run("sign in by request", chromedp.Evaluate(`(async () => {
		try {
			await api('/auth/login', { method: 'POST', body: JSON.stringify({
				email: '`+workerEmail+`', password: '`+workerPassword+`' }) });
			return 'ok';
		} catch (err) {
			return String(err.message ?? err);
		}
	})()`, &status, awaitPromise))

	if status != "ok" {
		t.Fatalf("signing in by request answered %s", status)
	}

	p.run("hold the bubble back", tourBubbleLate(1500*time.Millisecond))
	p.reload()
	p.markTourSeen()

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
}

// tourBubbleLate holds every placing of the walk through's bubble back by wait in
// the documents loaded after it, widening the gap between the walk sealing the
// page and its bubble appearing - two frames on its own - into one a case cannot
// miss.
func tourBubbleLate(wait time.Duration) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		_, err := cdppage.AddScriptToEvaluateOnNewDocument(`document.addEventListener('DOMContentLoaded', () => {
			const place = window.placeTour;
			window.placeTour = (node) => setTimeout(() => place(node), ` + strconv.Itoa(int(wait.Milliseconds())) + `);
		})`).Do(ctx)

		return err
	})
}

// currentView is which section is on screen.
func (p *page) currentView() string {
	p.t.Helper()

	var view string

	p.run("read the view", chromedp.Evaluate(`
		[...document.querySelectorAll('section.view')]
			.find((section) => !section.hidden)?.id ?? ''`, &view))

	return strings.TrimPrefix(view, "view-")
}
