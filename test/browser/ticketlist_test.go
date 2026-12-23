//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// The list's own filter narrows whatever the list shows, and asks for nothing
// where it asks for what has been ruled out already: a ticket cannot be locked
// among the free ones. It goes once the list is asked for something else.
func TestTheListsFilterNarrowsWhatItShows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.' });
		const taken = await send('/tickets', { title: 'Screen dark', queueId: desk.id, body: 'It stays dark.' });
		await api('/tickets/' + taken.id, { method: 'PUT', body: JSON.stringify({ locked: true }) });`)

	const only = `#form-ticket-narrow [name="only"]`

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("both tickets", listedTitles, "Screen dark|Server down")

	p.run("the locked ones", p.chooseOptionByText(only, "locked ones"))
	p.waitEvaluates("the locked one", listedTitles, "Screen dark")
	p.waitForText("#ticket-list-said", "All teams · 1 ticket")

	p.run("ask the search for the free ones", p.click("#ticket-search-more"),
		p.chooseOptionByText(`#form-ticket-filter [name="locked"]`, "free"))
	p.waitForText("#table-tickets tbody", "No tickets.")

	if narrowed := p.value(only); narrowed != "locked=true" {
		t.Errorf("a criterion was chosen, and the list's own filter went from the locked ones to %q", narrowed)
	}

	p.run("the filter back to all of them", p.chooseOption(only, ""))
	p.waitEvaluates("the free one", listedTitles, "Server down")

	p.run("the ones in the agent's work", p.chooseOptionByText(only, "in work by me"))
	p.waitForText("#table-tickets tbody", "No tickets.")
	p.pickTeam("All teams")
	p.waitEvaluates("both tickets again", listedTitles, "Screen dark|Server down")

	if narrowed := p.value(only); narrowed != "" {
		t.Errorf("the list was asked for all teams, and its filter still holds it to %q", narrowed)
	}
}

// A ticket nobody has to do anything about any more stands paler in the list than
// one somebody has, where a search finds both: read across, and read down as a
// telephone shows it.
func TestAFinishedTicketStandsPalerInTheList(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const closed = (await api('/ticket-states')).items.find((state) => state.name === 'closed');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		const gone = await send('/tickets', { title: 'Printer gone', queueId: desk.id, body: 'It is gone.' });
		await api('/tickets/' + gone.id, { method: 'PUT', body: JSON.stringify({ stateId: closed.id }) });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.submitSearch(ticketWords, "printer")

	const titles = `(() => {
		const pale = getComputedStyle(document.querySelector('#ticket-list-said')).color;
		return [...document.querySelectorAll('#table-tickets td[data-column="title"]')]
			.map((title) => title.textContent + (getComputedStyle(title).color === pale ? ', paler' : '')).join('|');
	})()`

	p.waitEvaluates("the finished one paler", titles, "Printer gone, paler|Printer jams")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitEvaluates("the finished one paler on a telephone", titles, "Printer gone, paler|Printer jams")
}

// A ticket's line opens it wherever it is pressed, and leaves words marked in it
// to be copied: marking them ends with a press as well.
func TestATicketsLineOpensItWhereverItIsPressed(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the ticket", listedTitles, "Printer jams")

	var marked string

	p.run("mark its title and let go of it", chromedp.Evaluate(`(() => {
		const title = document.querySelector('#table-tickets td[data-column="title"]');
		getSelection().selectAllChildren(title);
		title.click();
		return String(getSelection());
	})()`, &marked))
	p.atRest()

	if marked != "Printer jams" || p.visible("#ticket-detail") {
		t.Errorf("marking %q in a ticket's line opened the ticket", marked)
	}

	p.run("press its team", chromedp.Evaluate(`getSelection().removeAllRanges()`, nil),
		p.click(`#table-tickets td[data-column="queue"]`))
	p.waitShown("#ticket-detail")
	p.waitForText("#ticket-heading", "Printer jams")
}

