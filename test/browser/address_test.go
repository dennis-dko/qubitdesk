//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A ticket has an address of its own, and Back leads away from it. It leads to
// where the ticket was opened from, as that was left: scrolled as far, with the
// focus on the link that was pressed, on the page it was on. Forward and a reload
// come back to the ticket, and the way back to the list on its own screen is a
// step back as well rather than one on, which a later Back would open the ticket
// from again.
func TestBackLeadsFromATicketToWhereItWasOpened(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 12; i++) await send('/tickets', { title: 'Printer ' + i, queueId: desk.id, body: 'It jams.' });`)

	p.run("a window the list is longer than", chromedp.EmulateViewport(1280, 520), p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Printer 12")
	p.pickTeam("Service Desk")
	p.waitForText("#ticket-list-said", "Service Desk · 12 tickets")

	var team string

	p.evalJSON("JSON.stringify(location.hash)", &team)

	var pressed struct {
		Scrolled       int
		Address, Title string
		Entries        int
	}

	p.evalJSON(`(() => {
		window.scrollTo({ top: 170, behavior: 'instant' });
		const link = document.querySelectorAll('#table-tickets tbody a.link')[4];
		const pressed = {
			scrolled: Math.round(scrollY), address: link.hash, entries: history.length,
			title: link.closest('tr').querySelector('[data-column="title"]').textContent,
		};
		link.click();
		return JSON.stringify(pressed);
	})()`, &pressed)

	if pressed.Scrolled != 170 {
		t.Fatalf("the list could be scrolled to %d only, so nothing is seen of coming back to where it was left", pressed.Scrolled)
	}

	const stands = `[document.querySelector('.view:not([hidden])').id, location.hash, Math.round(scrollY),
		document.activeElement.id || document.activeElement.hash, document.title.split(' – Ticket#')[0]].join(' ')`
	ticket := fmt.Sprintf("view-ticket %s 0 ticket-heading %s", pressed.Address, pressed.Title)
	list := fmt.Sprintf("view-tickets %s %d %s Tickets: Service Desk – QubitDesk", team, pressed.Scrolled, pressed.Address)

	p.waitEvaluates("the ticket pressed", stands, ticket)
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", stands, list)
	p.run("forward", chromedp.Evaluate("history.forward()", nil))
	p.waitEvaluates("where Forward leads", stands, ticket)
	p.run("back to the list", p.click("#ticket-close"))
	p.waitEvaluates("where its own way back leads", stands, list)

	p.run("forward again", chromedp.Evaluate("history.forward()", nil))
	p.waitEvaluates("the ticket again", stands, ticket)
	p.reload()
	p.waitEvaluates("where a reload comes back to", stands, ticket)
	p.run("back to the list after the reload", p.click("#ticket-close"))
	p.waitEvaluates("where its way back leads after a reload", stands,
		fmt.Sprintf("view-tickets %s 0 %s Tickets: Service Desk – QubitDesk", team, pressed.Address))
	p.waitEvaluates("the history", "String(history.length)", fmt.Sprint(pressed.Entries+1))

	const nav = `.table-wrap:has(> #table-tickets) + .pager`

	p.run("ten tickets a page", p.chooseOption(nav+" .pager-size", "10"))
	p.waitForText(nav+" .pager-range", "1–10 of 12")
	p.run("to the next page", p.click(nav+` [data-page="next"]`))
	p.waitEvaluates("the next page", listedTitles, "Printer 2|Printer 1")
	p.openTicketTitled("Printer 2")
	p.run("back from there", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from a ticket of the next page", `document.querySelector('.view:not([hidden])').id + ' ' + `+listedTitles,
		"view-tickets Printer 2|Printer 1")
}

