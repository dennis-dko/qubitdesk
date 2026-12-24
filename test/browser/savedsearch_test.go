//go:build browser

package browser

import (
	"maps"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// A search is kept from what the list shows - its words, the list's own filter
// and its order - and run again from where the kept ones stand, which says that
// the list is showing it. One let go of is gone, and signing out leaves none of
// them for whoever signs in next.
func TestASearchIsSavedAndRunAgainFromTheTicketList(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const copier = await send('/tickets', { title: 'Copier', queueId: desk.id, body: 'The paper is gone.' });
		await api('/tickets/' + copier.id, { method: 'PUT', body: JSON.stringify({ locked: true }) });
		await send('/tickets', { title: 'Scanner blank', queueId: desk.id, body: 'The paper comes out blank.' });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'It is stuck.' });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'The paper jams.' });
		await send('/tickets', { title: 'Server down', queueId: desk.id, body: 'Nothing answers.' });
		await send('/me/ticket-searches', { name: 'Servers', query: 'text=server' });`)

	const (
		narrow = `#form-ticket-narrow [name="q"]`
		only   = `#form-ticket-narrow [name="only"]`
		lock   = `#form-ticket-filter [name="locked"]`
	)

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("every ticket", listedTitles, "Server down|Printer jams|Paper stuck|Scanner blank|Copier")

	p.run("search for paper, by title", chromedp.SendKeys(ticketWords, "paper"+kb.Enter, chromedp.ByQuery),
		p.click(`#table-tickets th[data-sort="title"] .sort-toggle`))
	p.waitEvaluates("what is about paper, by title", listedTitles, "Copier|Paper stuck|Printer jams|Scanner blank")
	p.searchFor(narrow, "p")
	p.waitEvaluates("those with a p in their title", listedTitles, "Copier|Paper stuck|Printer jams")
	p.run("and only the free ones", p.chooseOption(only, "locked=false"))
	p.waitEvaluates("the free ones among them", listedTitles, "Paper stuck|Printer jams")

	p.keepWhatIsListed("Paper", false)
	p.waitForText("#ticket-list-said", "Paper · 2 tickets")

	if marked := p.text(`#ticket-saved [aria-current="true"]`); marked != "Paper" {
		t.Errorf("the list shows the search just kept, and %q is marked as what it shows", marked)
	}

	// At rest between the two: the rows that come give the columns other widths,
	// and a press meant for a heading goes to where the heading stood before them.
	p.run("ask for everything again", p.click("#ticket-search-clear"))
	p.atRest()
	p.run("the newest first", p.click(`#table-tickets th[data-sort="age"] .sort-toggle`))
	p.waitEvaluates("every ticket again", listedTitles, "Server down|Printer jams|Paper stuck|Scanner blank|Copier")

	p.run("run the kept search", p.click(savedSearch("text=paper")+" .lane-pick"))
	p.waitEvaluates("what was kept, in its order", listedTitles, "Paper stuck|Printer jams")

	if words, narrowed, free := p.value(ticketWords), p.value(narrow), p.value(lock); words != "paper" ||
		narrowed != "p" || free != "false" {
		t.Errorf("the kept search put %q and the lock %q into the search and %q into the list's filter; "+
			"want paper, false and p", words, free, narrowed)
	}

	p.run("let it go", p.click(savedSearch("text=paper")+` [data-action="delete"]`), p.click(".confirm-card .confirm-proceed"))
	p.waitForText("#toast", "Saved search deleted.")
	p.waitForText("#ticket-list-said", "Search result · 2 tickets")

	if left := p.count(savedSearch("text=paper")); left != 0 {
		t.Error("the search was let go of, and it is still offered")
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	type kept struct {
		Listed int `json:"listed"`
		Cached int `json:"cached"`
	}

	var left kept

	p.evalJSON(`JSON.stringify({ listed: document.querySelectorAll('#ticket-saved > *').length,
		cached: cache.savedSearches.length })`, &left)

	if left != (kept{}) {
		t.Errorf("after signing out the kept searches are still in the page: %+v", left)
	}
}

