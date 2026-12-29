//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ticketsOfAcme opens four tickets for Acme Industries: "Printer jams" (1), "Laptop will
// not start" (2) and the finished "Old mouse" (3) for Ann Anders, "A chair" (4) for Ben Berg.
// A depot names Ann, a laptop their organisation, and an article is about printers. Ann is
// the second contact, because the administrator hangs on the first.
const ticketsOfAcme = makeAPlace + `
	const acme = await send('/organisations', { name: 'Acme Industries' });
	const ann = await send('/contacts', { name: 'Ann Anders', email: 'ann@acme.example', organisationId: acme.id,
		phone: '+49 (0)30 123-45', street: 'Lange Straße 1', postalCode: '10115', city: 'Berlin' });
	const ben = await send('/contacts', { name: 'Ben Berg', email: 'ben@acme.example', organisationId: acme.id });
	const ticketFor = async (contact, title) => send('/tickets', { title, body: 'It broke.', contactId: contact.id,
		queueId: (await api('/queues')).items.find((queue) => queue.name === 'Service Desk').id });

	await ticketFor(ann, 'Printer jams');
	await ticketFor(ann, 'Laptop will not start');
	const old = await ticketFor(ann, 'Old mouse');
	await api('/tickets/' + old.id, { method: 'PUT', body: JSON.stringify({ stateId: cache.states.find((state) => state.type === 'closed').id }) });
	await ticketFor(ben, 'A chair');

	await makeAnItem('location', 'Depot', (data) => { data.SectionContacts[0].sub.ContactRole =
		[{ value: 'Keys', sub: { Contact: [{ value: String(ann.id) }] } }]; });
	await makeAnItem('computer', 'Laptop 7', (data) => { data.SectionOwner[0].sub.OwnerOrganisation = [{ value: String(acme.id) }]; });
	await makeAPlace('Somebody else\'s office');

	const [misc] = (await api('/faq/categories')).items;
	const article = (title, bodyHtml) => send('/faq/articles', { categoryId: misc.id, title, bodyHtml, visibility: 'internal' });
	await article('What a printer needs', '<p>Clean its <strong>roller</strong>.</p>');
	await article('Holidays', '<p>Ask your team.</p>');
`

// cardsBeside reads the cards beside the ticket that is open, those shown: each as its
// heading and then its lines, what stands under each other in a line parted by a stroke.
func (p *page) cardsBeside() []string {
	p.t.Helper()

	p.settled()

	var cards []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#ticket-aside > details')].filter((card) => card.checkVisibility())
		.map((card) => [card.querySelector('h2').innerText,
			...[...card.querySelectorAll('.contact-who, li, p')].map((line) => line.innerText.trim().split(/\s*\n\s*/).join(' / '))].join(' | ')))`, &cards)

	return cards
}

// Beside a ticket stands whom it is for and how to reach them, with their open tickets and
// their organisation's one press away, the assets of either, what else is open for them,
// and what the knowledge base says about it. A number is dialled as it is written, but for
// a zero in brackets; an address is looked up on a map outside. The list one of the ways
// leads to says whose tickets it shows.
func TestWhoATicketIsForStandsBesideIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")

	want := []string{
		"Contact information | AA / Ann Anders / Acme Industries | +49 (0)30 123-45 | ann@acme.example | Lange Straße 1, 10115 Berlin | " +
			"Open tickets of the contact (2) | Open tickets of the organisation (3)",
		"Assigned assets (2) | Depot / A#00000001 / Location | Laptop 7 / A#00000002 / Computer",
		"Tickets for contact (1) | Laptop will not start / new",
		"Suggested FAQ (1) | What a printer needs",
	}
	if got := p.cardsBeside(); !slices.Equal(got, want) {
		t.Errorf("beside the ticket stands\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	var leads []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#ticket-aside a')].map((link) => link.getAttribute('href')))`, &leads)

	want = []string{
		"#contacts/2", "#contacts/2", "#organisations/1", "tel:+493012345", "https://www.openstreetmap.org/search?query=Lange%20Stra%C3%9Fe%201%2C%2010115%20Berlin",
		"#tickets?contact=2&unfinished=true", "#tickets?organisation=1&unfinished=true", "#assets/1", "#assets/2", "#tickets/2",
	}
	if !slices.Equal(leads, want) {
		t.Errorf("the links beside the ticket lead to\n%s\nwant\n%s", strings.Join(leads, "\n"), strings.Join(want, "\n"))
	}

	const theirs = `#ticket-contact a[href*="organisation="]`

	p.run("the ticket read again", chromedp.Focus(theirs, chromedp.ByQuery), chromedp.Evaluate(`readTheTicketAgain(1)`, nil, awaitPromise))

	if where := p.whereFocusIs(theirs); where != theirs {
		t.Errorf("with the ticket read again the focus is on %s, want the way to the organisation's tickets it was on", where)
	}

	p.run("the organisation's tickets", p.click(theirs))
	p.waitForText("#ticket-list-said", "Search result · Acme Industries · 3 tickets")

	p.waitEvaluates("the organisation's tickets", listedTitles, "A chair|Laptop will not start|Printer jams")

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-heading", "Printer jams")
	p.run("the depot", p.click(`#ticket-assets li:first-child .link`))
	p.waitEvaluates("the depot", `document.querySelector('.view:not([hidden])').id + ' ' + document.querySelector('#asset-heading').textContent`,
		"view-asset A#00000001 – Depot")
}

