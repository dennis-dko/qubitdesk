//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

const barSearch = `#form-quick-search [name="words"]`

// whatTheBarSearches is what the search on the bar looks through: what its field and the
// mark in it say, and every kind of record there is a choice of, the one it is marked.
const whatTheBarSearches = `(() => {
	const form = document.querySelector('#form-quick-search');
	if (!form.checkVisibility()) return 'nothing';

	const { words } = form.elements;
	const mark = form.querySelector('#search-in');
	const choice = mark.checkVisibility()
		? mark.getAttribute('aria-label') + ' | ' + [...form.querySelectorAll('[role="menuitemradio"]')]
			.map((line) => (line.getAttribute('aria-checked') === 'true' ? '*' : '') + line.textContent.trim()).join(', ')
		: 'no choice';

	return [words.placeholder, words.getAttribute('aria-label'), choice].join(' | ');
})()`

// aRecordOfTheHarbour makes a record of the harbour of every kind, and one of the airport
// beside each that a search for the harbour leaves out.
const aRecordOfTheHarbour = makeAPlace + `
	const misc = (await api('/faq/categories')).items[0];
	for (const at of ['Harbour', 'Airport']) {
		await openTicketCalled(at + ' printer');
		await makeAPlace(at + ' office');
		await send('/organisations', { name: at + ' Logistics' });
		await send('/contacts', { name: at + ' Pilot' });
		await send('/faq/articles', { categoryId: misc.id, title: at + ' network', body: 'Plug it in again.' });
		await send('/changes', { title: at + ' switch' });
	}`

// foundIn is what a list shows, by the two words each of those records is called.
func foundIn(table string) string {
	return `[...document.querySelectorAll('` + table + ` tbody tr')].map((row) =>
		row.textContent.match(/(Harbour|Airport) ?(printer|office|Logistics|Pilot|network|switch)/)?.slice(1).join(' ')
			?? row.textContent.trim()).join(', ')`
}

// The bar looks through what the place on show keeps, at a place that keeps none through
// the tickets, and shows what it found there: its words stand in the place's own search
// afterwards, where they can be changed, and the bar's field is free for the next ones.
func TestTheBarSearchesWhatThePlaceOnShowKeeps(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aRecordOfTheHarbour)

	const (
		choice       = "Tickets, Assets, Organisations, Contacts, FAQ, Changes"
		ticketSearch = `#form-ticket-filter [name="text"]`
	)

	for _, at := range []struct{ view, looks, lands, field, table, finds string }{
		{"overview", "Tickets", "tickets", ticketSearch, "#table-tickets", "Harbour printer"},
		{"assets", "Assets", "assets", assetSearch, "#table-asset", "Harbour office"},
		{"customers", "Organisations", "customers", customerSearch, "#table-organisation", "Harbour Logistics"},
		{"faq", "FAQ", "faq", `#form-faq-search [name="q"]`, "#table-faq", "Harbour network"},
		{"changes", "Changes", "changes", changeSearch, "#table-change", "Harbour switch"},
		{"tickets", "Tickets", "tickets", ticketSearch, "#table-tickets", "Harbour printer"},
	} {
		p.run("go to "+at.view, p.openScreen(at.view))
		p.waitEvaluates("what the bar looks through at "+at.view, whatTheBarSearches, fmt.Sprintf(
			"Search %[1]s | Search %[1]s | Search in: %[1]s | %[2]s", at.looks, strings.Replace(choice, at.looks, "*"+at.looks, 1)))

		p.run("look for the harbour", chromedp.SendKeys(barSearch, "harbour"+kb.Enter, chromedp.ByQuery))
		p.waitEvaluates("what was found from "+at.view, foundIn(at.table), at.finds)

		if view, said, left := p.currentView(), p.value(at.field), p.value(barSearch); view != at.lands || said != "harbour" || left != "" {
			t.Errorf("looked for from %s, the harbour was found at %q, with %q in the search there and %q left on the bar",
				at.view, view, said, left)
		}
	}

	// In another language with the rest of the page, not only once everything has been
	// loaded again.
	p.holdTheAnswerTo("GET /me")
	p.run("switch to German", p.chooseOption("#language-picker", "de"), saveTheAppearance())
	p.awaitTheHeldRequest()
	p.waitEvaluates("what the bar looks through in German", whatTheBarSearches,
		"Tickets durchsuchen | Tickets durchsuchen | Suchen in: Tickets | *Tickets, Assets, Organisationen, Kontakte, FAQ, Changes")
	p.answerTheHeldRequest()
}

