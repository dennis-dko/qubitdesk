//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const (
	// portalWords is the search box over a customer's tickets, onlyMine and
	// onlyOpen the two switches beside it.
	portalWords = `#form-portal-filter [name="text"]`
	onlyMine    = `#form-portal-filter [name="mine"]`
	onlyOpen    = `#form-portal-filter [name="open"]`

	// portalListed is what a customer's list shows: how many tickets it counts,
	// what is searched for and which switches are on, its headings with the one it
	// is sorted by, and its titles in their order.
	portalListed = `[document.querySelector('#portal-list-said').textContent,
		(({ text, mine, open }) => [text.value, mine.checked ? 'mine' : 'all', open.checked ? 'open' : 'any'].join(' '))(
			document.querySelector('#form-portal-filter').elements),
		[...document.querySelectorAll('#table-portal thead th')].filter((heading) => !heading.hidden)
			.map((heading) => heading.textContent + (heading.ariaSort ? ' ' + heading.ariaSort : '')).join(', '),
		[...document.querySelectorAll('#table-portal td[data-column="title"]')].map((cell) => cell.textContent).join('|'),
	].join(' / ')`

	portalHeadings = "Ticket#, Title, Created, State, Prio"
	sharedHeadings = "Ticket#, Title, Contact, Created, State, Prio"
)

// A customer's list opens on their own open tickets, the newest first, each with
// its number, its title, when it was opened, its state and its priority. Its two
// switches act as they are pressed: without the one, what they see of their
// organisation comes in and a column says whom each ticket is for, and without the
// other the finished tickets, paler than the rest. How they were left is there
// again at the customer's next sign-in, and is not what a colleague in the same
// browser is given.
func TestACustomersListOpensOnTheirOwnOpenTickets(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	p.waitEvaluates("the list as it opens", portalListed,
		"2 tickets /  mine open / "+portalHeadings+" / Gamma laptop|Alpha printer")

	var row struct {
		Number, Opened, State, Priority string
		Icons                           int
	}

	p.evalJSON(`JSON.stringify((() => {
		const says = (column) => document.querySelector('#table-portal td[data-column="' + column + '"]').textContent.trim();
		return { Number: says('number'), Opened: says('created'), State: says('state'), Priority: says('priority'),
			Icons: document.querySelectorAll('#table-portal tbody tr:first-child :is([data-column="state"], [data-column="priority"]) .sign').length };
	})())`, &row)

	if len(row.Number) < 14 || !strings.Contains(row.Opened, ":") || row.State != "new" || row.Priority != "1 very high" || row.Icons != 2 {
		t.Errorf("a ticket's line says %+v; want its number, the day and time it was opened, new, 1 very high, and an icon at both", row)
	}

	p.run("everybody's tickets", p.click(onlyMine))
	p.waitEvaluates("the organisation's tickets", portalListed,
		"3 tickets /  all open / "+sharedHeadings+" / Gamma laptop|Beta screen|Alpha printer")

	if whose := p.text(`#table-portal tr:nth-child(2) [data-column="contact"]`); whose != "Dora Drake" {
		t.Errorf("a colleague's ticket is said to be for %q", whose)
	}

	const everything = "4 tickets /  all any / " + sharedHeadings + " / Old printer|Gamma laptop|Beta screen|Alpha printer"

	p.run("the finished ones as well", p.click(onlyOpen))
	p.waitEvaluates("every ticket", portalListed, everything)

	if paler := p.text(`#table-portal tr.finished [data-column="title"]`); paler != "Old printer" || p.count(`#table-portal tr.finished`) != 1 {
		t.Errorf("%d tickets stand paler, the first %q; want the finished one alone", p.count(`#table-portal tr.finished`), paler)
	}

	p.enterThePortalAs("dora@example.com")
	p.run("open her tickets", p.click(`.tab[data-view="portal"]`))
	p.waitEvaluates("a colleague's list, in the same browser", portalListed,
		"1 ticket /  mine open / "+portalHeadings+" / Beta screen")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("carl@example.com", "a-customers-own-password")
	p.waitGone("#login-screen")
	p.settled()
	p.run("open his tickets", p.click(`.tab[data-view="portal"]`))
	p.waitEvaluates("his list at his next sign-in", portalListed, everything)
}

