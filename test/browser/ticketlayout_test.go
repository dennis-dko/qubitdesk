//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// On a telephone a ticket is read down rather than across: its number and its
// signs on a line, its title whole under them and what else is known of it under
// that, nothing of it past the edge - where a line of thirteen columns left its
// number and its priority in sight and its title beyond them. What a ticket does
// not have takes no room, and an icon stands in front of its word rather than on
// the one before it, as it hangs in the margin of a table's cell.
func TestOnATelephoneATicketIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const title = "The printer on the second floor keeps asking for a toner it already has"

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const harbour = await send('/organisations', { name: 'Harbour Line Logistics' });
		const ann = await send('/contacts', { firstName: 'Ann', lastName: 'Ahrens', organisationId: harbour.id });
		await send('/tickets', { title: '` + title + `', queueId: desk.id, body: 'It asks.', contactId: ann.id });`)

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))
	p.waitEvaluates("the ticket", listedTitles, title)

	type cell struct {
		Shown            bool `json:"shown"`
		Left, Right, Top int
		Bottom           int
		Before           string `json:"before"`
	}

	var seen struct {
		Window, Page, Box, Table int
		Cells                    map[string]cell `json:"cells"`
		Hanging                  []string        `json:"hanging"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-tickets');
		const box = table.closest('.table-wrap');

		return {
			Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth,
			Box: box.clientWidth, Table: box.scrollWidth,
			cells: Object.fromEntries([...table.querySelector('tr.opens').cells].map((cell) => {
				const at = cell.getBoundingClientRect();

				return [cell.dataset.column, {
					shown: at.width > 0, Left: Math.floor(at.left), Right: Math.ceil(at.right),
					Top: Math.round(at.top), Bottom: Math.round(at.bottom),
					before: getComputedStyle(cell, '::before').content.replaceAll('"', ''),
				}];
			})),
			hanging: [...table.querySelectorAll('tr.opens td > .sign')].map((sign) => sign.parentElement)
				.filter((cell) => cell.firstElementChild.getBoundingClientRect().left < cell.getBoundingClientRect().left - 1)
				.map((cell) => cell.dataset.column),
		};
	})())`, &seen)

	if seen.Page > seen.Window || seen.Table > seen.Box+1 {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and the list %d in a box of %d",
			seen.Window, seen.Page, seen.Table, seen.Box)
	}

	for column, at := range seen.Cells {
		if at.Shown && (at.Left < 0 || at.Right > seen.Window) {
			t.Errorf("a ticket's %s stands from %d to %d on a telephone %d pixels wide", column, at.Left, at.Right, seen.Window)
		}
	}

	number, titled, team := seen.Cells["number"], seen.Cells["title"], seen.Cells["queue"]
	if titled.Top < number.Bottom || team.Top < titled.Bottom {
		t.Errorf("a ticket's number, title and team stand from %d, %d and %d down; want them under each other",
			number.Top, titled.Top, team.Top)
	}

	for _, column := range []string{"unread", "watching", "owner", "responsible"} {
		if at, there := seen.Cells[column]; !there || at.Shown {
			t.Errorf("a ticket without one shows its %s all the same", column)
		}
	}

	if len(seen.Hanging) > 0 {
		t.Errorf("the icons of %v stand on what is written before them", seen.Hanging)
	}

	if said := seen.Cells["age"].Before; said != "Age: " {
		t.Errorf("a ticket's age is told after %q; want its heading's word, which stands over no column here", said)
	}
}

// On a telephone what the list is asked by starts folded away over it, is big
// enough for a finger once it is unfolded, and folds away again as soon as
// something was picked, the tickets in sight: a tree of teams alone pushed them
// off the screen.
func TestOnATelephoneATeamPickedShowsItsTickets(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 12; i++) {
			await send('/queues', { name: 'Team ' + i, parentId: desk.id });
			await send('/tickets', { title: 'Printer ' + i, queueId: desk.id, body: 'It jams.' });
		}
		await send('/me/ticket-searches', { name: 'Printers', query: 'text=printer' });`)

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the tickets", chromedp.Evaluate(`switchView('tickets')`, nil))

	const unfolded = `[...document.querySelectorAll('.lane-side > .fold-card[open]')].map((card) => card.id).join('|')`

	p.waitEvaluates("everything to ask by folded away", unfolded, "")
	p.run("unfold the teams, and the searches", p.click("#ticket-teams-card > summary"),
		p.click("#ticket-saved-card > summary"), p.click("#ticket-search-more"))
	p.waitEvaluates("both unfolded", unfolded, "ticket-teams-card|ticket-saved-card")

	if small := p.tooSmallToPress(".lanes"); len(small) > 0 {
		t.Errorf("around the ticket list these are too small to press with a thumb: %v", small)
	}

	p.pickTeam("Service Desk")
	p.waitEvaluates("folded away once a team was picked", unfolded, "")
	p.waitForText("#ticket-list-said", "Service Desk · 12 tickets")
	p.waitEvaluates("the list in sight", `(() => {
		const top = document.querySelector('#ticket-list-card').getBoundingClientRect().top;
		return top >= 0 && top < innerHeight / 3 ? 'yes' : 'from ' + Math.round(top);
	})()`, "yes")
}