// The bar looks through everything there is of a kind, whatever its list was narrowed to
// before: another team's tickets, the assets of one class, the articles of one category, the
// changes in one state, or the contacts of the organisations over them and what either's filter
// leaves. The list is asked for once, and again for the same words, which may find more by then.
func TestTheBarSearchesPastWhatTheListWasNarrowedTo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aRecordOfTheHarbour)
	p.recordWhatIsAsked()

	search := func(table, path, finds string) {
		t.Helper()

		p.atRest()
		p.whatWasAsked()
		p.submitSearch(barSearch, "harbour")
		p.waitEvaluates("what was found", foundIn(table), finds)
		p.atRest()

		var asked []string

		for _, request := range p.whatWasAsked() {
			if strings.Contains(request.URL, path+"?") && strings.Contains(request.URL, "=harbour") {
				asked = append(asked, request.URL)
			}
		}

		if len(asked) != 1 {
			t.Errorf("one search on the bar asked for %s %d times: %q", path, len(asked), asked)
		}
	}

	p.run("the tickets of another team", chromedp.Evaluate(
		`openTicketList('queue=' + cache.ticketQueues.find((queue) => queue.name === 'Junk').id)`, nil))
	p.waitForText("#ticket-list-said", "Junk · 0 tickets")
	search("#table-tickets", "/tickets", "Harbour printer")

	// A colleague adds one, which nothing on the page has read yet.
	p.makeThroughTheAPI(makeAPlace + `await openTicketCalled('Harbour switch'); return true;`)
	search("#table-tickets", "/tickets", "Harbour switch, Harbour printer")

	p.run("the assets of another class", p.openScreen("assets"))
	p.pickAssets("Computer")
	p.waitForText("#asset-list-card .list-said", "Computer · 0 assets")
	search("#table-asset", "/cmdb/items", "Harbour office")

	p.makeThroughTheAPI(makeAPlace + `await makeAPlace('Harbour network'); return true;`)
	search("#table-asset", "/cmdb/items", "Harbour network, Harbour office")
	p.waitEvaluates("how many assets are of each class by then", besideTheAssets,
		"Overview 3 | All in use 3 | Building 0 | Computer 0 | Hardware 0 | Location 3 | Network 0 | Room 0 | Software 0")

	p.makeThroughTheAPI(`await send('/faq/categories', { name: 'Printers' });`)
	p.run("the articles of another category", p.openScreen("faq"))
	p.pickBeside(faqPicks, "Printers")
	p.waitForText("#faq-list-card .list-said", "Printers · 0 articles")
	search("#table-faq", "/faq/articles", "Harbour network")

	p.makeThroughTheAPI(`const printers = (await api('/faq/categories')).items.find(({ name }) => name === 'Printers');
		await send('/faq/articles', { categoryId: printers.id, title: 'Harbour printer', body: 'Turn it on.' }); return true;`)
	search("#table-faq", "/faq/articles", "Harbour printer, Harbour network")
	p.waitEvaluates("how many articles stand in each category by then", besideTheArticles, "All categories 3 | Misc 2 | Printers 1")

	p.run("the changes in another state", p.openScreen("changes"))
	p.pickBeside(changePicks, "failed")
	p.waitForText("#change-list-card .list-said", "failed · 0 changes")
	search("#table-change", "/changes", "Harbour switch")

	const narrowed = "customers?coupled=true&organisationFilter=airport&contactFilter=pilot"

	p.goToAddress(narrowed)
	p.waitForText("#contact-card .list-said", "At these organisations · 0 contacts")
	search("#table-organisation", "/organisations", "Harbour Logistics")
	p.waitEvaluates("the contacts found with them", foundIn("#table-contact"), "Harbour Pilot")

	p.goToAddress(narrowed)
	p.waitForText("#contact-card .list-said", "At these organisations · 0 contacts")
	p.run("among the contacts", p.click("#search-in"), p.click(`#search-in-menu [data-search="contact"]`))
	search("#table-contact", "/contacts", "Harbour Pilot")

	p.waitEvaluates("where that is, and what the search there holds",
		`location.hash + ' ' + document.querySelector('#form-customer-search').elements.q.value`, "#customers?q=harbour harbour")
}