// A customer's search looks where they may read: in a title and in what they were
// answered, and not in a note meant for the agents, which finds nothing and says
// so. It waits for Enter, looks among what the switches leave, and gives way to the
// whole list as soon as its box is emptied.
func TestACustomersSearchLooksWhereTheyMayRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	const opened = " mine open / " + portalHeadings + " / Gamma laptop|Alpha printer"

	p.waitEvaluates("the list as it opens", portalListed, "2 tickets / "+opened)

	p.run("write a word", chromedp.SendKeys(portalWords, "cable", chromedp.ByQuery))
	p.atRest()
	p.waitEvaluates("the list while the word is written", portalListed, "2 tickets / cable"+opened)

	p.run("press Enter", chromedp.SendKeys(portalWords, kb.Enter, chromedp.ByQuery))
	p.waitEvaluates("a word of an answer", portalListed, "1 ticket / cable mine open / "+portalHeadings+" / Alpha printer")

	p.submitSearch(portalWords, "graphics")
	p.waitEvaluates("a word of a note for the agents", portalListed, "0 tickets / graphics mine open / "+portalHeadings+" / ")

	if said := p.text("#table-portal tbody"); said != "Nothing was found." {
		t.Errorf("a search that finds nothing says %q", said)
	}

	p.submitSearch(portalWords, "printer")
	p.waitEvaluates("a word of a title", portalListed, "1 ticket / printer mine open / "+portalHeadings+" / Alpha printer")
	p.run("among the finished tickets as well", p.click(onlyOpen))
	p.waitEvaluates("it among every ticket", portalListed, "2 tickets / printer mine any / "+portalHeadings+" / Old printer|Alpha printer")

	p.searchFor(portalWords, "")
	p.waitEvaluates("the list once the box is emptied", portalListed,
		"3 tickets /  mine any / "+portalHeadings+" / Old printer|Gamma laptop|Alpha printer")
}

// The address says what a customer's list shows, so that a reload and a link bring
// the same tickets in the same order. The order by whom a ticket is for ends with
// the column that says it, and what the server does not look for is said and opens
// the list as it always opens.
func TestTheCustomersListsAddressSaysWhatItShows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	const (
		address  = `location.hash`
		opened   = "2 tickets /  mine open / " + portalHeadings + " / Gamma laptop|Alpha printer"
		searched = "#portal?text=printer&finished=any&sort=title&order=asc"
		found    = "2 tickets / printer mine any / Ticket#, Title ascending, Created, State, Prio / Alpha printer|Old printer"
	)

	p.waitEvaluates("the list as it opens", portalListed, opened)
	p.waitEvaluates("its address", address, "#portal")

	p.submitSearch(portalWords, "printer")
	p.run("finished ones as well, by their titles", p.click(onlyOpen), p.click(`#table-portal th[data-sort="title"] .sort-toggle`))
	p.waitEvaluates("what was found", portalListed, found)
	p.waitEvaluates("its address", address, searched)

	p.reload()
	p.waitEvaluates("what was found, after a reload", portalListed, found)

	p.goToAddress("portal?mine=false&sort=contact&order=desc")
	p.waitEvaluates("a link to the organisation's tickets", portalListed,
		"3 tickets /  all open / Ticket#, Title, Contact descending, Created, State, Prio / Beta screen|Alpha printer|Gamma laptop")
	p.run("only his own", p.click(onlyMine))
	p.waitEvaluates("his own", portalListed, opened)
	p.waitEvaluates("their address", address, "#portal")

	p.goToAddress("portal?text=" + strings.Repeat("word+", 11))
	p.waitForText("#toast", "Invalid field(s)")
	p.waitEvaluates("the list after a search the server refuses", portalListed, opened)
	p.waitEvaluates("its address then", address, "#portal")
}

// What an address asks a customer's list for is shown once it is there to be shown,
// and not at all to somebody who has gone on to another screen by then, as the
// agents' is.
func TestACustomersListOnItsWayDoesNotComeOverTheScreenGoneOnTo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	p.run("to his account", p.openFromTheAccount("settings"))
	p.holdTheAnswerTo("GET /portal/tickets?")
	p.goToAddress("portal?text=printer")
	p.awaitTheHeldRequest()

	if view := p.shownView(); view != "settings" {
		t.Errorf("the list has not been answered yet, and the screen shown is %q", view)
	}

	p.run("on to the start", chromedp.Evaluate(`switchView('welcome')`, nil))
	p.answerTheHeldRequest()

	if view := p.shownView(); view != "welcome" {
		t.Errorf("the customer went on to the start before the list came, and the screen shown is %q", view)
	}
}

