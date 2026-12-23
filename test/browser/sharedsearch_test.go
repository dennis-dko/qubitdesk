//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A search kept with its switch on is shared: another agent is offered it under
// its owner's name, to run and with nothing that could be done to it. Its owner
// calls it something else, or stops sharing it, in the window it was kept in,
// and what it finds stays as it is.
func TestASearchSharedFromTheTicketListIsOfferedToTheOtherAgents(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'It is stuck.' });`)

	p.run("open the tickets", p.openScreen("tickets"))
	p.submitSearch(ticketWords, "jams")
	p.waitEvaluates("the jammed one", listedTitles, "Printer jams")
	p.keepWhatIsListed("Jams", true)

	const own = `.lane-pick .lane-count`

	if said := p.text(savedSearch("text=jams") + " " + own); said != "shared" {
		t.Errorf("beside a search shared with every agent its owner reads %q", said)
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	// The searches the other agents share include Ticket Substitute, which an
	// installation shares in the built-in administrator's name from its first
	// day; what is asked here is that the one this case shared is offered too.
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("the shared search offered under its owner's name",
		`[...document.querySelectorAll('#ticket-saved .lane-name')].map((name) => name.textContent)
			.filter((name) => !name.endsWith(': Ticket Substitute')).join('|')`, "Shared by System Administrator: Jams")

	if offered := p.count("#ticket-saved .row-more"); offered != 0 {
		t.Errorf("%d of the other agents' searches offer something to do to them; want them to be run and nothing else",
			offered)
	}

	p.run("run it", p.click(`#ticket-saved [data-tickets*="text=jams"]`))
	p.waitEvaluates("what it finds for this agent", listedTitles, "Printer jams")
	p.waitForText("#ticket-list-said", "Jams · 1 ticket")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()

	p.run("open the tickets", p.openScreen("tickets"))
	p.run("run the search, and open it to change it", p.click(savedSearch("text=jams")+" .lane-pick"),
		p.click(savedSearch("text=jams")+` [data-action="edit"]`))
	p.waitForText("#ticket-saved-form-title", "Change the saved search")
	p.run("call it differently, and keep it", chromedp.SendKeys(`#form-ticket-saved [name="name"]`, "Printers", chromedp.ByQuery),
		p.click(`#form-ticket-saved [name="shared"]`), p.click(`#form-ticket-saved button[type="submit"]`))
	p.waitGone("#form-ticket-saved")
	p.waitForText("#ticket-saved", "Printers")
	p.waitEvaluates("the search the list shows still marked, under its other name",
		`document.querySelector('#ticket-saved [aria-current="true"] .lane-name')?.textContent ?? ''`, "Printers")

	type search struct {
		Name   string `json:"name"`
		Query  string `json:"query"`
		Shared bool   `json:"shared"`
	}

	var kept []search

	p.awaitJSON(`(async () => (await api('/me/ticket-searches')).items
		.filter((search) => search.name !== 'Ticket Substitute')
		.map(({ name, query, shared }) => ({ name, query, shared })))()`, &kept)

	if want := (search{Name: "Printers", Query: "text=jams&sort=created"}); len(kept) != 1 || kept[0] != want {
		t.Errorf("the search was called something else and no longer shared, and is kept as %+v; want %+v", kept, want)
	}

	if left := p.count(savedSearch("text=jams") + " " + own); left != 0 {
		t.Error("the search is no longer shared, and its owner still reads that it is")
	}
}
