//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// aLongTicket opens a ticket for Carl Carter, who has the portal, that is read over several
// screens.
const aLongTicket = `
	const carl = await send('/contacts', { name: 'Carl Carter', email: 'carl@example.com' });
	await api('/contacts/' + carl.id + '/portal-access', { method: 'PUT', body: JSON.stringify({ password: 'initial-password-1' }) });

	const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
	await send('/tickets', { title: 'The roller squeaks', queueId: desk.id, contactId: carl.id, customerVisible: true,
		body: Array.from({ length: 140 }, (_, i) => 'Line ' + (i + 1)).join('\n') });
`

// wayUp says on which side of the window the way back to the top of the page stands, or that
// there is none.
const wayUp = `(() => {
	const button = document.querySelector('#to-top');
	if (!button?.checkVisibility()) return 'none';

	const { left, right } = button.getBoundingClientRect();
	return left + right < innerWidth ? 'left' : 'right';
})()`

// underTheWayUp names the cards and the strips at the foot that the way back to the top lies
// over.
const underTheWayUp = `(() => {
	const at = document.querySelector('#to-top').getBoundingClientRect();
	const parts = [...document.querySelectorAll('section.view:not([hidden]) .card, #site-footer, #dock')].filter((part) => {
		const { left, right, top, bottom } = part.getBoundingClientRect();
		return part.checkVisibility() && left < at.right && right > at.left && top < at.bottom && bottom > at.top;
	});

	return parts.map((part) => part.id || part.className).join(' and ') || 'nothing';
})()`

// A page that has been scrolled offers the way back to its top, at the left for the staff and
// at the right for a customer. A press on it goes there and takes the focus along, so that
// what the keyboard reaches next is the first thing on the page. At the end of a page it lies
// over nothing, neither the last card nor the footer.
func TestAScrolledPageOffersTheWayBackToItsTop(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLongTicket)

	for _, reads := range []struct{ who, address, page, side string }{
		{"an agent", "tickets/1", "#ticket-articles", "left"},
		{"the customer", "portal/1", "#portal-conversation", "right"},
	} {
		if reads.who == "the customer" {
			p.enterThePortalAs("carl@example.com")
		}

		p.goToAddress(reads.address)
		p.waitForText(reads.page, "Line 140")
		p.atRest()
		p.run("scroll a little", chromedp.Evaluate(`window.scrollTo(0, 100)`, nil))
		p.drawn()
		p.waitEvaluates("the way up close to the top for "+reads.who, wayUp, "none")

		for how, press := range map[string]chromedp.Action{
			"a press":  chromedp.Click("#to-top", chromedp.ByID),
			"the keys": chromedp.Tasks{chromedp.Focus("#to-top", chromedp.ByID), chromedp.KeyEvent(kb.Enter)},
		} {
			p.run("scroll down", chromedp.Evaluate(`window.scrollTo(0, 900)`, nil))
			p.waitEvaluates("the way up for "+reads.who, wayUp, reads.side)
			p.run(how, press)
			p.waitEvaluates("where "+how+" brings "+reads.who, `Math.round(scrollY) + ' ' + document.activeElement.localName`, "0 main")
			p.waitEvaluates("the way up back at the top", wayUp, "none")

			p.run("on with Tab", chromedp.KeyEvent(kb.Tab))
			p.waitEvaluates("whether Tab goes on at the top after "+how+" of "+reads.who,
				`String(scrollY === 0 && document.activeElement === [...document.querySelectorAll('main :is(a[href], button, input, select, summary)')].find((control) => control.checkVisibility() && control.tabIndex === 0))`, "true")
		}

		for _, width := range []int64{1280, 901, 360} {
			p.run("a window of another width", chromedp.EmulateViewport(width, 780))
			p.drawn()
			p.run("to the end of the page", chromedp.Evaluate(`window.scrollTo(0, document.documentElement.scrollHeight)`, nil))
			p.waitEvaluates("the way up at the end of the page for "+reads.who, wayUp, reads.side)
			p.waitEvaluates("what it lies over there", underTheWayUp, "nothing")
		}

		p.saveShot(t, "wayup-"+reads.side+".png")
		p.run("the first window again", chromedp.EmulateViewport(1280, 900))
	}
}

// Somebody who asked their system for less motion is at the top at once, rather than taken
// past everything between.
func TestTheWayUpIsASingleStepForWhoeverAskedForLessMotion(t *testing.T) {
	t.Parallel()

	const pressed = `(() => { window.scrollTo(0, 900); document.querySelector('#to-top').click(); return scrollY; })()`

	p := open(t)
	p.readyAdmin()
	p.aPageToScroll()

	for wants, left := range map[string]bool{"no-preference": true, "reduce": false} {
		var at float64

		p.run("ask for "+wants, emulation.SetEmulatedMedia().WithFeatures([]*emulation.MediaFeature{{Name: "prefers-reduced-motion", Value: wants}}),
			chromedp.Evaluate(pressed, &at))

		if (at > 0) != left {
			t.Errorf("with %q the press left the page scrolled by %.0f at once", wants, at)
		}

		p.waitEvaluates("how far the page is scrolled in the end", `String(Math.round(scrollY))`, "0")
	}
}