// A customer's list is turned and ordered on the server, a page at a time: the
// first of twenty-six titles stands on none of the pages the newest are on. It is
// read again as the customer comes back to it, with what was opened meanwhile.
func TestACustomersListIsPagedAndReadAgainOnArrival(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomer()

	p.makeThroughTheAPI(`for (let i = 1; i <= 26; i++) {
			await send('/portal/tickets', { title: 'Ticket ' + String(i).padStart(2, '0'), body: 'It broke.' });
		}`)
	p.run("open his tickets", p.click(`.tab[data-view="portal"]`))
	p.pagesOnTheServer(t, "#table-portal")

	const first = `document.querySelector('#table-portal td[data-column="title"]').textContent`

	p.waitEvaluates("the newest ticket", first, "Ticket 26")
	p.run("by their titles", p.click(`#table-portal th[data-sort="title"] .sort-toggle`))
	p.waitEvaluates("the first title of them all", first, "Ticket 01")

	p.run("go to his account", p.openFromTheAccount("settings"))

	var opened bool

	p.awaitJSON(`api('/portal/tickets', { method: 'POST', body: JSON.stringify({ title: 'Another', body: 'It broke.' }) })
		.then(() => true)`, &opened)
	p.run("and back", p.click(`.tab[data-view="portal"]`))
	p.waitEvaluates("the ticket opened meanwhile", first, "Another")
}