// Where the teams stand over the list, the one pressed goes out of sight with its card. Whoever
// pressed it from the keyboard goes on at the heading of the tickets it brought, rather than at
// the top of the page.
func TestATeamPickedFromTheKeyboardLeadsToItsTickets(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a window with no room for the teams beside the list", chromedp.EmulateViewport(960, 800))
	p.run("open the tickets", p.openScreen("tickets"))

	const unfolded = `String(document.querySelector('#ticket-teams-card').open)`

	p.waitEvaluates("the teams folded away", unfolded, "false")
	p.run("unfold them, and pick the first of them from the keyboard", p.click("#ticket-teams-card > summary"),
		chromedp.Focus("#ticket-teams li:nth-child(3) .lane-pick", chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("folded away again", unfolded, "false")
	p.waitForText("#ticket-list-said", "Junk · ")

	if on := p.whereFocusIs("#ticket-list-title"); on != "#ticket-list-title" {
		t.Errorf("the focus is on %s; want it on the heading of the team's tickets", on)
	}
}

// The ticket list has the whole of a wide window, unlike every other screen:
// beside the teams it shows all there is to know of a ticket on one line. On a
// laptop it stands beside them still and scrolls in its own box, rather than
// pushing the page wider.
func TestTheTicketListHasTheWholeWindow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const harbour = await send('/organisations', { name: 'Harbour Line' });
		const ann = await send('/contacts', { firstName: 'Ann', lastName: 'Ahrens', organisationId: harbour.id });
		await send('/tickets', { title: 'The printer on the second floor jams', queueId: desk.id, body: 'It jams.',
			contactId: ann.id, ownerId: me.user.id });`)
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Harbour Line")

	type layout struct {
		Page, Lanes, Side, Main, Box, Table int
	}

	measured := func(width, height int64) (at layout) {
		p.run("a window of its size", chromedp.EmulateViewport(width, height))
		p.awaitJSON(`(async () => {
			await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));

			const at = (selector) => document.querySelector(selector).getBoundingClientRect();
			const box = document.querySelector('#table-tickets').closest('.table-wrap');

			return {
				Page: document.documentElement.scrollWidth, Lanes: Math.round(at('.lanes').width),
				Side: Math.ceil(at('.lane-side').right), Main: Math.floor(at('.lane-main').left),
				Box: box.clientWidth, Table: box.scrollWidth,
			};
		})()`, &at)

		return at
	}

	if at := measured(1920, 1000); at.Lanes < 1800 || at.Table > at.Box+1 {
		t.Errorf("in a window 1920 pixels wide the list and the teams have %d of them, and a ticket's line needs %d of %d",
			at.Lanes, at.Table, at.Box)
	}

	if at := measured(1280, 900); at.Page > 1280 || at.Side > at.Main || at.Table <= at.Box {
		t.Errorf("in a window 1280 pixels wide the page is %d, the teams end at %d and the list begins at %d, its line "+
			"%d wide in a box of %d; want the box to scroll, beside the teams, and the page to stay", at.Page, at.Side,
			at.Main, at.Table, at.Box)
	}
}