// Every address the page writes can be typed, followed from elsewhere or come
// back to by a reload, and one that names nothing there is leads to the nearest
// place there is - an address nobody can read among them, which threw where it
// was taken apart and left the page dead. So does what the ticket list cannot be
// asked for: what it does not know is left out, and what the server refuses opens
// the list as it always opens and says why.
func TestAnAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });`)

	p.followEach([]addressed{
		{"tickets/1", "ticket #tickets/1", "Alpha printer"},
		{"tickets/new", "ticket-form #tickets/new", "Open a ticket"},
		{"tickets/1/edit", "ticket-form #tickets/1/edit", "Correct Ticket#"},
		{"changes", "changes #changes", ""},
		{"tickets/1/nonsense", "tickets #tickets", ""},
		{"tickets/404", "tickets #tickets", ""},
		{"changes/1", "changes #changes", ""},
		{"%", "changes #changes", ""},
		{"tickets?text=printer", "tickets #tickets?text=printer", ""},
		{"tickets?text=a/b", "tickets #tickets?text=a%2Fb", ""},
		{"tickets?colour=red&text=printer", "tickets #tickets?text=printer", ""},
		{"tickets?colour=red", "tickets #tickets", ""},
		{"tickets?state=new", "tickets #tickets", ""},
		{"changes?text=printer", "changes #changes", ""},
	})

	p.goToAddress("tickets/404")
	p.waitForText("#toast", "not found")
	p.goToAddress("tickets?state=new")
	p.waitForText("#toast", "State")
}

// addressed is an address, the screen and the address it leads to, and what that screen is
// headed where it is a record's.
type addressed struct{ address, leads, heading string }

// followEach asks for every address twice, typed over the one on show and loaded with the
// page, and waits for where it leads.
func (p *page) followEach(addresses []addressed) {
	p.t.Helper()

	for _, c := range addresses {
		for how, ask := range map[string]func(){
			"typed": func() { p.goToAddress(c.address) },
			"loaded": func() {
				p.run("stand on "+c.address, chromedp.Evaluate(
					"history.replaceState(null, '', "+jsString("#"+c.address)+")", nil))
				p.reload()
			},
		} {
			ask()
			p.waitEvaluates("where #"+c.address+" "+how+" leads", screenAndAddress, c.leads)

			if view, _, _ := strings.Cut(c.leads, " "); c.heading != "" {
				p.waitForText("#view-"+view+` h2[tabindex="-1"]`, c.heading)
			}
		}
	}
}

// articleInHand is the address of the ticket that is open, the article whose heading has the
// focus, and those whose cards are out.
const articleInHand = `[location.hash, document.activeElement.closest('[data-article]')?.dataset.article ?? document.activeElement.id, 'of',
	...[...document.querySelectorAll('#ticket-articles details[open]')].map((card) => card.closest('[data-article]').dataset.article)].join(' ')`

// An address naming an article behind its ticket leads to the article, with the ticket on
// show already as well: its card is out and has the focus. The address bar names the ticket
// from then on, which is the screen there is. One of an article the ticket does not hold
// leads to the ticket, with everything that comes to it after its conversation.
func TestAnAddressLeadsToAnArticle(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer', queueId: desk.id, body: 'It jams.' });
		for (const body of ['Looked at.', 'It is fixed.', 'Closed.']) await send('/tickets/1/articles', { body });`)

	p.goToAddress("tickets/1/9")
	p.waitEvaluates("a ticket without the article named", articleInHand, "#tickets/1 ticket-heading of 1")
	p.waitEvaluates("its links", `document.querySelector('#ticket-links').dataset.record ?? ''`, "1")
	p.goToAddress("tickets/1/3")
	p.waitEvaluates("the article named", articleInHand, "#tickets/1 3 of 1 3")
}

// The ticket list's address says what it shows - the team or the words it was
// asked for, with its own filter and its order - and the browser's tab is called
// after it, so that a reload brings the same list back, a ticket opened from it is
// left for it, and it can be sent to a colleague. Asked for nothing, it is the
// list as it opens for whoever looks at it.
func TestTheTicketListsAddressSaysWhatItShows(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const printers = await send('/queues', { name: 'Printers', parentId: desk.id });
		for (const [title, queue] of [['Alpha printer', desk], ['Beta printer', printers], ['Gamma screen', desk],
			['Delta printer', desk]]) {
			await send('/tickets', { title, queueId: queue.id, body: 'It jams.' });
		}
		const closed = (await api('/ticket-states')).items.find((state) => state.name === 'closed');
		const gone = await send('/tickets', { title: 'Old printer', queueId: printers.id, body: 'It is gone.' });
		await api('/tickets/' + gone.id, { method: 'PUT', body: JSON.stringify({ stateId: closed.id }) });`)
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("every ticket still to do", listedTitles, "Delta printer|Gamma screen|Beta printer|Alpha printer")

	var desk string

	p.evalJSON(`JSON.stringify(String(cache.ticketQueues.find((queue) => queue.name === 'Service Desk').id))`, &desk)

	const (
		named  = `location.hash + ' ' + document.title`
		stands = `[document.querySelector('#ticket-list-said').textContent, ` + teamMarked + `,
			document.querySelector('` + ticketWords + `').value, ...['q', 'only'].map((name) =>
				document.querySelector('#form-ticket-narrow').elements[name].value),
			[...document.querySelectorAll('#table-tickets th[aria-sort]')].map((heading) =>
				heading.dataset.sort + ' ' + heading.getAttribute('aria-sort')), ` + listedTitles + `].join(' / ')`
	)

	for _, list := range []struct {
		shows         string
		ask           func()
		named, stands string
	}{
		{"what it opens with", func() {}, "#tickets Tickets: All teams – QubitDesk",
			"All teams · 4 tickets / All teams /  /  /  /  / Delta printer|Gamma screen|Beta printer|Alpha printer"},
		{"every ticket there is", func() {
			p.run("take the only criterion away", p.click("#ticket-search-more"), p.click(`#form-ticket-filter [name="unfinished"]`),
				p.click("#ticket-search-more"))
		}, "#tickets?sort=created Tickets: Search result – QubitDesk",
			"Search result · 5 tickets / All teams /  /  /  /  / Old printer|Delta printer|Gamma screen|Beta printer|Alpha printer"},
		{"a team", func() { p.pickTeam("Service Desk") },
			"#tickets?queue=" + desk + "&unfinished=true Tickets: Service Desk – QubitDesk",
			"Service Desk · 3 tickets / Service Desk /  /  /  /  / Delta printer|Gamma screen|Alpha printer"},
		{"words looked for in the team", func() { p.submitSearch(ticketWords, "gamma") },
			"#tickets?text=gamma&queue=" + desk + " Tickets: Search result · Service Desk – QubitDesk",
			"Search result · Service Desk · 1 ticket / Service Desk / gamma /  /  /  / Gamma screen"},
		{"a team's tickets, filtered and in another order", func() {
			p.pickTeam("Service Desk")
			p.run("filter and sort the list", p.chooseOption(`#form-ticket-narrow [name="only"]`, "locked=false"),
				p.click(`#table-tickets th[data-sort="title"] .sort-toggle`))
			p.searchFor(`#form-ticket-narrow [name="q"]`, "printer")
		}, "#tickets?queue=" + desk + "&unfinished=true&q=printer&sort=title&order=asc&only=locked%3Dfalse Tickets: Service Desk – QubitDesk",
			"Service Desk · 2 tickets / Service Desk /  / printer / locked=false / title ascending / Alpha printer|Delta printer"},
	} {
		list.ask()
		p.waitEvaluates("what is called after "+list.shows, named, list.named)
		p.waitEvaluates("the list showing "+list.shows, stands, list.stands)

		p.reload()
		p.waitEvaluates(list.shows+", after a reload", stands, list.stands)
		p.waitEvaluates("what is called after it then", named, list.named)
	}
}