// Another kind of record is looked for from wherever the reader is: chosen at the start of
// the field, for the words typed next or at once for those typed already. What it finds is
// brought into sight, and the choice is over once the reader goes to another place, though not
// at a record of the same one.
func TestAnotherKindIsSearchedFromWhereverTheReaderIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aRecordOfTheHarbour)
	p.run("a low window", chromedp.EmulateViewport(1280, 560))
	p.run("home", p.openScreen("overview"))

	marked := func(what, want string) {
		t.Helper()

		p.waitEvaluates(what, `document.querySelector('#search-in-menu [aria-checked="true"]').textContent.trim()`, want)
	}

	p.run("open the choice from the keyboard", chromedp.Focus("#search-in", chromedp.ByID),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.WaitVisible("#search-in-menu", chromedp.ByID),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown))
	p.waitEvaluates("the line the keyboard is on", `document.activeElement.textContent.trim()`, "Contacts")
	p.waitEvaluates("where the choice begins, under the mark it was opened at", `String(Math.round(
		document.querySelector('#search-in-menu').getBoundingClientRect().left
		- document.querySelector('#search-in').getBoundingClientRect().left))`, "0")
	p.run("choose it", chromedp.KeyEvent(kb.Enter))
	p.waitGone("#search-in-menu")
	p.waitEvaluates("where the keyboard is", `document.activeElement.placeholder ?? ''`, "Search Contacts")

	if view := p.currentView(); view != "overview" {
		t.Errorf("choosing what to look through, with nothing typed, led to %q", view)
	}

	p.run("look for the harbour", chromedp.KeyEvent("harbour"), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("the contacts found", foundIn("#table-contact"), "Harbour Pilot")
	p.waitEvaluates("the contact on the screen", `(() => {
		const row = document.querySelector('#table-contact tbody tr').getBoundingClientRect();
		return row.top > document.querySelector('.topbar').getBoundingClientRect().bottom && row.bottom < innerHeight
			? 'yes' : 'from ' + Math.round(row.top) + ' to ' + Math.round(row.bottom) + ' of ' + innerHeight;
	})()`, "yes")
	marked("what the bar goes on looking through", "Contacts")
	p.goToAddress("organisations/1")
	p.waitForText("#organisation-heading", "Harbour")
	marked("what it goes on looking through at an organisation, which the same place keeps", "Contacts")

	p.run("type first and choose then", chromedp.SendKeys(barSearch, "harbour", chromedp.ByQuery),
		p.click("#search-in"), p.click(`#search-in-menu [data-search="change"]`))
	p.waitEvaluates("the changes found", foundIn("#table-change"), "Harbour switch")

	if view := p.currentView(); view != "changes" {
		t.Errorf("words looked for among the changes show %q", view)
	}

	p.run("go somewhere else", p.openScreen("tickets"), p.openScreen("customers"))
	marked("what the bar looks through where the choice is over", "Organisations")
}

