//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// barCounts reads the counters as they are shown: each by its words and how many
// tickets are in its list, and after a plus how many of them hold something new.
const barCounts = `[...document.querySelectorAll('#ticket-counters .counter')].map((counter) =>
	[...counter.querySelectorAll('button')].map((number) => number.innerText.trim().replace(/\s+/g, ' ')).join(' +'))
	.join(', ')`

// readyCountedAgent signs in an agent with two tickets to work on, one of them
// read and held locked, a third of theirs finished, and one of nobody's watched -
// and leaves the page a token of the administrator's, for colleagueWrites.
func (p *page) readyCountedAgent(t *testing.T) {
	t.Helper()

	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)

	p.makeThroughTheAPI(`window.colleague = (await send('/me/tokens', { name: 'A colleague', expiresInDays: 1 })).secret;
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const closed = (await api('/ticket-states')).items.find((state) => state.name === 'closed');
		const agent = (await api('/users')).items.find((user) => user.email === '` + workerEmail + `');
		const give = (title) => send('/tickets', { title, queueId: desk.id, ownerId: agent.id, body: 'It is theirs.' });
		await give('Printer jams');
		await give('Server down');
		const done = await give('Mouse gone');
		await api('/tickets/' + done.id, { method: 'PUT', body: JSON.stringify({ stateId: closed.id }) });
		await send('/tickets', { title: 'Screen dark', queueId: desk.id, body: 'It stays dark.' });`)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.makeThroughTheAPI(`const change = async (title, path, body) => {
			const [ticket] = (await api('/tickets?q=' + encodeURIComponent(title))).items;
			await api('/tickets/' + ticket.id + path, { method: 'PUT', body: JSON.stringify(body) });
		};
		await change('Server down', '', { locked: true });
		await change('Server down', '/read', {});
		await change('Screen dark', '/watch', {});`)
}

// The bar counts the agent's own tickets whatever screen they are on: those they
// work on, those they watch and those they hold locked, and beside each how many
// of them hold an article they have yet to read. A finished ticket counts in none.
// Each number opens the list on exactly the tickets it counts, called by the
// counter's name, from another screen as from the list itself, scrolled down.
func TestTheBarCountsTheAgentsTicketsAndListsThem(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)

	p.waitEvaluates("the counters on the greeting", barCounts, "Mine 2 +1, Watched 1 +1, Locked 1")

	for _, list := range []struct{ press, titles, said string }{
		{`[title="My tickets"]`, "Server down|Printer jams", "My tickets · 2 tickets"},
		{`[title="My tickets with new articles: 1"]`, "Printer jams", "My tickets with new articles · 1 ticket"},
		{`[title="My locked tickets"]`, "Server down", "My locked tickets · 1 ticket"},
		{`[title="My watched tickets"]`, "Screen dark", "My watched tickets · 1 ticket"},
		{`[title="My watched tickets with new articles: 1"]`, "Screen dark", "My watched tickets with new articles · 1 ticket"},
	} {
		p.run("press "+list.press, p.click("#ticket-counters "+list.press))
		p.waitForText("#ticket-list-said", list.said)
		p.waitEvaluates("the tickets it counts", listedTitles, list.titles)

		if view := p.currentView(); view != "tickets" {
			t.Fatalf("the counter opened %q; want the tickets", view)
		}
	}

	// Pressed by a script, because click brings what it presses into view first,
	// and the bar's own place is at the top of the page.
	var scrolled float64

	p.run("press a number from the foot of the page", chromedp.EmulateViewport(1280, 400), chromedp.Evaluate(`(() => {
		window.scrollTo(0, document.body.scrollHeight);
		const from = scrollY;
		document.querySelector('#ticket-counters .counter-all').click();
		return from;
	})()`, &scrolled))
	p.waitForText("#ticket-list-said", "My tickets · 2 tickets")

	if scrolled == 0 {
		t.Fatal("the page did not scroll, so nothing can be said of where the list begins")
	}

	p.waitEvaluates("the list from its top", `String(scrollY)`, "0")
}

