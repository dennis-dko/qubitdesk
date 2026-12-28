//go:build browser

package browser

import (
	"net/http"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// whatTheStarHolds is what the favourites on the bar say of themselves, and the searches
// behind them, each group by its heading.
const whatTheStarHolds = `[document.querySelector('#favourites-open').getAttribute('aria-label'),
	...[...document.querySelectorAll('#favourites-menu [role="group"]')].map((group) => group.getAttribute('aria-label') + ': '
		+ [...group.querySelectorAll('[role="menuitem"]')].map((line) => line.textContent).join(', '))].join(' | ')`

// The searches an agent kept stand behind the star on the bar whatever screen is on show,
// and after them those shared with them, by whose they are. One chosen brings up the list
// with what it finds, from another screen and from the list itself, by the mouse and from
// the keyboard.
func TestTheStarHoldsTheKeptSearchesOnEveryScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, "erika@example.com", "erikas-first-password")

	erika := sessionOf(t, p, "erika@example.com", "erikas-first-password")
	adminCall(t, erika, p.app.BaseURL(), http.MethodPut, "/me/password",
		map[string]any{"currentPassword": "erikas-first-password", "newPassword": "erikas-own-password"})
	adminCall(t, erika, p.app.BaseURL(), http.MethodPost, "/me/ticket-searches",
		map[string]any{"name": "Waiting", "query": "state=3", "shared": true})

	p.becomeWorker()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets', { title: 'Paper stuck', queueId: desk.id, body: 'It is stuck.' });
		await send('/me/ticket-searches', { name: 'jammed printers', query: 'text=jams' });
		await send('/me/ticket-searches', { name: 'Stuck paper', query: 'text=stuck' });`)

	p.run("the knowledge base", p.openScreen("faq"))
	p.waitEvaluates("the searches behind the star", whatTheStarHolds, "Favourites: 4 | "+
		"My searches: jammed printers, Stuck paper | "+
		"Shared searches: (Erika) - Waiting, (System Administrator) - Ticket Substitute")

	p.run("open the star", p.click("#favourites-open"))
	p.waitShown("#favourites-menu")
	p.waitEvaluates("how the names are written", `[...document.querySelectorAll('#favourites-menu .row-menu-name')]
		.map((name) => getComputedStyle(name, '::first-letter').textTransform).join(' ')`, "none none none none")

	p.run("choose a search", p.click(`#favourites-menu [data-tickets="text=jams"]`))
	p.waitGone("#favourites-menu")
	p.waitEvaluates("what it finds", listedTitles, "Printer jams")
	p.waitForText("#ticket-list-said", "jammed printers · 1 ticket")

	p.run("the next one, from the keyboard", chromedp.Focus("#favourites-open", chromedp.ByQuery),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.Enter))
	p.waitEvaluates("what that one finds", listedTitles, "Paper stuck")
	p.waitForText("#ticket-list-said", "Stuck paper · 1 ticket")
	p.waitGone("#favourites-menu")

	// In another language with the rest of the page, not only once the searches have been
	// read again.
	p.holdTheAnswerTo("GET /me/ticket-searches")
	p.run("switch to German", p.chooseOption("#language-picker", "de"), saveTheAppearance())
	p.awaitTheHeldRequest()
	p.waitEvaluates("the star in German", whatTheStarHolds, "Favoriten: 4 | "+
		"Meine Suchen: jammed printers, Stuck paper | "+
		"Geteilte Suchen: (Erika) - Waiting, (System Administrator) - Ticket Substitute")
	p.answerTheHeldRequest()
}

// Where no search is kept the star says how one is, and its words go away with Escape
// although they hold no line for the focus to stand on. A search kept from the list is
// behind the star at once.
func TestTheStarSaysHowASearchIsKeptWhereThereIsNone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`for (const search of (await api('/me/ticket-searches')).items) {
			await api('/me/ticket-searches/' + search.id, { method: 'DELETE' });
		}`)
	p.waitEvaluates("no search behind the star", whatTheStarHolds, "Favourites: 0")

	p.run("open the star from the keyboard", chromedp.Focus("#favourites-open", chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitShown("#favourites-menu")
	p.waitForText("#favourites-menu", "None yet. A search is kept in the ticket list, under its criteria.")
	p.run("put it away", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#favourites-menu")
	p.waitEvaluates("the focus", `document.activeElement.id`, "favourites-open")

	p.run("the tickets", p.openScreen("tickets"))
	p.submitSearch(ticketWords, "jams")
	p.keepWhatIsListed("Jams", false)
	p.waitEvaluates("the search just kept behind the star", whatTheStarHolds, "Favourites: 1 | My searches: Jams")
}

// On a telephone the star is a line of More's sheet, by its name and large enough for a
// thumb as the searches behind it are, and a search chosen there puts the sheet away.
func TestOnATelephoneTheStarStandsBehindMore(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`await send('/me/ticket-searches', { name: 'Everything overdue in all the teams of the harbour, its warehouses and its offices',
		query: 'overdue=true' });`)

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitGone("#favourites-open")
	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#favourites-open")
	p.waitEvaluates("the star by its name", `document.querySelector('#favourites-open').innerText.replace(/\s+/g, ' ')`, "Favourites 2")

	p.run("open the star", p.click("#favourites-open"))
	p.waitShown("#favourites-menu")

	if small := p.tooSmallToPress("#favourites"); len(small) > 0 {
		t.Errorf("these are too small to press with a thumb: %v", small)
	}

	p.waitEvaluates("the searches within the screen, clear of its edges", `(() => {
		const menu = document.querySelector('#favourites-menu');
		const box = menu.getBoundingClientRect();
		return box.left >= 8 && box.right <= innerWidth - 8 && menu.scrollWidth <= menu.clientWidth ? 'yes'
			: Math.round(box.left) + ' to ' + Math.round(box.right) + ', ' + menu.scrollWidth + ' in ' + menu.clientWidth;
	})()`, "yes")

	p.run("choose a search", p.click(`#favourites-menu [data-tickets="overdue=true"]`))
	p.waitGone("#favourites-open")
	p.waitForText("#ticket-list-said", "Everything overdue in all the teams of the harbour, its warehouses and its offices")
}