// A card stands beside a ticket for whoever may read what it says: an agent who may read
// neither the customers nor the assets nor the knowledge base is shown what else is open for
// the contact, and nothing asks for what they may not read. A ticket for nobody has none of
// the customer's cards, and one with nothing beside it keeps the measure of any other screen.
func TestACardBesideATicketIsLeftOutWithoutItsRight(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme + `await openTicketCalled('For nobody');
		await send('/roles', { name: 'Tickets alone', permissions: ['tickets:read'], allTeams: 'read' });`)
	p.goToAddress("tickets/5")
	p.waitForText("#ticket-heading", "For nobody")

	if got := p.cardsBeside(); !slices.Equal(got, []string{"Suggested FAQ | Nothing found."}) {
		t.Errorf("beside a ticket for nobody stands %q", got)
	}

	const only, password = "only.tickets@example.com", "a-password-for-the-cards"

	p.createAccount(t, only, password, "Tickets alone", model.RoleAgentUser)
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(only, password)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
	p.run("listen for what is refused", chromedp.Evaluate(`(() => {
		const real = api;
		window.refused = [];
		window.api = (path, options) => real(path, options).catch((err) => { window.refused.push(path); throw err; });
	})()`, nil))

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-others", "Laptop will not start")

	if got := p.cardsBeside(); !slices.Equal(got, []string{"Tickets for contact (1) | Laptop will not start / new"}) {
		t.Errorf("beside the ticket stands %q for an agent who may read tickets alone", got)
	}

	p.goToAddress("tickets/5")
	p.waitForText("#ticket-heading", "For nobody")
	p.settled()

	if p.visible("#ticket-aside") || p.visible("#ticket-aside-turn") {
		t.Error("a ticket with nothing beside it has a column for it, or the way to put one away")
	}

	if width := p.widthOf("main"); width != 1080 {
		t.Errorf("the screen of a ticket with nothing beside it is %d pixels wide, want the 1080 of every other", width)
	}

	var refused []string

	p.evalJSON(`JSON.stringify(window.refused)`, &refused)

	if len(refused) > 0 {
		t.Errorf("the page asked for what the agent may not read: %q", refused)
	}
}