// An address that does not open says why, and leads to the nearest place there is: one of a
// place that none of the reader's roles opens, by what the menu calls it, one that names
// nothing there is, and the form for what the reader may only read. A link to one leaves the
// reader where they are. What nobody asked for is not spoken of: an address naming nothing at
// all, and the screen the account was last on where there is none of that name any more.
func TestAnAddressThatDoesNotOpenSaysWhy(t *testing.T) {
	t.Parallel()

	const (
		closed   = "You cannot open “%s”: none of your roles has the right to."
		nothing  = "There is nothing at this address."
		noTeam   = "You may not open a ticket in any team."
		readOnly = "You may read this ticket, but not change it."
	)

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });`)
	p.becomeColleague("Ticket Reader", "Ticket Agent (Service Desk)", "Agent User")
	p.run("the tickets", p.openScreen("tickets"))

	for _, c := range []struct{ address, leads, says string }{
		{"assets", "tickets #tickets", fmt.Sprintf(closed, "Assets")},
		{"assets/2/edit", "tickets #tickets", fmt.Sprintf(closed, "Assets")},
		{"assetsetup", "tickets #tickets", fmt.Sprintf(closed, "Settings › Assets")},
		{"administration", "tickets #tickets", fmt.Sprintf(closed, "Settings")},
		{"portal/1", "tickets #tickets", fmt.Sprintf(closed, "My tickets")},
		{"reviews", "tickets #tickets", nothing},
		{`"]%`, "tickets #tickets", nothing},
		{"tickets/1/nonsense", "tickets #tickets", nothing},
		{"tickets/new", "tickets #tickets", noTeam},
		{"tickets/1/edit", "ticket #tickets/1", readOnly},
		{"overview/1", "overview #overview", nothing},
		{"", "overview #overview", ""},
	} {
		p.run("clear what was said", chromedp.Evaluate("document.querySelector('#toast').replaceChildren()", nil))
		p.goToAddress(c.address)
		p.waitWhereItLeads("#"+c.address+" typed", c.leads, c.says)

		p.run("stand on "+c.address, chromedp.Evaluate(
			"history.replaceState(null, '', location.pathname + "+jsString("#"+c.address)+")", nil))
		p.reload()
		p.waitWhereItLeads("#"+c.address+" loaded", c.leads, c.says)
	}

	p.goToAddress("tickets/1")
	p.waitWhereItLeads("the ticket", "ticket #tickets/1", "")
	p.run("follow a link to the assets", chromedp.Evaluate(
		"(() => { const link = el('a', { href: '#assets' }); $('#view-ticket').append(link); link.click(); })()", nil))
	p.waitWhereItLeads("a link to the assets", "ticket #tickets/1", fmt.Sprintf(closed, "Assets"))

	p.run("remember a screen that is gone", chromedp.Evaluate(
		"localStorage.setItem('qubitdesk_view_' + me.user.id, 'reviews'); history.replaceState(null, '', location.pathname)", nil))
	p.reload()
	p.waitWhereItLeads("a page opened on nothing", "welcome #welcome", "")
}