// A customer's ticket opens wherever its line is pressed, and marking words in the
// line to copy them opens nothing. When it was opened is said on one line however
// long the title beside it is, and folds before the table has to be scrolled for it.
func TestACustomersLineOpensItsTicketWhereverItIsPressed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()
	p.waitForText("#table-portal tbody", "Alpha printer")

	var marked string

	p.run("mark a title and let go of it", chromedp.Evaluate(`(() => {
		const title = document.querySelector('#table-portal tr:nth-child(2) td[data-column="title"]');
		getSelection().selectAllChildren(title);
		title.click();
		return String(getSelection());
	})()`, &marked))
	p.atRest()

	if marked != "Alpha printer" || p.visible("#portal-ticket") {
		t.Errorf("marking %q in a ticket's line opened the ticket", marked)
	}

	p.run("press its state", chromedp.Evaluate(`getSelection().removeAllRanges()`, nil),
		p.click(`#table-portal tr:nth-child(2) td[data-column="state"]`))
	p.waitForText("#portal-ticket-title", "Alpha printer")
	p.run("back to the list", p.click("#portal-ticket-close"))

	p.makeThroughTheAPI(`await send('/portal/tickets', { body: 'It is blue.',
		title: 'The projector in the large meeting room shows nothing but a blue screen and switches itself off after ten minutes' });`)
	p.waitForText("#table-portal tbody", "blue screen")

	var lines struct{ Wide, Narrow, Over int }

	// Narrow is as narrow as the table goes, a word to a line, and Over what of it
	// is past its box then.
	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-portal');
		const box = table.closest('.table-wrap');
		const taken = () => {
			const range = document.createRange();
			range.selectNodeContents(table.querySelector('td[data-column="created"]'));
			return range.getClientRects().length;
		};
		const wide = taken();

		table.style.width = 'min-content';
		box.style.width = Math.ceil(table.getBoundingClientRect().width) + 'px';
		table.style.width = '';

		return { Wide: wide, Narrow: taken(), Over: box.scrollWidth - box.clientWidth };
	})())`, &lines)

	if lines.Wide != 1 || lines.Narrow != 2 || lines.Over > 0 {
		t.Errorf("the day and time a ticket was opened take %d line(s) beside a long title, and %d in a box as narrow as the "+
			"table goes, which is %d pixels past it; want 1, and 2 with nothing past the box", lines.Wide, lines.Narrow, lines.Over)
	}
}

// On a telephone a customer's ticket is read down as an agent's is: its number and
// how urgent it is on a line, its title under them, and then whom it is for, when it
// was opened and where it stands - nothing of it, and nothing of the search over it,
// past the edge.
func TestOnATelephoneACustomersTicketIsReadDown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomerAmongColleagues()

	p.run("everybody's tickets, on a telephone", p.click(onlyMine),
		chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitForText("#table-portal tbody", "Dora Drake")

	type place struct{ Left, Right, Top, Bottom int }

	var seen struct {
		Window, Page, Box, Table int
		Cells                    map[string]place
		Search                   []place
		Contact, Created         string
		Lines                    int
	}

	p.evalJSON(`JSON.stringify((() => {
		const table = document.querySelector('#table-portal');
		const box = table.closest('.table-wrap');
		const row = table.querySelector('tr.opens');
		const at = (node) => {
			const { left, right, top, bottom } = node.getBoundingClientRect();
			return { Left: Math.floor(left), Right: Math.ceil(right), Top: Math.round(top), Bottom: Math.round(bottom) };
		};
		const before = (column) => getComputedStyle(row.querySelector('[data-column="' + column + '"]'), '::before').content.replaceAll('"', '');
		const day = document.createRange();
		day.selectNodeContents(row.querySelector('[data-column="created"]'));

		return {
			Window: document.documentElement.clientWidth, Page: document.documentElement.scrollWidth,
			Box: box.clientWidth, Table: box.scrollWidth,
			Cells: Object.fromEntries([...row.cells].map((cell) => [cell.dataset.column, at(cell)])),
			Search: [...document.querySelectorAll('#form-portal-filter :is([name="text"], button, .switch)')].map(at),
			Contact: before('contact'), Created: before('created'), Lines: day.getClientRects().length,
		};
	})())`, &seen)

	if seen.Page > seen.Window || seen.Table > seen.Box+1 {
		t.Errorf("on a telephone %d pixels wide the page is %d wide, and the list %d in a box of %d",
			seen.Window, seen.Page, seen.Table, seen.Box)
	}

	for column, at := range seen.Cells {
		if at.Left < 0 || at.Right > seen.Window || at.Right <= at.Left {
			t.Errorf("a ticket's %s stands from %d to %d on a telephone %d pixels wide", column, at.Left, at.Right, seen.Window)
		}
	}

	for _, at := range seen.Search {
		if at.Left < 0 || at.Right > seen.Window {
			t.Errorf("part of the search stands from %d to %d on a telephone %d pixels wide", at.Left, at.Right, seen.Window)
		}
	}

	number, priority, title, contact := seen.Cells["number"], seen.Cells["priority"], seen.Cells["title"], seen.Cells["contact"]
	if priority.Top >= number.Bottom || title.Top < number.Bottom || contact.Top < title.Bottom {
		t.Errorf("a ticket's number, priority, title and contact stand from %d, %d, %d and %d down; want the first two on a line "+
			"and the others under it", number.Top, priority.Top, title.Top, contact.Top)
	}

	if seen.Contact != "Contact: " || seen.Created != "Created: " || seen.Lines != 1 {
		t.Errorf("whom a ticket is for is told after %q, and when it was opened after %q over %d line(s); want their headings' "+
			"words, which stand over no column here, and a line for the day and time", seen.Contact, seen.Created, seen.Lines)
	}
}

// becomeCustomerAmongColleagues signs in to the portal as Carl, who sees what his
// colleague Dora asks as well, on the list of his tickets: his own a printer, a
// laptop and a printer long finished, and hers a screen, opened between them. The
// first printer was opened before them all and changed after them, answered and
// given a note for the agents.
func (p *page) becomeCustomerAmongColleagues() {
	p.t.Helper()

	p.makeThroughTheAPI(`const named = async (path, name) => (await api(path)).items.find((entry) => entry.name === name).id;
		const queueId = await named('/queues', 'Service Desk');
		const { id: organisationId } = await send('/organisations', { name: 'Harbourline' });
		const contactId = {};
		for (const [firstName, lastName, seesOrganisation] of [['Carl', 'Carter', true], ['Dora', 'Drake', false]]) {
			const { id } = await send('/contacts', { firstName, lastName, seesOrganisation, organisationId,
				email: firstName.toLowerCase() + '@example.com' });
			await api('/contacts/' + id + '/portal-access', { method: 'PUT', body: JSON.stringify({ password: 'initial-password-1' }) });
			contactId[firstName] = id;
		}
		const made = {};
		for (const [title, who, priority, state] of [['Alpha printer', 'Carl', '2-high', 'open'], ['Beta screen', 'Dora', '3-normal', 'new'],
			['Gamma laptop', 'Carl', '1-very-high', 'new'], ['Old printer', 'Carl', '4-low', 'closed']]) {
			made[title] = await send('/tickets', { title, queueId, contactId: contactId[who], body: 'It is broken.',
				priorityId: await named('/ticket-priorities', priority), stateId: await named('/ticket-states', state) });
		}
		const answers = '/tickets/' + made['Alpha printer'].id + '/articles';
		await send(answers, { body: 'Please try another cable.', customerVisible: true });
		await send(answers, { body: 'Probably the graphics card.' });`)
	p.enterThePortalAs("carl@example.com")
	p.run("open his tickets", p.click(`.tab[data-view="portal"]`), chromedp.WaitVisible("#table-portal", chromedp.ByID))
}
