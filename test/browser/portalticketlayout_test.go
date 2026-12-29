//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// drawALongConversation draws twenty articles into the customer's open ticket, whose
// title runs over several lines, as each subject does on a telephone. The words and the
// files have nowhere to break, and in the last article the subject has not either. It
// answers once a frame was drawn, because the head's new height is told in one.
const drawALongConversation = `(async () => {
	drawPortalTicket({ ...portalTicketShown, title: 'The projector in the large meeting room shows nothing. '.repeat(4) },
		Array.from({ length: 20 }, (_, i) => ({
			id: i + 1, sender: i % 2 ? 'agent' : 'customer', authorName: i % 2 ? '' : 'Maximiliane Schulze-Wagner', channel: 'web',
			subject: i === 19 ? 'projector'.repeat(20) : 'The projector in the large meeting room shows nothing but a blue screen',
			body: 'projector'.repeat(20) + ' switches itself off.', createdAt: '2026-08-03T10:00:00Z',
			attachments: [{ id: i + 1, filename: 'projector'.repeat(20) + '.jpg', size: 9 }],
		})));
	await new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(drawn)));
})()`

// Where a window has the height for it, a ticket's head stays under the bar while what
// was written in it is read, and what is gone to from the keyboard comes to stand
// below it. It goes with the page under a notice, whose place it would take, and in a
// low window, which it would leave little of.
func TestATicketsHeadStaysWhileItIsReadAndCoversNothing(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()
	p.run("a window with the height for it", chromedp.EmulateViewport(1280, 800))
	p.goToAddress(p.portalAddressOf("Alpha printer"))
	p.waitForText("#portal-ticket-title", "Alpha printer")
	p.run("a long conversation", chromedp.Evaluate(drawALongConversation, nil, awaitPromise))
	p.theHeadStaysAndCoversNothing("#portal-ticket", "#portal-thread")
}

