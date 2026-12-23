//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Opening a ticket reads what is on its card: its line in the list and the
// counters on the bar stop calling it new at once, while the others stay new.
// What a colleague writes while the card is being filled is read by nobody yet,
// and neither is what a save on another screen fills it with again behind it.
func TestOpeningATicketReadsWhatItShows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)

	// The titles in the list that are marked as holding something new.
	const news = `[...document.querySelectorAll('#table-tickets tbody tr')]
		.filter((row) => row.querySelector('.unread-mark'))
		.map((row) => row.querySelector('td[data-column="title"]').textContent).join('|')`

	p.run("open the tickets of every team", p.openScreen("tickets"), p.click(`#ticket-teams [data-tickets="unfinished=true"]`))
	p.waitEvaluates("what is new", news, "Screen dark|Printer jams")

	// Two to read, and a third while the two are on their way to the card.
	p.colleagueWrites("Printer jams", "It still jams.")
	p.holdTheAnswerTo("/articles")
	p.pressRowOf("#table-tickets", "Printer jams")
	p.awaitTheHeldAnswer()
	p.colleagueWrites("Printer jams", "It jams for good.")
	p.answerTheHeldRequest()

	p.waitForText("#ticket-heading", "Printer jams")
	p.waitEvaluates("what came while it was opened", `document.querySelectorAll('#ticket-articles > li').length + ' shown, ' +
		[...document.querySelectorAll('#table-tickets tbody tr')].find((row) => row.textContent.includes('Printer jams'))
			.querySelector('.unread-mark')?.textContent + ' new'`, "2 shown, 1 new")

	p.run("open it again", chromedp.Evaluate(`void openTicket(openTicketShown.id)`, nil))
	p.waitEvaluates("the ticket read", news, "Screen dark")
	p.waitEvaluates("the counters after it", barCounts, "Mine 2, Watched 1 +1, Locked 1")

	p.run("look at the overview", p.openScreen("overview"))
	p.colleagueWrites("Printer jams", "And again.")

	var saved bool

	p.awaitJSON(`refreshAll().then(() => true)`, &saved)
	p.waitEvaluates("what is on its card behind another screen", barCounts, "Mine 2 +1, Watched 1 +1, Locked 1")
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