// waitWhereItLeads waits for the screen and the address a way leads to and for what is said
// on arriving. Where nothing is to be said that is read once: waited for, it is true as soon
// as whatever was said has faded.
func (p *page) waitWhereItLeads(way, leads, says string) {
	p.t.Helper()

	const said = `[...document.querySelectorAll('#toast .toast-text')].map((note) => note.textContent).join(' ')`

	if says != "" {
		p.waitEvaluates("where "+way+" leads", screenAndAddress+" + ' ' + "+said, leads+" "+says)

		return
	}

	p.waitEvaluates("where "+way+" leads", screenAndAddress, leads)

	var read string

	if p.run("read what "+way+" says", chromedp.Evaluate(said, &read)); read != "" {
		p.t.Errorf("%s says %q, want nothing", way, read)
	}
}

// An address opened by somebody not signed in waits for them: what a link sent
// to them names is what they see once they are, whether the page was loaded with
// it or had the sign-in form up already.
//
// The ticket is asked for once the list has been signed out of. The screen that was
// left stood on under the sign-in form, and the ticket list, read for whoever signed
// in next, took itself for shown and wrote its own address over the ticket's.
func TestAnAddressOpenedSignedOutIsLedToAfterSigningIn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, workerEmail, workerPassword)
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });`)

	for _, arrival := range []struct {
		how  string
		wait func()
	}{{"typed over the sign-in form", p.atRest}, {"loaded", p.reloadSignedOut}} {
		for _, leads := range []struct{ address, view, shows, words string }{
			{"tickets?text=alpha", "view-tickets", "#ticket-list-said", "Search result · 1 ticket"},
			{"tickets/1", "view-ticket", "#ticket-heading", "Alpha printer"},
		} {
			p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
			p.waitEvaluates("what is left of the last account on the tab and in its address", "document.title + location.hash", "QubitDesk")
			p.goToAddress(leads.address)
			arrival.wait()
			p.signIn(workerEmail, workerPassword)
			p.waitGone("#login-screen")
			p.settled()
			p.settleWelcome()
			p.waitEvaluates("where the address "+arrival.how+" leads",
				`document.querySelector('.view:not([hidden])').id + ' ' + location.hash`, leads.view+" #"+leads.address)
			p.waitForText(leads.shows, leads.words)
		}
	}
}

// What an address asks the ticket list for is shown once it is there to be shown,
// and not at all to somebody who has gone on to another screen by then.
func TestAListOnItsWayDoesNotComeOverTheScreenGoneOnTo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("to the changes", p.openScreen("changes"))
	p.holdTheAnswerTo("GET /tickets?")
	p.goToAddress("tickets?text=printer")
	p.awaitTheHeldRequest()

	if view := p.shownView(); view != "changes" {
		t.Errorf("the list has not been answered yet, and the screen shown is %q", view)
	}

	p.run("on to the assets", p.openScreen("assets"))
	p.answerTheHeldRequest()

	if view := p.shownView(); view != "assets" {
		t.Errorf("the reader went on to the assets before the list came, and the screen shown is %q", view)
	}

	p.waitEvaluates("the address", "location.hash", "#assets")
}

// A press on a ticket's link that asks for a tab or a window of its own is left to
// the browser, and only a press alone is followed by the page.
func TestATicketsLinkOpensInATabOfItsOwn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });`)
	p.run("open the tickets", p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Alpha printer")

	var left struct{ Tab, Window, Plain bool }

	p.evalJSON(`(() => {
		const link = document.querySelector('#table-tickets tbody a.link');
		const leftToTheBrowser = (keys) => {
			const press = new MouseEvent('click', { bubbles: true, cancelable: true, ...keys });
			window.addEventListener('click', (e) => { press.left = !e.defaultPrevented; e.preventDefault(); }, { once: true });
			link.dispatchEvent(press);
			return press.left;
		};
		return JSON.stringify({ tab: leftToTheBrowser({ ctrlKey: true }), window: leftToTheBrowser({ shiftKey: true }),
			plain: leftToTheBrowser({}) });
	})()`, &left)

	if !left.Tab || !left.Window || left.Plain {
		t.Errorf("left to the browser: a press with Ctrl %t, with Shift %t, alone %t; want the first two only", left.Tab, left.Window, left.Plain)
	}
}

// goToAddress types an address into the address bar.
func (p *page) goToAddress(address string) {
	p.t.Helper()

	p.run("go to "+address, chromedp.Evaluate("location.hash = "+jsString(address), nil))
}