// widthOf measures how wide something is drawn.
func (p *page) widthOf(selector string) int {
	p.t.Helper()

	var width int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(Math.round(document.querySelector(%q).getBoundingClientRect().width))`, selector), &width)

	return width
}

// A suggested article is read over the ticket, and Escape leads back to where it was opened.
// What it says goes into the article being written, formatted as it is, where the cursor
// was left - from its window as from its line - and whoever does not work the ticket is
// offered neither.
func TestASuggestedArticleIsReadOverItsTicketAndPutIntoTheAnswer(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")

	const suggested, body, overIt = `#ticket-suggestions li:first-child [data-article]`, `#form-article text-editor`, ".article-card"

	read := func() {
		t.Helper()

		p.run("read it", chromedp.Focus(suggested, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter),
			chromedp.WaitVisible(overIt, chromedp.ByQuery))
		p.waitForText(overIt+" .ticket-article-body", "Clean its roller.")
	}

	read()

	if says := p.text(overIt); !strings.Contains(says, "FAQ#00000001 – What a printer needs") || !strings.Contains(says, "the staff alone") {
		t.Errorf("the article read over its ticket does not say which it is and who may read it: %q", says)
	}

	if where := p.whereFocusIs(overIt + " [data-shut]"); where != overIt+" [data-shut]" {
		t.Errorf("the article is open and the focus is on %s", where)
	}

	p.run("away again", chromedp.KeyEvent(kb.Escape), chromedp.WaitNotPresent(overIt, chromedp.ByQuery))

	if where := p.whereFocusIs(suggested); where != suggested {
		t.Errorf("with the article put away the focus is on %s, want its line", where)
	}

	p.run("begin an answer", writeFormatted(body, "<p>Hello.</p>"))

	read()
	p.run("put it in", p.click(overIt+" [data-insert]"), chromedp.WaitNotPresent(overIt, chromedp.ByQuery))

	if got := p.markupIn(body); !strings.Contains(got, "<p>Hello.</p>") || !strings.Contains(got, "Clean its <strong>roller</strong>.") {
		t.Errorf("the article put in, the answer says %q", got)
	}

	var focused bool

	p.evalJSON(`JSON.stringify(document.querySelector('#form-article').elements.body.contains(document.activeElement))`, &focused)

	if !focused {
		t.Errorf("the article was put in and the focus is on %s, want the text", p.whereFocusIs(body))
	}

	p.run("and again from its line", p.click(`#ticket-suggestions [data-insert]`))
	p.waitEvaluates("the text twice", `String(document.querySelector('#form-article').elements.body.value.split('Clean its roller.').length - 1)`, "2")

	read()
	p.run("on to its own screen", p.click(overIt+" a.link"))
	p.waitEvaluates("where that leads", screenAndAddress, "faq-article #faq/1")

	if p.visible(overIt) {
		t.Error("the article is on its own screen, and the window it was read in still stands over that")
	}

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from there", screenAndAddress, "ticket #tickets/1")

	if got := p.value(body); !strings.Contains(got, "Clean its roller.") {
		t.Errorf("come back to, the answer says %q", got)
	}

	p.becomeColleague("Ticket Reader", "FAQ Reader", "Agent User")
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")
	read()

	if offered := p.count(`#view-ticket [data-insert], ` + overIt + ` [data-insert]`); offered != 0 {
		t.Errorf("whoever only reads the ticket is offered %d times to put an article into its answer", offered)
	}
}

// What stands open over a ticket goes with it. Back leads to where the ticket was opened from,
// and neither the article read over it nor the picture looked at stays over the list.
func TestWhatStandsOverATicketGoesWithIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.openTheTicketToLookAt()
	p.makeThroughTheAPI(`const [misc] = (await api('/faq/categories')).items;
		await send('/faq/articles', { categoryId: misc.id, title: 'A loose cable', body: 'Push it in.' });`)

	for _, c := range []struct {
		what, over string
		open       chromedp.Action
	}{
		{"the picture looked at", ".picture-card", pressTheFile("front 2.png")},
		{"the article read over it", ".article-card", p.click(`#ticket-suggestions [data-article]`)},
	} {
		p.run("the tickets", p.openScreen("tickets"))
		p.goToAddress("tickets/1")
		p.waitForText("#ticket-suggestions", "A loose cable")
		p.run("open the second article", chromedp.Evaluate(`document.querySelector('[data-article="2"] details').open = true`, nil))
		p.run("open "+c.what, c.open, chromedp.WaitVisible(c.over, chromedp.ByQuery))
		p.run("back", chromedp.Evaluate("history.back()", nil))
		p.waitEvaluates("where Back leads", screenAndAddress, "tickets #tickets")

		if p.visible(c.over) {
			t.Errorf("%s stands over the list the ticket was left for", c.what)
		}
	}
}