// A search kept under a name the agent keeps one by already takes that one's
// place. The one the list was asked by is refined and saved without a question;
// any other is asked about first, whatever its name's case, because what it
// found is gone afterwards.
func TestASearchSavedUnderAKeptNameTakesItsPlace(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'It is stuck.' });
		await send('/me/ticket-searches', { name: 'Printers', query: 'text=printer' });
		await send('/me/ticket-searches', { name: 'Paper', query: 'text=paper' });`)

	// What each of the agent's searches finds, by its name.
	kept := func() map[string]string {
		var found map[string]string

		p.awaitJSON(`(async () => Object.fromEntries((await api('/me/ticket-searches')).items
			.filter((search) => search.mine && search.name !== 'Ticket Substitute')
			.map((search) => [search.name, search.query])))()`, &found)

		return found
	}

	p.run("open the tickets", p.openScreen("tickets"))
	p.run("run the printers", p.click(savedSearch("text=printer")+" .lane-pick"))
	p.waitEvaluates("the printer", listedTitles, "Printer jams")
	p.run("ask for what is still to do among them", p.click("#ticket-search-more"),
		p.click(`#form-ticket-filter [name="unfinished"]`))
	p.waitForText("#ticket-list-said", "Search result · 1 ticket")

	p.run("keep it", p.click("#ticket-saved-new"))
	p.waitShown("#form-ticket-saved")

	if name := p.value(`#form-ticket-saved [name="name"]`); name != "Printers" {
		t.Errorf("a kept search was refined, and its window offers the name %q; want its own", name)
	}

	p.run("under its own name", p.click(`#form-ticket-saved button[type="submit"]`))
	p.waitGone("#form-ticket-saved")

	refined := kept()
	if len(refined) != 2 || !strings.Contains(refined["Printers"], "unfinished=true") {
		t.Errorf("the refined search was kept as %v; want it in the place of the one it came from", refined)
	}

	p.run("keep it under the other's name", p.click("#ticket-saved-new"))
	p.waitShown("#form-ticket-saved")
	p.run("type it", chromedp.SendKeys(`#form-ticket-saved [name="name"]`, "paper", chromedp.ByQuery),
		p.click(`#form-ticket-saved button[type="submit"]`))
	p.waitForText(".confirm-card", `You have a search called "Paper" already.`)
	p.run("think better of it", p.click(".confirm-card button.secondary"))
	p.waitGone(".confirm-card")

	if asked := kept(); !maps.Equal(asked, refined) {
		t.Errorf("the question was answered no, and the searches went from %v to %v", refined, asked)
	}

	p.run("and do it after all", p.click(`#form-ticket-saved button[type="submit"]`),
		p.click(".confirm-card .confirm-proceed"))
	p.waitGone("#form-ticket-saved")

	if replaced := kept(); len(replaced) != 2 || replaced["paper"] != refined["Printers"] {
		t.Errorf("the search saved in the other's place leaves %v; want two, both finding %q", replaced, refined["Printers"])
	}
}

// savedSearch is where one of the agent's own kept searches stands, by a part of
// what it asks for: what runs it, and what can be done to it behind its ⋯.
func savedSearch(asking string) string {
	return `#ticket-saved .lane-row:has([data-tickets*="` + asking + `"])`
}

// keepWhatIsListed keeps what the ticket list shows under a name of its own, for
// every agent or not, through the window beside the criteria.
func (p *page) keepWhatIsListed(name string, shared bool) {
	p.t.Helper()

	if !p.visible("#ticket-search") {
		p.run("ask for the criteria", p.click("#ticket-search-more"))
	}

	p.run("keep what is listed", p.click("#ticket-saved-new"))
	p.waitShown("#form-ticket-saved")
	p.run("call it "+name, chromedp.SendKeys(`#form-ticket-saved [name="name"]`, name, chromedp.ByQuery))

	if shared {
		p.run("share it", p.click(`#form-ticket-saved [name="shared"]`))
	}

	p.run("save it", p.click(`#form-ticket-saved button[type="submit"]`))
	p.waitForText("#toast", "Search saved.")
	p.waitGone("#form-ticket-saved")
}
