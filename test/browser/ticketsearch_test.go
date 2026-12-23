//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// ticketWords is the box a word from a ticket is searched for in.
const ticketWords = `#form-ticket-filter [name="text"]`

// listedTitles reads the titles of the tickets listed, from the top.
const listedTitles = `[...document.querySelectorAll('#table-tickets td[data-column="title"]')]
	.map((cell) => cell.textContent).join('|')`

// The ticket list is searched by what its tickets say: words sent with Enter
// find the ticket that says them in an article, the box emptied brings back what
// the list opens with, and the priority's heading puts the most urgent first.
// Signing out leaves nothing of the search for whoever signs in next, as it
// leaves nothing of any form.
func TestTheTicketListIsSearchedByWhatTicketsSay(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const urgent = (await api('/ticket-priorities')).items.find((priority) => priority.name === '1-very-high');
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.',
			priorityId: urgent.id });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams on every page.' });
		const flooded = await send('/tickets', { title: 'Water in the cellar', queueId: desk.id,
			body: 'Somebody noticed a smell.' });
		await send('/tickets/' + flooded.id + '/articles', { body: 'The basement is flooded.' });`)

	const newestFirst = "Water in the cellar|Printer jams|Server down"

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("every ticket, the newest first", listedTitles, newestFirst)

	p.run("search for what a ticket says",
		chromedp.SendKeys(ticketWords, "basement"+kb.Enter, chromedp.ByQuery))
	p.waitEvaluates("the one that says it", listedTitles, "Water in the cellar")
	p.waitForText("#ticket-list-said", "Search result · 1 ticket")

	p.searchFor(ticketWords, "")
	p.waitEvaluates("every ticket back once the box is empty", listedTitles, newestFirst)

	p.run("order them by their urgency", p.click(`#table-tickets th[data-sort="priority"] .sort-toggle`))
	p.waitEvaluates("the most urgent first", listedTitles, "Server down|Printer jams|Water in the cellar")

	p.run("search with the criteria open, and narrow what was found", p.click("#ticket-search-more"),
		chromedp.SendKeys(ticketWords, "basement"+kb.Enter, chromedp.ByQuery))
	p.waitEvaluates("the one that says it again", listedTitles, "Water in the cellar")
	p.searchFor(`#form-ticket-narrow [name="q"]`, "cellar")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()

	type search struct {
		Words    string `json:"words"`
		Narrowed string `json:"narrowed"`
		Asked    string `json:"asked"`
		Ordered  bool   `json:"ordered"`
		Criteria bool   `json:"criteria"`
	}

	var left search

	p.evalJSON(`JSON.stringify({
		words: document.querySelector('#form-ticket-filter').elements.text.value,
		narrowed: document.querySelector('#form-ticket-narrow').elements.q.value,
		asked: ticketsAsked ?? '',
		ordered: pagerOf(document.querySelector('#table-tickets')).sort !== null,
		criteria: !document.querySelector('#ticket-search').hidden,
	})`, &left)

	if left != (search{}) {
		t.Errorf("after signing out and in, the ticket search still holds %+v", left)
	}
}