// A whole ticket number opens the ticket, whatever the bar looks through and however the
// number is written, and nothing but the newest search opens anything. A part of one is a
// word like another, and nothing typed asks for nothing.
func TestAWholeTicketNumberOnTheBarOpensTheTicket(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aRecordOfTheHarbour)

	var ticket struct {
		ID, Number string
	}

	p.awaitJSON(`(async () => {
		const { id, number } = (await api('/tickets?q=Harbour')).items[0];
		return { ID: String(id), Number: number };
	})()`, &ticket)

	opened := "#tickets/" + ticket.ID + " Ticket#" + ticket.Number + " – Harbour printer"
	where := `location.hash + ' ' + document.querySelector('#ticket-heading').textContent.trim()`

	for _, written := range []string{ticket.Number, "Ticket#" + ticket.Number, " [ticket#" + ticket.Number + "] "} {
		p.run("the assets", p.openScreen("assets"))
		p.submitSearch(barSearch, written)
		p.waitEvaluates("what "+written+" opened", where, opened)
	}

	// The answer to an older search opens nothing over what the newer one found.
	p.run("the assets", p.openScreen("assets"))
	p.holdTheAnswerTo("q=" + ticket.Number)
	p.submitSearch(barSearch, ticket.Number)
	p.awaitTheHeldRequest()
	p.submitSearch(barSearch, "harbour")
	p.waitEvaluates("the assets found", foundIn("#table-asset"), "Harbour office")
	p.answerTheHeldRequest()
	p.settled()

	if view := p.currentView(); view != "assets" {
		t.Errorf("the answer to an older search led to %q", view)
	}

	// What is typed while a number is looked up is the next question, and stays.
	p.holdTheAnswerTo("q=" + ticket.Number)
	p.submitSearch(barSearch, ticket.Number)
	p.awaitTheHeldRequest()
	p.run("type on", chromedp.Evaluate(`void (document.querySelector('`+barSearch+`').value = 'airport')`, nil))
	p.answerTheHeldRequest()
	p.waitEvaluates("the ticket", where, opened)

	if next := p.value(barSearch); next != "airport" {
		t.Errorf("typed while a number was looked up, the next words are %q on the bar", next)
	}

	p.submitSearch(barSearch, ticket.Number[:8])
	p.waitEvaluates("what a part of a number asked for", `location.hash`, "#tickets?text="+ticket.Number[:8])
	p.waitForRows("#table-tickets tbody tr", 2)

	p.run("home", p.openScreen("overview"))
	p.settled()
	p.recordWhatIsAsked()
	p.submitSearch(barSearch, "   ")
	p.settled()

	if view, asked := p.currentView(), p.whatWasAsked(); view != "overview" || len(asked) > 0 {
		t.Errorf("with nothing typed the search led to %q and asked the server %v", view, asked)
	}
}

// Only what the account may read is looked through: no choice where it is one kind of
// record, no search at all where it is none, and nothing of the last account's in it.
func TestTheBarSearchesOnlyWhatTheAccountMayRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const password = "what-they-may-read-1"

	for _, account := range []struct {
		email string
		roles []string
		looks string
	}{
		{"works@example.com", []string{"Ticket Agent", "Agent User"},
			"Search Tickets | Search Tickets | Search in: Tickets | *Tickets, Organisations, Contacts"},
		{"knows@example.com", []string{"Customer Reader", "Agent User"},
			"Search Organisations | Search Organisations | Search in: Organisations | *Organisations, Contacts"},
		{"reads@example.com", []string{"FAQ Reader", "Agent User"}, "Search FAQ | Search FAQ | no choice"},
		{"nothing@example.com", []string{"Agent User"}, "nothing"},
		{"customer@example.com", []string{"Customer"}, "nothing"},
	} {
		p.createAccount(t, account.email, password, account.roles...)
		p.run("something chosen and something typed", p.click("#search-in"),
			p.click(`#search-in-menu [data-search="contact"]`), chromedp.KeyEvent("for nobody else"))
		p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
		p.signIn(account.email, password)
		p.waitGone("#login-screen")
		p.settled()
		p.settleWelcome()
		p.waitEvaluates("what the bar looks through for "+account.email, whatTheBarSearches, account.looks)

		if left := p.value(barSearch); left != "" {
			t.Errorf("%s finds %q on the bar, typed by the account before", account.email, left)
		}

		if p.visible(`.tab[data-view="customers"]`) {
			p.run("leave from the organisations", p.openScreen("customers"))
		}

		p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
		p.readyAdminAgain()
	}

	// Somebody who comes back is led straight to the place they left from, and the kind
	// chosen by the account before them is kept there too.
	p.run("the contacts chosen, by whoever signs out", p.click("#search-in"),
		p.click(`#search-in-menu [data-search="contact"]`), pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("knows@example.com", password)
	p.waitEvaluates("where they are led", `location.hash`, "#customers")
	p.settled()
	p.waitEvaluates("what the bar looks through for somebody back again", whatTheBarSearches,
		"Search Organisations | Search Organisations | Search in: Organisations | *Organisations, Contacts")
}