// The cards are put away and brought back with one press, and stay as the account left them:
// for the next ticket and after a reload, but not for the next account in the same browser.
func TestTheCardsBesideATicketStayAwayOnceTheyArePutAway(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-contact", "Ann Anders")

	const turn = "#ticket-aside-turn"

	stands := func(when, words string, shown bool) {
		t.Helper()

		p.settled()

		if got := p.text(turn); got != words || p.attr(turn, "aria-expanded") != fmt.Sprint(shown) || p.visible("#ticket-aside") != shown {
			t.Errorf("%s the button says %q and expanded %s, and the cards are shown: %t; want %q and %t",
				when, got, p.attr(turn, "aria-expanded"), p.visible("#ticket-aside"), words, shown)
		}
	}

	stands("to begin with", "Hide column", true)

	if where := p.focusAfterPressing(turn); where != turn {
		t.Errorf("having put the cards away the focus is on %s", where)
	}

	stands("put away", "Show column", false)

	if width := p.widthOf("main"); width != 1080 {
		t.Errorf("with the cards put away the screen is %d pixels wide, want the 1080 of every other", width)
	}

	p.goToAddress("tickets/4")
	p.waitForText("#ticket-heading", "A chair")
	stands("at the next ticket", "Show column", false)

	p.reload()
	p.waitForText("#ticket-heading", "A chair")
	stands("after a reload", "Show column", false)

	p.run("bring them back", p.click(turn))
	p.waitForText("#ticket-contact", "Ben Berg")
	stands("brought back", "Hide column", true)

	p.run("away once more", p.click(turn))
	p.becomeWorker()
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-contact", "Ann Anders")
	stands("for the next account", "Hide column", true)
}

// A card lists its first ten lines, and the rest behind a button that says how many there
// are: pressed, it is gone, and who pressed it from the keyboard goes on at the first line
// it brought.
func TestALongCardBesideATicketShowsTheRestWhenAsked(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(makeAPlace + `const ann = await send('/contacts', { name: 'Ann Anders' });
		const { id } = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 13; i++) await send('/tickets', { title: 'Printer ' + i, queueId: id, body: 'It jams.', contactId: ann.id });`)
	p.goToAddress("tickets/13")
	p.waitForText("#ticket-others h2", "(12)")

	const rest = `#ticket-others [data-rest]`

	if lines := p.count("#ticket-others li"); lines != 10 || p.text(rest) != "Show 2 more" {
		t.Errorf("the card shows %d lines and %q, want ten and the way to two more", lines, p.text(rest))
	}

	p.run("the rest, from the keyboard", chromedp.Focus(rest, chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))

	const eleventh = `#ticket-others li:nth-child(11) a`

	if lines, where := p.count("#ticket-others li"), p.whereFocusIs(eleventh); lines != 12 || where != eleventh || p.count(rest) != 0 {
		t.Errorf("asked for the rest the card shows %d lines with the focus on %s and %d buttons, want twelve and the eleventh",
			lines, where, p.count(rest))
	}

	p.run("read the ticket again", p.click("#ticket-watch"))
	p.waitForText("#ticket-watch", "Stop watching")
	p.settled()

	if lines := p.count("#ticket-others li"); lines != 12 {
		t.Errorf("with the ticket read again the card is back to %d lines", lines)
	}
}