// The line says at a glance what the agent has not read, watches, and may not
// take: a colleague's two articles count as unread in the list and none once
// they are read, a ticket watched carries the eye, and one that is locked its
// lock - each with the words a screen reader is told.
func TestATicketsLineSaysWhatIsUnreadWatchedAndLocked(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const ticket = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets/' + ticket.id + '/articles', { body: 'It still jams.' });
		await api('/tickets/' + ticket.id, { method: 'PUT', body: JSON.stringify({ locked: true }) });`)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	// What each of the line's signs says, by its column.
	const signs = `['unread', 'watching', 'locked'].map((column) => document
		.querySelector('#table-tickets td[data-column="' + column + '"] [role="img"]')?.getAttribute('aria-label') ?? '')
		.join('|')`

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("a colleague's articles unread", signs, "2 unread articles||locked")

	var done bool

	p.awaitJSON(`(async () => {
		const [ticket] = (await api('/tickets')).items;
		await api('/tickets/' + ticket.id + '/watch', { method: 'PUT' });
		await api('/tickets/' + ticket.id + '/read', { method: 'PUT', body: '{}' });
		await loadTicketPage();
		return true;
	})()`, &done)
	p.waitEvaluates("read and watched", signs, "|You watch it|locked")
}

// The list is read as somebody arrives on it: what a colleague did while another
// screen was open is there, although nothing told the list while it was put away.
func TestTheTicketListIsReadAsSomebodyArrivesOnIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the ticket", listedTitles, "Printer jams")
	p.run("go to the customers", p.openScreen("customers"))
	p.tellTheListNothing()

	var opened bool

	p.awaitJSON(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await api('/tickets', { method: 'POST',
			body: JSON.stringify({ title: 'Server down', queueId: desk.id, body: 'Nothing answers.' }) });
		return true;
	})()`, &opened)

	p.run("and back", p.openScreen("tickets"))
	p.waitEvaluates("the ticket opened meanwhile", listedTitles, "Server down|Printer jams")
}

// tellTheListNothing keeps the page from reading its ticket list again because
// tickets changed, as it does a moment after each change: a case asking what
// something else reads, or draws, would be answered by that instead.
func (p *page) tellTheListNothing() {
	p.t.Helper()

	p.run("tell the list nothing", chromedp.Evaluate(`void (window.ticketListChanged = () => {})`, nil))
}

// The list draws itself again whenever tickets change, and whoever goes through
// it by the keyboard stays where they are: on the ticket they had reached, and on
// the team. Drawn anew, a button takes the focus with it, and the next Tab would
// start at the top of the page.
func TestTheKeyboardKeepsItsPlaceInATicketListDrawnAgain(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the ticket", listedTitles, "Printer jams")

	const held = `(() => {
		const on = document.activeElement;
		return on.closest('tr')?.querySelector('[data-column="title"]').textContent
			?? on.querySelector('.lane-name')?.textContent ?? on.tagName;
	})()`

	openAnother := func(title string) {
		var opened bool

		p.awaitJSON(`(async () => {
			const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
			await api('/tickets', { method: 'POST',
				body: JSON.stringify({ title: '`+title+`', queueId: desk.id, body: 'It is.' }) });
			return true;
		})()`, &opened)
	}

	p.run("reach the ticket", chromedp.Evaluate(`document.querySelector('#table-tickets [data-ticket]').focus()`, nil))
	openAnother("Server down")
	p.waitEvaluates("a ticket put in above it", listedTitles, "Server down|Printer jams")
	p.waitEvaluates("the ticket reached", held, "Printer jams")

	p.run("reach the desk", chromedp.Evaluate(`[...document.querySelectorAll('#ticket-teams .lane-pick')]
		.find((pick) => pick.textContent.startsWith('Service Desk')).focus()`, nil))
	openAnother("Screen dark")
	p.waitEvaluates("the teams counted again", teamsInSight,
		"My teams 0 | 0, All teams 3 | 3, Junk 0 | 0, Service Desk 3 | 3, Monitoring 0 | 0")
	p.waitEvaluates("the team reached", held, "Service Desk")
}