// Where the bar has no room for the search beside a title in one piece, it stands there as
// the mark that sends it, and is open for as long as somebody is in it: at a press on the
// mark or by the key, over the title and beside everything else on the bar.
func TestOnAShortBarTheSearchClosesToItsMark(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a title that needs the room", p.openScreen("overview"), chromedp.Evaluate(
		`void (document.querySelector('#app-title-text').textContent = 'QubitDesk | Service desk of the harbour')`, nil))

	const closed, open = "44 by 40, not open", "wide by 40, in hand"

	field := `(() => {
		const box = document.querySelector('.search-box').getBoundingClientRect();
		const { words } = document.querySelector('#form-quick-search').elements;
		const shown = words.getBoundingClientRect().width > 100;

		return (box.width >= 200 ? 'wide' : Math.round(box.width)) + ' by ' + Math.round(box.height)
			+ (shown && words === document.activeElement ? ', in hand' : shown ? ', open' : ', not open');
	})()`

	for _, width := range []int64{901, 960} {
		p.run("a narrow bar, with nobody in the search", chromedp.EmulateViewport(width, 800), chromedp.MouseClickXY(700, 700))
		p.waitEvaluates("the search beside that title", field, closed)
		p.readBar().expectABar(t, "with the search closed")

		p.run("press the mark", p.click(`#form-quick-search [type="submit"]`))
		p.waitEvaluates("the search opened by a press", field, open)

		if over := p.readBar(); len(over.Overlaps) != 1 || !strings.HasPrefix(over.Overlaps[0], "the title and the search") {
			t.Errorf("%dpx: open, the search lies over %v; want over the title alone", width, over.Overlaps)
		}
	}

	p.run("choose another kind", p.click("#search-in"), p.click(`#search-in-menu [data-search="contact"]`))
	p.waitEvaluates("the search after a choice", field, open)
	p.run("press beside it", chromedp.MouseClickXY(700, 700))
	p.waitEvaluates("the search once it is left", field, closed)

	p.pressOnThePage("/")
	p.waitEvaluates("the search opened by its key", field, open)
	p.run("look for somebody", chromedp.KeyEvent("nobody"), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("where that led", `location.hash`, "#customers?q=nobody")
}

// The key for the screen's search leads to the bar's where the screen has none of its own,
// and on a telephone, whose bar has no room for one, into More's sheet: there the search
// stands under the name, large enough for a finger, and what it found is seen without it.
func TestOnATelephoneTheSearchStandsBehindMore(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(aRecordOfTheHarbour)

	inHand := `(document.activeElement?.form?.getAttribute('id') ?? '') + ':' + (document.activeElement?.name ?? '')`

	p.run("home", p.openScreen("overview"))
	p.pressOnThePage("/")
	p.waitEvaluates("the search in hand at a place without one", inHand, "form-quick-search:words")
	p.run("the tickets", p.openScreen("tickets"))
	p.pressOnThePage("/")
	p.waitEvaluates("the search in hand among the tickets", inHand, "form-ticket-filter:text")

	p.run("home, on a telephone", p.openScreen("overview"),
		chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitGone("#form-quick-search")
	p.pressOnThePage("/")
	p.waitEvaluates("the search in hand on a telephone", inHand, "form-quick-search:words")

	var order string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#tabs > *')].filter((part) => part.checkVisibility())
		.slice(0, 3).map((part) => part.id).join(' '))`, &order)

	if order != "account-head form-quick-search bar-lists" {
		t.Errorf("More's sheet begins with %q; want whose account it is, the search and its lists", order)
	}

	if small := p.tooSmallToPress("#form-quick-search"); len(small) > 0 {
		t.Errorf("these are too small to press with a thumb: %v", small)
	}

	p.run("look among the contacts", p.click("#search-in"), p.click(`#search-in-menu [data-search="contact"]`))
	p.waitGone("#search-in-menu")

	if !p.visible(barSearch) {
		t.Fatal("choosing what to look through put the sheet away, and the search with it")
	}

	p.run("for the harbour", chromedp.SendKeys(barSearch, "harbour"+kb.Enter, chromedp.ByQuery))
	p.waitGone("#form-quick-search")
	p.waitEvaluates("the contacts found", foundIn("#table-contact"), "Harbour Pilot")
	p.waitEvaluates("the contact on the screen", `(() => {
		const row = document.querySelector('#table-contact tbody tr').getBoundingClientRect();
		return row.top > document.querySelector('.topbar').getBoundingClientRect().bottom && row.top < innerHeight
			? 'yes' : 'from ' + Math.round(row.top) + ' of ' + innerHeight;
	})()`, "yes")
}