// The counters follow what happens to tickets on whatever screen is open, as
// nothing else on it does: a ticket given to the agent is counted without anybody
// opening the ticket list, and a number somebody has reached with the keyboard is
// still under it once it has changed.
func TestTheCountersFollowTheTicketsOnAnyScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the customers", p.openScreen("customers"))
	p.waitEvaluates("nothing to do yet", barCounts, "Mine 0, Watched 0, Locked 0")
	p.run("rest on a number", chromedp.Focus(`#ticket-counters [title="My watched tickets"]`))

	var given bool

	// Through the API and with nothing drawn afterwards, as a colleague does it.
	p.awaitJSON(`(async () => {
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await api('/tickets', { method: 'POST', body: JSON.stringify({ title: 'Printer jams', queueId: desk.id,
			ownerId: me.user.id, body: 'It jams.' }) });
		return true;
	})()`, &given)
	p.waitEvaluates("the ticket counted", barCounts, "Mine 1, Watched 0, Locked 0")
	p.waitEvaluates("the number under the keyboard", `document.activeElement.title`, "My watched tickets")

	if view := p.currentView(); view != "customers" {
		t.Errorf("the counters followed a ticket on the screen %q; want the customers, left open", view)
	}
}

// On a telephone the counters stand in More's sheet, over the places, each by its
// whole name on a line of its own and big enough for a thumb, and More carries a
// dot for as long as one of them holds something new. A number closes the sheet
// and brings its tickets into view. A window widened has them on the bar again.
func TestOnATelephoneTheCountersStandBehindMore(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyCountedAgent(t)

	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitShown("#dock-news")

	if p.visible("#ticket-counters") {
		t.Error("on a telephone the counters stand on the bar, which has no room for them")
	}

	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#ticket-counters")
	p.waitEvaluates("the counters by their whole names", barCounts,
		"My tickets 2 +1, My watched tickets 1 +1, My locked tickets 1")

	if small := p.tooSmallToPress("#ticket-counters"); len(small) > 0 {
		t.Errorf("these are too small to press with a thumb: %v", small)
	}

	var order string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#tabs > *')].filter((part) => part.checkVisibility())
		.map((part) => part.id || 'place').join(' ').replace(/place( place)*/, 'places'))`, &order)

	if order != "account-head form-quick-search bar-lists places sheet-account" {
		t.Errorf("More's sheet holds %q; want whose account it is, the search, its lists, the places and the account's own", order)
	}

	p.run("the ones with something new", p.click(`#ticket-counters [title^="My tickets with new articles"]`))
	p.waitGone("#ticket-counters")
	p.waitForText("#ticket-list-said", "My tickets with new articles · 1 ticket")
	p.waitEvaluates("the list in sight", `(() => {
		const top = document.querySelector('#ticket-list-card').getBoundingClientRect().top;
		return top >= 0 && top < innerHeight / 3 ? 'yes' : 'from ' + Math.round(top);
	})()`, "yes")

	var read bool

	p.awaitJSON(`(async () => {
		for (const ticket of (await api('/tickets?unread=true')).items) {
			await api('/tickets/' + ticket.id + '/read', { method: 'PUT', body: '{}' });
		}
		await loadTicketCounters();
		return true;
	})()`, &read)
	p.waitGone("#dock-news")

	p.run("a desktop", chromedp.EmulateViewport(1600, 900))
	p.waitShown("#ticket-counters")
	p.waitEvaluates("the counters on the bar again", barCounts, "Mine 2, Watched 1, Locked 1")
}

