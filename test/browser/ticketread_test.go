//go:build browser

package browser

import "testing"

// ticketCards says of each article of the open ticket whether its card is out, and
// whether it is marked as one the reader has yet to read.
const ticketCards = `[...document.querySelectorAll('#ticket-articles > li')].map((card) =>
	(card.querySelector('details').open ? 'open' : 'folded') + (card.querySelector('.unread-mark') ? ' unread' : '')).join(', ')`

// ticketNews are the tickets of the list that hold something new, with how much.
const ticketNews = `[...document.querySelectorAll('#table-tickets tbody tr')].filter((row) => row.querySelector('.unread-mark'))
	.map((row) => row.querySelector('td[data-column="title"]').textContent + ' ' + row.querySelector('.unread-mark').textContent).join('|')`

// An article is read as its card is opened: the first of a ticket with the ticket - at
// once, not when the ticket's links have come as well - and each of the others as its
// heading is pressed. With the last of them the ticket's line in the list and the
// counters on the bar stop calling it new. What a colleague writes while the ticket is
// being opened is read by nobody yet, and neither is what they write once the reader has
// gone on to another screen.
func TestAnArticleIsReadAsItsCardIsOpened(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)

	p.run("open the tickets of every team", p.openScreen("tickets"), p.click(`#ticket-teams [data-tickets="unfinished=true"]`))
	p.waitEvaluates("what is new", ticketNews, "Screen dark 1|Printer jams 1")

	// Two to read, and a third while the two are on their way to the card.
	p.colleagueWrites("Printer jams", "It still jams.")
	p.holdTheAnswerTo("/articles")
	p.pressRowOf("#table-tickets", "Printer jams")
	p.awaitTheHeldAnswer()
	p.colleagueWrites("Printer jams", "It jams for good.")
	p.answerTheHeldRequest()

	p.waitForText("#ticket-heading", "Printer jams")
	p.waitEvaluates("what is shown of it", ticketCards, "open, folded unread")
	p.run("back to the list", p.click("#ticket-close"))
	p.waitEvaluates("what is still to be read", ticketNews, "Screen dark 1|Printer jams 2")

	p.holdTheAnswerTo("/links?")
	p.openTicketTitled("Screen dark")
	p.awaitTheHeldRequest()
	p.waitEvaluates("the counters while its links are still to come", barCounts, "Mine 2 +1, Watched 1, Locked 1")
	p.answerTheHeldRequest()

	p.openTicketTitled("Printer jams")
	p.waitEvaluates("the ticket opened again", ticketCards, "open, folded unread, folded unread")
	p.run("open the second article", p.click("#ticket-articles > li:nth-child(2) summary"))
	p.waitEvaluates("the second article read", ticketCards, "open, open, folded unread")
	p.atRest()
	p.waitEvaluates("the counters with one left to read", barCounts, "Mine 2 +1, Watched 1, Locked 1")
	p.run("open the last", p.click("#ticket-articles > li:last-child summary"))
	p.waitEvaluates("the counters with nothing left to read", barCounts, "Mine 2, Watched 1, Locked 1")
	p.waitEvaluates("everything read", ticketCards, "open, open, open")
	p.run("back to the list again", p.click("#ticket-close"))
	p.waitEvaluates("nothing new", ticketNews, "")

	p.run("look at the overview", p.openScreen("overview"))
	p.colleagueWrites("Printer jams", "And again.")

	var saved bool

	p.awaitJSON(`refreshAll().then(() => true)`, &saved)
	p.waitEvaluates("what was written behind another screen", barCounts, "Mine 2 +1, Watched 1, Locked 1")
}

// An article the bar shows because it is unread stays on show once it is opened. The rest
// of a ticket is marked read with one press, which is offered while something in it is
// not: what the bar had left out as well, and with nothing left to ask for the bar no
// longer asks for what is unread. Nothing is read of a ticket whose conversation is folded
// away, whichever of its articles would stand open in it - here the newest, for a reader
// who has the newest on top.
func TestATicketIsMarkedReadWithOnePress(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)
	p.colleagueWrites("Printer jams", "It still jams.")
	p.colleagueWrites("Printer jams", "It jams for good.")

	const everyArticle, unread = "#ticket-conversation [data-read-all]", `#form-ticket-conversation [name="unread"]`

	p.openTicketTitled("Printer jams")
	p.waitEvaluates("the ticket opened", ticketCards, "open, folded unread, folded unread")
	p.run("only what is unread", p.click(unread))
	p.waitForText("#ticket-conversation .conversation-count", "(2 of 3)")
	p.run("open one of it", p.click("#ticket-articles > li:nth-child(2) summary"))
	p.waitEvaluates("the one opened", ticketCards+` + ' ' + document.querySelector('#ticket-articles > li:nth-child(2)').hidden`,
		"open, open, folded unread false")
	p.run("mark everything read", p.click(everyArticle))
	p.waitEvaluates("the counters", barCounts, "Mine 2, Watched 1 +1, Locked 1")
	p.waitEvaluates("everything marked", ticketCards, "open, open, folded")
	p.waitEvaluates("the bar", `[document.querySelector('#ticket-conversation .conversation-count').textContent,
		document.querySelector('`+unread+`').checked, document.querySelector('`+everyArticle+`').hidden,
		'fold' in document.activeElement.dataset].join(' ')`, "(3) false true true")

	p.run("the newest on top", p.click("#ticket-conversation [data-order]"))
	p.run("fold the conversation away", p.click("#ticket-conversation > summary"))
	p.colleagueWrites("Server down", "It is down for good.")
	p.openTicketTitled("Server down")
	p.waitEvaluates("a ticket opened with its conversation folded away", ticketCards, "open unread, folded")
	p.atRest()
	p.waitEvaluates("the counters", barCounts, "Mine 2 +1, Watched 1 +1, Locked 1 +1")
	p.run("unfold the conversation", p.click("#ticket-conversation > summary"))
	p.waitEvaluates("what stands open in it", ticketCards, "open, folded")
	p.waitEvaluates("the counters once it was read", barCounts, "Mine 2, Watched 1 +1, Locked 1")
}

// colleagueWrites has the administrator write in a ticket while an agent is
// signed in, by the token readyCountedAgent left in the page.
func (p *page) colleagueWrites(title, body string) {
	p.t.Helper()

	var written bool

	p.awaitJSON(`(async () => {
		const asThem = (path, options = {}) => fetch('/api/v1' + path, { ...options, credentials: 'omit',
			headers: { Authorization: 'Bearer ' + window.colleague, 'Content-Type': 'application/json' } }).then((res) => res.json());
		const [ticket] = (await asThem('/tickets?q=' + encodeURIComponent(`+jsString(title)+`))).data.items;
		const answer = await asThem('/tickets/' + ticket.id + '/articles',
			{ method: 'POST', body: JSON.stringify({ body: `+jsString(body)+` }) });
		return Boolean(answer.data?.id);
	})()`, &written)

	if !written {
		p.t.Fatalf("nobody wrote %q in %q", body, title)
	}
}
