//go:build browser

package browser

import (
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// whatTheBarBegins is what the bar offers to begin: its word, what it is called and where
// it leads, and behind it every record there is a choice of.
const whatTheBarBegins = `(() => {
	const bar = document.querySelector('#create');
	if (!bar.checkVisibility()) return 'nothing';

	const here = bar.querySelector('#create-here');
	const choice = bar.querySelector('#create-more').checkVisibility()
		? [...bar.querySelectorAll('#create-menu [role="menuitem"]')].map((line) => line.textContent.trim()).join(', ')
		: 'no choice';

	return [here.textContent.trim(), here.getAttribute('aria-label'), here.getAttribute('href'), choice].join(' | ');
})()`

// everyRecord is the choice of whoever may make every kind of record.
const everyRecord = "Ticket, Asset, Organisation, Contact, FAQ article, Change"

// The bar begins a record of the place on show and is named after it, at a press as with
// N; at a place that keeps none it begins a ticket.
func TestTheBarBeginsARecordOfThePlaceOnShow(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	places := []struct{ view, begins, form, away string }{
		{"overview", "Ticket | New: Ticket | #tickets/new", "#form-ticket", "#ticket-cancel"},
		{"assets", "Asset | New: Asset | #assets/new", "#form-asset", "#asset-cancel"},
		{"customers", "Organisation | New: Organisation | #organisations/new", "#form-organisation", "#organisation-cancel"},
		{"faq", "FAQ article | New: FAQ article | #faq/new", "#form-faq-article", "#faq-article-cancel"},
		{"changes", "Change | New: Change | #changes", "#form-itsmchange", "#itsmchange-cancel"},
		{"tickets", "Ticket | New: Ticket | #tickets/new", "#form-ticket", "#ticket-cancel"},
	}

	for _, way := range []string{"a press", "N"} {
		for _, place := range places {
			p.run("go to "+place.view, p.openScreen(place.view))
			p.waitEvaluates("what the bar begins at "+place.view, whatTheBarBegins, place.begins+" | "+everyRecord)

			if way == "N" {
				p.pressOnThePage("n")
			} else {
				p.run("press the bar's plus", p.click("#create-here"))
			}

			p.run(way+" brings up "+place.form, chromedp.WaitVisible(place.form, chromedp.ByQuery), p.click(place.away))
			p.waitGone(place.form)
		}
	}

	// Of the two kinds the customers' place keeps, the one whose record is on show.
	p.makeThroughTheAPI(`await send('/contacts', { lastName: 'Anders' });`)
	p.goToAddress("contacts/2")
	p.waitEvaluates("what the bar begins at a contact", whatTheBarBegins, "Contact | New: Contact | #contacts/new | "+everyRecord)
	p.run("back to the tickets", p.openScreen("tickets"))

	// In another language with the rest of the page, not only once everything has been
	// loaded again.
	p.holdTheAnswerTo("GET /me")
	p.run("switch to German", p.chooseOption("#language-picker", "de"), saveTheAppearance())
	p.awaitTheHeldRequest()
	p.waitEvaluates("what the bar begins in German", whatTheBarBegins,
		"Ticket | Neu: Ticket | #tickets/new | Ticket, Asset, Organisation, Kontakt, FAQ-Artikel, Change")
	p.answerTheHeldRequest()
}

// Behind the plus any other record is begun from wherever the reader is, at the place it
// is kept at, and the keyboard goes back to where it was once that is given up, by its
// button or by the browser's way back. Nor does it lose its line to the page being read
// again while the choice is open, as it is after a save.
func TestAnyRecordIsBegunFromWhereverTheReaderIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("the tickets", p.openScreen("tickets"))

	p.run("open the choice from the keyboard", chromedp.Focus("#create-more", chromedp.ByID),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.WaitVisible("#create-menu", chromedp.ByID),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown))
	p.waitEvaluates("the line the keyboard is on", `document.activeElement.textContent.trim()`, "Contact")

	var line string

	p.awaitJSON(`refreshAll().then(() => document.activeElement.textContent.trim().slice(0, 40))`, &line)

	if line != "Contact" {
		t.Errorf("the page was read again under the open choice, and the keyboard is on %q, want the line it was on", line)
	}

	p.run("choose it", chromedp.KeyEvent(kb.Enter), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.waitEvaluates("where the keyboard is", `document.activeElement.closest('form')?.getAttribute('id') ?? ''`, "form-contact")

	if view := p.shownView(); view != "contact-form" || p.visible("#create-menu") {
		t.Errorf("a contact was begun from the tickets, and the screen is %q, the choice still open: %v",
			view, p.visible("#create-menu"))
	}

	const whereTheKeyboardIs = screenAndAddress + ` + ' ' + document.activeElement.id`

	p.run("give it up", p.click("#contact-cancel"))
	p.waitEvaluates("where giving it up leads", whereTheKeyboardIs, "tickets #tickets create-more")

	p.run("begin a ticket from the keyboard", chromedp.Focus("#create-here", chromedp.ByID), chromedp.KeyEvent(kb.Enter))
	p.waitShown("#form-ticket")
	p.run("give that up", p.click("#ticket-cancel"))
	p.waitEvaluates("where giving that up leads", whereTheKeyboardIs, "tickets #tickets create-here")

	p.run("begin an organisation", p.click("#create-more"), chromedp.WaitVisible("#create-menu", chromedp.ByID),
		p.click(`#create-menu [data-new="organisation"]`))
	p.waitShown("#form-organisation")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", whereTheKeyboardIs, "tickets #tickets create-more")

	p.run("begin it again", p.click("#create-more"), chromedp.WaitVisible("#create-menu", chromedp.ByID),
		p.click(`#create-menu [data-new="organisation"]`))
	p.waitShown("#form-organisation")
	p.writeInTheCustomersForm("organisation", "name", "Harbour Logistics")
	p.run("add it, and begin a contact of it", p.click("#organisation-submit"), p.click("#organisation-new-contact"))
	p.waitShown("#form-contact")
	p.run("give the contact up", p.click("#contact-cancel"))
	p.waitEvaluates("where giving the contact up leads", whereTheKeyboardIs, "organisation #organisations/1 organisation-heading")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads from the organisation", whereTheKeyboardIs, "tickets #tickets create-more")
}