// While rows are ticked the bar that acts on them has the foot of the window to itself, and
// only on the screen they are on.
func TestTheWayUpLeavesTheFootToTheBarOfTickedRows(t *testing.T) {
	t.Parallel()

	const down = `window.scrollTo(0, 600)`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aLongTicket + `for (let i = 1; i <= 25; i++) await send('/organisations', { name: 'Organisation ' + i });`)
	p.showView("customers")

	p.run("scroll down", chromedp.Evaluate(down, nil))
	p.waitEvaluates("the way up with nothing ticked", wayUp, "left")
	p.run("tick a row", chromedp.Click("#table-organisation tbody .row-pick", chromedp.ByQuery), chromedp.Evaluate(down, nil))
	p.waitShown(".card:has(#table-organisation) .bulk-bar")
	p.waitEvaluates("the way up with a row ticked", wayUp, "none")

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-articles", "Line 140")
	p.atRest()
	p.run("scroll down there", chromedp.Evaluate(down, nil))
	p.waitEvaluates("the way up on another screen", wayUp, "left")
}

// On a telephone the way back to the top stands over the bar at the foot and makes way with
// it while a finger scrolls the page, and it is large enough for a finger.
func TestOnATelephoneTheWayUpMakesWayWithTheBar(t *testing.T) {
	t.Parallel()

	const (
		stands = `(() => {
			const { width, height, bottom } = document.querySelector('#to-top').getBoundingClientRect();
			const over = document.querySelector('#dock').getBoundingClientRect().top - bottom;

			return (over > 0 && over < 40 ? '' : over + ' ') + 'over the bar, ' + (Math.min(width, height) >= 44 ? 'for a finger' : 'too small');
		})()`
		shows = `(({ opacity, pointerEvents }) => opacity + ', ' + pointerEvents)(getComputedStyle(document.querySelector('#to-top')))`
	)

	p := open(t)
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.readyAdmin()
	p.aPageToScroll()

	// Asked before a finger is on it, because one lifted fast carries the page on to
	// its end, where the way up stands over what ends the page.
	p.run("scroll down", chromedp.Evaluate(`window.scrollTo(0, 300)`, nil))
	p.waitEvaluates("where the way up stands", stands, "over the bar, for a finger")

	p.run("a finger scrolls and stays", fingerHeld(600, -500))
	p.waitEvaluates("the way up under a finger", shows, "0, none")
	p.run("the finger is lifted", fingerLifted())
	p.waitEvaluates("the way up once the page rests", shows, "1, auto")

	p.run("tap it", tapped("#to-top"))
	p.waitEvaluates("how far the page is scrolled", `String(Math.round(scrollY))`, "0")
}

// What the keyboard reaches on the way down a page stands clear of the way back up, which
// lies over the edge of the page where its fields and its buttons begin.
func TestWhatHasTheFocusStandsClearOfTheWayUp(t *testing.T) {
	t.Parallel()

	const reached = `(() => {
		const up = document.querySelector('#to-top');
		const has = document.activeElement;
		const [a, b] = [has, up].map((part) => part.getBoundingClientRect());

		return {
			name: has.id || has.name || has.getAttribute('aria-label') || has.textContent.trim(),
			gone: !has.closest('#view-communication'),
			offered: up.checkVisibility(),
			under: a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top,
		};
	})()`

	p := open(t)
	p.readyAdmin()
	p.showView("communication")

	for _, width := range []int64{901, 360} {
		p.run("a window of another width", chromedp.EmulateViewport(width, 780))
		p.drawn()
		p.run("begin at the top of the page", chromedp.Evaluate(`(() => {
			window.scrollTo(0, 0);
			[...document.querySelectorAll('#view-communication :is(a[href], button, input, select)')].find((control) => control.checkVisibility()).focus();
		})()`, nil))

		came := 0

		for range 100 {
			var at struct {
				Name                 string
				Gone, Offered, Under bool
			}

			p.run("on with Tab", chromedp.KeyEvent(kb.Tab))
			p.drawn()
			p.run("what it reached", chromedp.Evaluate(reached, &at))

			if at.Gone {
				break
			}

			if at.Offered {
				came++
			}

			if at.Offered && at.Under {
				t.Errorf("in a window %d wide the way up lies over %q, which has the focus", width, at.Name)
			}
		}

		if came < 10 {
			t.Errorf("in a window %d wide the way up was there for %d controls, too few to say anything", width, came)
		}
	}
}