// The counters give up their words before the title folds: an icon with its number and
// its name in the tooltip still says what it is, and the installation's name is read in
// one piece. The search narrows before the one, to where words can still be typed in it,
// and closes to its mark before the other. A title that would take a third line, which is
// higher than the bar, closes to its mark as well, and is said as that is pointed at. Asked
// width by width rather than at two somebody measured, because where the words stop fitting
// is the face's to say - and again when a number has grown in a window nobody touched.
func TestTheCountersGiveUpTheirWordsBeforeTheTitleFolds(t *testing.T) {
	t.Parallel()

	const title = "QubitDesk | Service desk of the harbour, its warehouses and all of its branches"

	p := open(t)
	p.readyAdmin()
	p.waitShown("#ticket-counters")
	p.run("a title of many words", chromedp.Evaluate(
		`void (document.querySelector('#app-title-text').textContent = '`+title+`')`, nil))

	var ways []string

	for width := int64(2100); width > 900; width -= 30 {
		where := fmt.Sprintf("%dpx", width)

		p.run(where, chromedp.EmulateViewport(width, 800))
		p.readBar().expectABar(t, where)

		var way struct {
			Words  bool    `json:"words"`
			Lines  int     `json:"lines"`
			Title  string  `json:"title"`
			Spoken string  `json:"spoken"`
			Search float64 `json:"search"`
		}

		p.evalJSON(`JSON.stringify((() => {
			const linesOf = `+linesOfWords+`;
			const words = [...document.querySelectorAll('#ticket-counters .counter-word')];

			return {
				words: words.every((word) => word.getBoundingClientRect().width > 8),
				lines: linesOf(document.querySelector('#app-title')),
				title: document.querySelector('#app-title').title,
				search: document.querySelector('.search-box').getBoundingClientRect().width,
				spoken: words.filter((word) => word.checkVisibility()).map((word) => word.textContent).join(' '),
			};
		})())`, &way)

		if way.Spoken != "Mine Watched Locked" {
			t.Errorf("%dpx: a screen reader is told %q of the counters", width, way.Spoken)
		}

		if said := map[bool]string{true: title}[way.Lines == 0]; way.Title != said {
			t.Errorf("%dpx: with the title on %d lines, pointing at its mark says %q, want %q", width, way.Lines, way.Title, said)
		}

		open := way.Search > 45

		if least := map[bool]float64{true: 199, false: 149}[way.Words]; open && way.Search < least {
			t.Errorf("%dpx: the search is %.0fpx wide while the counters have their words: %v; want %.0f at the least",
				width, way.Search, way.Words, least)
		}

		if said := fmt.Sprintf("search open %v, words %v, title on %d", open, way.Words, way.Lines); len(ways) == 0 || ways[len(ways)-1] != said {
			ways = append(ways, said)
		}
	}

	const want = "search open true, words true, title on 1 > search open true, words false, title on 1 > " +
		"search open false, words false, title on 1 > search open false, words false, title on 2 > " +
		"search open false, words false, title on 0"

	if went := strings.Join(ways, " > "); went != want {
		t.Errorf("from a wide window to a narrow one the bar went through %s; want %s", went, want)
	}

	const theWordsFit = `!document.querySelector('.topbar-row').matches('.compact')`

	p.run("a wide window", chromedp.EmulateViewport(2100, 800))
	p.waitUntil("the words fit", theWordsFit)

	p.waitEvaluates("the title written out again, with nothing to say as it is pointed at",
		`((title) => (`+linesOfWords+`)(title) + ' line ' + title.title)(document.querySelector('#app-title'))`, "1 line ")
	p.run("a number grown", chromedp.Evaluate(
		`void (document.querySelector('#ticket-counters strong').textContent = '1'.repeat(200))`, nil))
	p.waitUntil("they no longer do", `!(`+theWordsFit+`)`)
}

// Nobody is given the counters, the searches kept or the bell who has no tickets to work
// on: not a customer, who follows theirs in the portal, and not whoever comes to the
// sign-in screen after an agent has left it - where they would be the last account's. Nor
// is the server asked for the counters or what was told, which refuses a customer, or where
// sign-in is switched off and nothing is anybody's own.
func TestNobodyWithoutTicketsIsGivenTheCounters(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, "customer@example.com", "a-customers-password-1", "Customer")
	p.waitEvaluates("an agent's counters", barCounts, "Mine 0, Watched 0, Locked 0")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))

	if left := p.text("#bar-lists"); strings.TrimSpace(left) != "" || p.visible("#bar-lists") {
		t.Errorf("after signing out the bar still holds the lists %q", left)
	}

	p.signIn("customer@example.com", "a-customers-password-1")
	p.waitGone("#login-screen")
	p.settled()

	var counted bool

	p.recordWhatIsAsked()
	p.awaitJSON(`(async () => {
		await Promise.all([loadTicketCounters(), loadTold()]);
		me.authEnabled = false;
		await Promise.all([loadTicketCounters(), loadTold()]);
		return true;
	})()`, &counted)

	for _, request := range p.whatWasAsked() {
		if strings.Contains(request.URL, "/tickets/counters") || strings.Contains(request.URL, "/me/notifications") {
			t.Errorf("the server was asked for %s for somebody who has none", request.URL)
		}
	}

	if left := p.text("#bar-lists"); strings.TrimSpace(left) != "" || p.visible("#bar-lists") {
		t.Errorf("a customer is given the lists %q", left)
	}
}