// Only what the account may make is offered: no choice where it is one kind of record, and
// nothing at all, by the key no more than by the bar, where it is none - a ticket to whoever
// works in no team but one that is retired, and an asset to whoever maintains none of the
// classes. The tour shows the form for a ticket to whoever may open one.
func TestTheBarOffersOnlyWhatTheAccountMayMake(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`const keeper = await send('/roles', { name: 'Old desk', permissions: ['tickets:read', 'tickets:create'] });
		const desk = await send('/queues', { name: 'Old desk', access: [{ roleId: keeper.id, level: 'write' }] });
		await api('/queues/' + desk.id, { method: 'PUT', body: JSON.stringify({ validity: 'invalid' }) });`)

	for _, account := range []struct {
		email  string
		roles  []string
		begins string
	}{
		{"opens@example.com", []string{"Ticket Agent", "Agent User"}, "Ticket | New: Ticket | #tickets/new | no choice"},
		{"keeps@example.com", []string{"Customer Manager", "Ticket Reader", "Agent User"},
			"Organisation | New: Organisation | #organisations/new | Organisation, Contact"},
		{"waits@example.com", []string{"Old desk", "Ticket Reader", "Asset Maintainer Base Permission", "Agent User"}, "nothing"},
		{"reads@example.com", []string{"Ticket Reader", "Agent User"}, "nothing"},
	} {
		p.createAccount(t, account.email, "what-they-may-make-1", account.roles...)
		p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
		p.signIn(account.email, "what-they-may-make-1")
		p.waitGone("#login-screen")
		p.settled()
		p.settleWelcome()

		p.run("the tickets", p.openScreen("tickets"))
		p.waitEvaluates("what the bar offers "+account.email, whatTheBarBegins, account.begins)
		p.waitEvaluates("whether the tour shows the form for a ticket to "+account.email,
			`String(applicableTourSteps().some((step) => step.target === '#form-ticket'))`,
			strconv.FormatBool(strings.Contains(account.begins, "#tickets/new")))

		if account.begins == "nothing" {
			p.pressOnThePage("n")
			p.settled()

			if view := p.shownView(); view != "tickets" {
				t.Errorf("N led %s, who may make nothing, to %q", account.email, view)
			}
		}

		p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
		p.readyAdminAgain()
	}
}

// A telephone's bar has room for a plus alone, large enough for a finger: it opens the
// choice, on the screen and with lines a finger can press, and for whoever has none it
// begins the one kind of record there is.
func TestOnATelephoneThePlusOpensTheChoice(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createAccount(t, workerEmail, workerPassword, "Ticket Agent", "Agent User")

	plus := func(selector, name string) {
		t.Helper()

		var read struct {
			Width, Height float64
			Name          string
			Shown, Word   bool
		}

		p.evalJSON(`JSON.stringify((() => {
			const plus = document.querySelector('`+selector+`');
			const box = plus.getBoundingClientRect();
			const word = plus.querySelector('span')?.getBoundingClientRect();

			return {
				width: box.width, height: box.height, name: plus.getAttribute('aria-label'),
				shown: [...plus.querySelectorAll('svg')].some((mark) => mark.checkVisibility()),
				word: (word?.width ?? 0) > 1,
			};
		})())`, &read)

		if read.Width != 44 || read.Height != 44 || read.Name != name || !read.Shown || read.Word {
			t.Errorf("a telephone's plus is %+v; want 44 by 44, called %q, a mark and no word on it", read, name)
		}
	}

	telephone := chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch)

	p.run("a telephone", telephone)
	plus("#create-more", "Choose what to create")

	if p.visible("#create-here") {
		t.Error("beside the plus that opens the choice stands a second one")
	}

	p.run("open the choice", p.click("#create-more"), chromedp.WaitVisible("#create-menu", chromedp.ByID))

	var menu struct {
		Left, Right, Lowest float64
		Lines               int
	}

	p.evalJSON(`JSON.stringify((() => {
		const menu = document.querySelector('#create-menu');
		const box = menu.getBoundingClientRect();
		const lines = [...menu.querySelectorAll('[role="menuitem"]')];

		return {
			left: box.left, right: box.right, lines: lines.length,
			lowest: Math.min(...lines.map((line) => line.getBoundingClientRect().height)),
		};
	})())`, &menu)

	if menu.Left < 0 || menu.Right > 360 || menu.Lowest < 44 || menu.Lines != 6 {
		t.Errorf("the choice stands from %.0f to %.0f of 360, %d lines, the lowest %.0fpx high; want six on the screen of 44 at the least",
			menu.Left, menu.Right, menu.Lines, menu.Lowest)
	}

	p.run("choose an asset", p.click(`#create-menu [data-new="asset"]`), chromedp.WaitVisible("#form-asset", chromedp.ByID))

	p.run("sign out, on a wide screen", chromedp.EmulateViewport(1280, 900), pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("a telephone", telephone)
	plus("#create-here", "New: Ticket")

	if p.visible("#create-more") {
		t.Error("whoever makes one kind of record is offered a choice")
	}

	p.beginATicket()
}