// Whatever else a ticket is found by waits folded away behind its button, and
// acts as it is chosen. What cannot be seen is not asked: with the criteria put
// away again, a ticket searched for is looked for among every ticket there is,
// and the criteria say so once they are back.
func TestATicketIsFoundByTheCriteriaInSight(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const urgent = (await api('/ticket-priorities')).items.find((priority) => priority.name === '1-very-high');
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.',
			priorityId: urgent.id });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams on every page.' });`)

	const priority = `#form-ticket-filter [name="priority"]`

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("both tickets", listedTitles, "Printer jams|Server down")

	if p.visible("#ticket-search") {
		t.Error("the search opens with every criterion in sight, over the tickets it is there to find")
	}

	p.run("ask for the criteria", p.click("#ticket-search-more"))
	p.waitShown("#ticket-search")

	if open := p.attr("#ticket-search-more", "aria-expanded"); open != "true" {
		t.Errorf("the criteria are open and their button says aria-expanded=%q", open)
	}

	p.run("the most urgent alone", p.chooseOptionByText(priority, "1 very high"))
	p.waitEvaluates("the urgent one", listedTitles, "Server down")

	p.run("put the criteria away and search for the other", p.click("#ticket-search-more"),
		chromedp.SendKeys(ticketWords, "jams"+kb.Enter, chromedp.ByQuery))
	p.waitEvaluates("the other one, whatever its priority", listedTitles, "Printer jams")

	if chosen := p.value(priority); chosen != "" {
		t.Errorf("the search went by its words alone, and the criteria put away still say priority %q", chosen)
	}

	p.run("ask for the criteria again, and for the urgent ones among those", p.click("#ticket-search-more"),
		p.chooseOptionByText(priority, "1 very high"))
	p.waitForText("#table-tickets tbody", "No tickets.")

	p.run("take every criterion back", p.click("#ticket-search-clear"))
	p.waitEvaluates("both tickets again", listedTitles, "Printer jams|Server down")

	if words, chosen := p.value(ticketWords), p.value(priority); words != "" || chosen != "" {
		t.Errorf("the criteria taken back still say %q and priority %q", words, chosen)
	}
}

// Words are looked for in the team that was chosen, its finished tickets among
// them, and the list says so and offers to look in every team instead. The words
// taken back, the team's own tickets are back. Until a team was chosen they are
// looked for in every one.
func TestWordsAreLookedForInTheTeamThatWasChosen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const printers = await send('/queues', { name: 'Printers', parentId: desk.id });
		const closed = (await api('/ticket-states')).items.find((state) => state.name === 'closed');
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.' });
		const old = await send('/tickets', { title: 'Printer gone', queueId: printers.id, body: 'It answers no more.' });
		await api('/tickets/' + old.id, { method: 'PUT', body: JSON.stringify({ stateId: closed.id }) });
		await send('/tickets', { title: 'Printer jams', queueId: printers.id, body: 'It answers with paper.' });
		await send('/tickets', { title: 'Toner low', queueId: printers.id, body: 'It is low.' });`)

	const (
		wider = "#ticket-search-wider"
		all   = "Printer jams|Printer gone|Server down"
	)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#ticket-list-said", "All teams · 3 tickets")

	p.submitSearch(ticketWords, "answers")
	p.waitEvaluates("no team chosen, so what any of them says", listedTitles, all)

	if p.visible(wider) {
		t.Error("the words were looked for in every team, and the list offers to look in every team")
	}

	p.pickTeam("Printers")
	p.waitEvaluates("what is to do with the printers", listedTitles, "Toner low|Printer jams")

	p.submitSearch(ticketWords, "answers")
	p.waitEvaluates("what the printers' tickets say, the finished one's included", listedTitles, "Printer jams|Printer gone")
	p.waitForText("#ticket-list-said", "Search result · Service Desk › Printers · 2 tickets")
	p.waitEvaluates("the team still marked", teamMarked, "Printers")

	p.run("look in every team instead", p.click(wider))
	p.waitEvaluates("what any team says", listedTitles, all)
	p.waitForText("#ticket-list-said", "Search result · 3 tickets")
	p.waitEvaluates("every team marked", teamMarked, "All teams")

	if p.visible(wider) {
		t.Error("the words are looked for in every team now, and the list still offers it")
	}

	// The button that was pressed has gone, and the focus with it if nothing takes it.
	p.waitEvaluates("the focus on what the button changed", `document.activeElement.id`, "ticket-list-title")

	p.pickTeam("Printers")
	p.submitSearch(ticketWords, "answers")
	p.waitEvaluates("what the printers' tickets say again", listedTitles, "Printer jams|Printer gone")

	p.searchFor(ticketWords, "")
	p.waitEvaluates("the team's own tickets once the box is empty", listedTitles, "Toner low|Printer jams")
	p.waitForText("#ticket-list-said", "Service Desk › Printers · 2 tickets")
}