// The cards stand beside a ticket where the window has the room, beginning at its head, and
// the ticket keeps the width of a card on any other screen; where it has not they stand folded
// between what the ticket is and what was written in it. On a telephone every line of them
// is as high as a finger needs, and none wider than the screen.
func TestTheCardsStandBesideATicketWhereThereIsRoom(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")

	for _, window := range []struct {
		width    int
		beside   bool
		measured int
	}{{2400, true, 1304}, {1500, true, 1040}, {1201, true, 774}, {1200, false, 1040}, {360, false, 320}} {
		p.run(fmt.Sprintf("%d pixels", window.width), chromedp.EmulateViewport(int64(window.width), 900))
		p.drawn()
		p.atRest()

		var laid struct {
			Beside, Between, Open, Top bool
			Measured, Over             int
		}

		p.evalJSON(`JSON.stringify((() => {
			const box = (selector) => document.querySelector(selector).getBoundingClientRect();
			const [aside, head, facts, said] = ['#ticket-aside', '#ticket-detail', '#ticket-information', '#ticket-conversation'].map(box);
			return {
				Beside: aside.left >= head.right, Between: aside.top >= facts.bottom && aside.bottom <= said.top,
				Open: [...document.querySelectorAll('#ticket-aside > details')].every((card) => card.open),
				Top: Math.abs(aside.top - head.top) < 1, Measured: Math.round(head.width),
				Over: document.documentElement.scrollWidth - innerWidth,
			};
		})())`, &laid)

		if laid.Beside != window.beside || laid.Between == window.beside || laid.Open != window.beside || laid.Top != window.beside ||
			laid.Measured != window.measured || laid.Over > 0 {
			t.Errorf("at %d pixels the cards stand %+v; want beside: %t, and a ticket %d wide", window.width, laid, window.beside, window.measured)
		}
	}

	p.run("on a telephone, unfolded", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch),
		chromedp.Evaluate(`document.querySelectorAll('#ticket-aside > details').forEach((card) => { card.open = true; })`, nil))
	p.atRest()

	if small, width := p.tooSmallToPress("#ticket-aside"), p.widthOf("#ticket-suggestions [data-insert]"); len(small) > 0 || width < 44 {
		t.Errorf("too small for a finger beside the ticket: %q, and the way to insert an article is %d pixels wide", small, width)
	}

	var over int

	p.evalJSON(`JSON.stringify(document.documentElement.scrollWidth - innerWidth)`, &over)

	if over > 0 {
		t.Errorf("unfolded on a telephone the cards are %d pixels wider than the screen", over)
	}

	p.saveShot(t, "ticketaside-phone.png")
}

// The cards stay beside the ticket while it is read, right under the bar - or, where they
// are higher than the window, with their last line in it, which could not be come to
// before the end of the page otherwise.
func TestTheCardsStayBesideATicketWhileItIsRead(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")

	for _, column := range []struct {
		name   string
		height int
	}{{"lower than the window", 0}, {"higher than the window", 900}} {
		p.run(column.name, chromedp.EmulateViewport(1440, 900), chromedp.Evaluate(fmt.Sprintf(`
			document.querySelector('.record-main').style.minHeight = '4000px';
			document.querySelector('#ticket-contact').style.minHeight = '%dpx';
			window.scrollTo({ top: 1500, behavior: 'instant' });`, column.height), nil))
		p.drawn()

		var stands struct{ UnderTheBar, AboveTheEdge int }

		p.evalJSON(`JSON.stringify((() => {
			const [bar, aside] = ['.topbar', '#ticket-aside'].map((each) => document.querySelector(each).getBoundingClientRect());
			return { UnderTheBar: Math.round(aside.top - bar.bottom), AboveTheEdge: Math.round(innerHeight - aside.bottom) };
		})())`, &stands)

		if column.height == 0 && stands.UnderTheBar != 0 || column.height > 0 && (stands.UnderTheBar >= 0 || stands.AboveTheEdge < 20 || stands.AboveTheEdge > 21) {
			t.Errorf("read on, a column %s stands %d pixels below the bar and ends %d above the window's edge",
				column.name, stands.UnderTheBar, stands.AboveTheEdge)
		}
	}
}