// The same of the ticket an agent reads, whose head has a line of its own for what can be
// done with it, over its tabs, the conversation and the form to write in it.
func TestTheHeadOfAnAgentsTicketStaysWhileItIsReadAndCoversNothing(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'The projector in the large meeting room shows nothing. '.repeat(4), queueId: desk.id, body: 'It broke.' });`)
	p.run("a window with the height for it", chromedp.EmulateViewport(1280, 800))
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "The projector")
	p.run("a long conversation", chromedp.Evaluate(`(async () => {
		drawTicketDetail(openTicketShown, Array.from({ length: 20 }, (_, i) => ({
			id: i + 1, sender: 'customer', authorName: 'Ann Anders', channel: 'web', subject: 'It is dark.', body: 'Dark.\n'.repeat(9),
			createdAt: '2026-08-03T10:00:00Z', attachments: [{ id: i + 1, filename: 'projector.jpg', size: 9 }],
		})), []);
		await new Promise((drawn) => requestAnimationFrame(() => requestAnimationFrame(drawn)));
	})()`, nil, awaitPromise))
	p.theHeadStaysAndCoversNothing("#ticket-detail", "#view-ticket")
}

// And of an asset, whose head is as high as what can be done with it makes it, and not as
// high as that of whatever was open last.
func TestTheHeadOfAnAssetStaysWhileItIsReadAndCoversNothing(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + changeTheVendor + `
		const laptop = await makeAnItem('computer', 'Laptop of the harbour office', (data) => {
			data.SectionGeneral[0].sub.Description = [{ value: 'It stands by the window.\n'.repeat(60) }];
		});
		for (let i = 1; i < 10; i += 1) await changeTheVendor(laptop.id, 'Vendor ' + i);`)
	p.run("a window with the height for it", chromedp.EmulateViewport(1280, 800))
	p.goToAddress("assets/1")
	p.waitForText("#asset-heading", "Laptop of the harbour office")
	p.waitShown("#table-asset-versions .fold-out")
	p.theHeadStaysAndCoversNothing("#asset-detail", "#view-asset")
}

// theHeadStaysAndCoversNothing measures the head of the record that is open, with more
// under it than the window holds, and what within under it has the focus - each once the page
// was scrolled until the head lay over it, because what the browser finds nowhere in the window
// it brings to the middle, where it is clear of any head.
func (p *page) theHeadStaysAndCoversNothing(head, within string) {
	p.t.Helper()

	// Under is how far the head stands below the bar's lower edge at the end of the
	// page, and Covered what it still lies over once that has the focus.
	var seen struct {
		Under, Focused int
		Shown          bool
		Covered        []string
	}

	measured := fmt.Sprintf(`JSON.stringify((() => {
		const [named, within] = [%q, %q];
		const box = (selector) => document.querySelector(selector).getBoundingClientRect();
		window.scrollTo({ top: document.documentElement.scrollHeight, behavior: 'instant' });
		const head = box(named);
		const seen = { Under: Math.round(head.top - box('.topbar').bottom), Focused: 0, Covered: [],
			Shown: Boolean(document.elementFromPoint(head.left + 40, head.top + 30)?.closest(named)) };

		for (const each of document.querySelectorAll(within + ' :is(summary, button, a[href], input, select, [contenteditable])')) {
			if (each.closest(named) || !each.checkVisibility()) continue;

			window.scrollBy({ top: each.getBoundingClientRect().top - box(named).bottom + 10, behavior: 'instant' });
			each.focus();
			if (document.activeElement !== each) continue;

			seen.Focused += 1;

			const [there, over] = [each.getBoundingClientRect(), box(named)];
			if (there.top < over.bottom && there.left < over.right) seen.Covered.push(each.textContent.trim() || each.name);
		}

		return seen;
	})())`, head, within)

	p.evalJSON(measured, &seen)

	if seen.Under != 0 || !seen.Shown {
		p.t.Errorf("at the end of a long page the record's head stands %d pixels below the bar, to be seen: %t", seen.Under, seen.Shown)
	}

	if len(seen.Covered) > 0 || seen.Focused < 15 {
		p.t.Errorf("the record's head lies over %d of %d controls that have the focus: %q", len(seen.Covered), seen.Focused, seen.Covered)
	}

	for _, place := range []struct {
		name    string
		arrange chromedp.Action
	}{
		{"under a notice", chromedp.Evaluate(`document.querySelector('#restart-banner').hidden = false`, nil)},
		{"in a low window", chromedp.Tasks{
			chromedp.Evaluate(`document.querySelector('#restart-banner').hidden = true`, nil), chromedp.EmulateViewport(1280, 600),
		}},
	} {
		p.run(place.name, place.arrange)
		p.evalJSON(measured, &seen)

		if seen.Under > -1000 {
			p.t.Errorf("%s the record's head stands %d pixels below the bar at the end of a long page; want it gone with the page",
				place.name, seen.Under)
		}
	}
}

// Beside a conversation's cards stand the signs of whose words they are. On a
// telephone the cards have the whole width, with the sign before the name, under a
// subject that has a line of its own; nothing is past the screen's edge, and whatever
// is pressed is large enough for a finger.
func TestOnATelephoneACustomersTicketIsReadInItsWholeWidth(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()
	p.goToAddress(p.portalAddressOf("Alpha printer"))
	p.waitForText("#portal-ticket-title", "Alpha printer")
	p.run("a long conversation", chromedp.Evaluate(drawALongConversation, nil, awaitPromise))

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page                        int
		List, Card, Subject, Came, Sign, By place
	}

	const measured = `JSON.stringify((() => {
		const at = (selector) => {
			const { left, right, top, bottom } = document.querySelector(selector).getBoundingClientRect();
			return { Left: Math.round(left), Right: Math.round(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		return { Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth, List: at('#portal-thread'),
			Card: at('#portal-thread details'), Subject: at('#portal-thread summary > strong'), Came: at('#portal-thread .article-came'),
			Sign: at('#portal-thread .article-side'), By: at('#portal-thread .article-by') };
	})())`

	p.evalJSON(measured, &seen)

	if seen.Sign.Right > seen.Card.Left || seen.Sign.Left < seen.List.Left || seen.Came.Top >= seen.Subject.Bottom {
		t.Errorf("in a wide window the card, its sign, its subject and its day stand at %+v, %+v, %+v and %+v; want the sign beside the "+
			"card and the day beside the subject", seen.Card, seen.Sign, seen.Subject, seen.Came)
	}

	p.run("on a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.evalJSON(measured, &seen)

	if seen.Page > seen.Window || seen.Card.Left != seen.List.Left || seen.Card.Right != seen.List.Right {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and a card stands from %d to %d in a list from %d to %d",
			seen.Window, seen.Page, seen.Card.Left, seen.Card.Right, seen.List.Left, seen.List.Right)
	}

	if across := seen.Subject.Right - seen.Subject.Left; across < (seen.Card.Right-seen.Card.Left)*4/5 || seen.Came.Top < seen.Subject.Bottom {
		t.Errorf("on a telephone a subject has %d pixels of its card's %d, and the day stands at %d where the subject ends at %d",
			across, seen.Card.Right-seen.Card.Left, seen.Came.Top, seen.Subject.Bottom)
	}

	if seen.Sign.Top < seen.Subject.Bottom || seen.Sign.Right > seen.By.Left || seen.Sign.Left < seen.Card.Left {
		t.Errorf("on a telephone the sign stands at %+v, whom an article is by at %+v; want the sign before the name, under the subject",
			seen.Sign, seen.By)
	}

	if small := p.tooSmallToPress("#view-portal-ticket"); len(small) > 0 {
		t.Errorf("too small for a finger: %s", strings.Join(small, ", "))
	}
}
