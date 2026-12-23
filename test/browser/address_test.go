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
// focus on the link that was pressed. Forward and a reload come back to the
// ticket, and the way back to the list on its own screen is a step back as well
// rather than one on, which a later Back would open the ticket from again.
func TestBackLeadsFromATicketToWhereItWasOpened(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (let i = 1; i <= 12; i++) await send('/tickets', { title: 'Printer ' + i, queueId: desk.id, body: 'It jams.' });`)

	p.run("a window the list is longer than", chromedp.EmulateViewport(1280, 520), p.openScreen("tickets"))
	p.waitForText("#table-tickets tbody", "Printer 12")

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
	list := fmt.Sprintf("view-tickets #tickets %d %s QubitDesk", pressed.Scrolled, pressed.Address)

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
		fmt.Sprintf("view-tickets #tickets 0 %s QubitDesk", pressed.Address))
	p.waitEvaluates("the history", "String(history.length)", fmt.Sprint(pressed.Entries+1))
}

// Every address the page writes can be typed, followed from elsewhere or come
// back to by a reload, and one that names nothing there is leads to the nearest
// place there is - an address nobody can read among them, which threw where it
// was taken apart and left the page dead.
func TestAnAddressLeadsToWhatItNames(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Alpha printer', queueId: desk.id, body: 'It jams.' });`)

	for _, c := range []struct{ address, leads, heading string }{
		{"tickets/1", "ticket #tickets/1", "Alpha printer"},
		{"tickets/new", "ticket-form #tickets/new", "Open a ticket"},
		{"tickets/1/edit", "ticket-form #tickets/1/edit", "Correct Ticket#"},
		{"changes", "changes #changes", ""},
		{"tickets/1/nonsense", "tickets #tickets", ""},
		{"tickets/404", "tickets #tickets", ""},
		{"changes/1", "changes #changes", ""},
		{"%", "changes #changes", ""},
	} {
		for how, ask := range map[string]func(){
			"typed": func() { p.goToAddress(c.address) },
			"loaded": func() {
				p.run("stand on "+c.address, chromedp.Evaluate(
					"history.replaceState(null, '', "+jsString("#"+c.address)+")", nil))
				p.reload()
			},
		} {
			ask()
			p.waitEvaluates("#"+c.address+" "+how, `document.querySelector('.view:not([hidden])').id.slice(5) + ' ' + location.hash`, c.leads)

			if view, _, _ := strings.Cut(c.leads, " "); c.heading != "" {
				p.waitForText("#view-"+view+" h2", c.heading)
			}
		}
	}

	p.goToAddress("tickets/404")
	p.waitForText("#toast", "not found")
}

// An address opened by somebody not signed in waits for them: what a link sent
// to them names is what they see once they are, whether the page was loaded with
// it or had the sign-in form up already.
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
		p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
		p.goToAddress("tickets/1")
		arrival.wait()
		p.signIn(workerEmail, workerPassword)
		p.waitGone("#login-screen")
		p.settled()
		p.settleWelcome()
		p.waitEvaluates("where the address "+arrival.how+" leads",
			`document.querySelector('.view:not([hidden])').id + ' ' + location.hash`, "view-ticket #tickets/1")
		p.waitForText("#ticket-heading", "Alpha printer")
	}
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