// The cards beside a ticket are drawn from the top down, however late one of them is answered, so that
// none moves from under a press once it says something - and one that cannot be read keeps none away.
func TestTheCardsBesideATicketAreDrawnFromTheTopDown(t *testing.T) {
	t.Parallel()

	const filled = `window.filled.join(' ')`

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)
	p.run("note which card is filled when", chromedp.Evaluate(`(() => {
		const { api: own } = window;

		window.answered = [];
		window.api = async (path, options) => {
			const said = await own(path, options);
			window.answered.push(path.split('?')[0]);

			return said;
		};

		window.filled = [];
		new MutationObserver((changes) => {
			for (const { target, addedNodes } of changes) {
				if (addedNodes.length && target.matches('.beside-held')) window.filled.push(target.closest('details').id);
			}
		}).observe(document.querySelector('#ticket-aside'), { childList: true, subtree: true });
	})()`, nil))

	p.holdTheAnswerTo("GET /contacts/2")
	p.goToAddress("tickets/1")
	p.awaitTheHeldRequest()
	p.waitEvaluates("whether what stands lower is in", `['/faq/suggestions', '/cmdb/items'].every((path) => window.answered.includes(path))
		? 'answered' : 'on the way'`, "answered")
	p.drawn()
	p.waitEvaluates("what is drawn before the card above", filled, "")
	p.answerTheHeldRequest()
	p.waitEvaluates("the order the cards were drawn in", filled, "ticket-contact ticket-assets ticket-others ticket-suggestions")

	p.run("the contact cannot be read", chromedp.Evaluate(`(() => {
		const { api: own } = window;

		window.filled = [];
		window.api = (path, options) => path === '/contacts/3' ? Promise.reject(new Error('gone')) : own(path, options);
	})()`, nil))
	p.goToAddress("tickets/4")
	p.waitEvaluates("what is drawn without it", filled, "ticket-assets ticket-others ticket-suggestions")
}

// What is read about the last ticket is not drawn beside the next one, however late it is
// answered, and an article on its way neither opens over that one nor goes into its answer.
func TestWhatWasReadAboutTheLastTicketIsNotDrawnBesideTheNext(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(ticketsOfAcme)

	p.holdTheAnswerTo("GET /contacts/2")
	p.goToAddress("tickets/1")
	p.awaitTheHeldRequest()
	p.goToAddress("tickets/4")
	p.waitForText("#ticket-contact", "Ben Berg")
	p.answerTheHeldRequest()

	if got := p.text("#ticket-contact"); strings.Contains(got, "Ann") || !strings.Contains(got, "Ben Berg") {
		t.Errorf("beside Ben's ticket stands %q", got)
	}

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")
	p.holdTheAnswerTo("GET /faq/articles/")
	p.run("read the article", p.click(`#ticket-suggestions [data-article]`))
	p.awaitTheHeldRequest()
	p.goToAddress("tickets/4")
	p.waitForText("#ticket-heading", "A chair")
	p.answerTheHeldRequest()

	if p.count(".article-card") != 0 {
		t.Error("an article asked for beside the last ticket opened over the next one")
	}

	p.goToAddress("tickets/1")
	p.waitForText("#ticket-suggestions", "What a printer needs")
	p.holdTheAnswerTo("GET /faq/articles/")
	p.run("put it into the answer", p.click(`#ticket-suggestions [data-insert]`))
	p.awaitTheHeldRequest()
	p.goToAddress("tickets/4")
	p.waitForText("#ticket-heading", "A chair")
	p.answerTheHeldRequest()

	if got := p.value(`#form-article text-editor`); got != "" {
		t.Errorf("an article asked for beside the last ticket went into the next one's answer: %q", got)
	}
}
