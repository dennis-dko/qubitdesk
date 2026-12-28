//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

// readyToldAgent signs in an agent who was told that a printer and then a scanner
// broke down, and who is told again whenever somebody writes in either - one of the usual
// roles unless others are named. The agent is there before the tickets are, because a
// notification is sent to whoever is around a ticket when something happens to it.
func (p *page) readyToldAgent(roles ...string) {
	p.t.Helper()

	if len(roles) == 0 {
		roles = workerRoles
	}

	p.readyAdmin()
	p.createAccount(p.t, workerEmail, workerPassword, roles...)

	p.makeThroughTheAPI(`window.colleague = (await send('/me/tokens', { name: 'A colleague', expiresInDays: 1 })).secret;
		await send('/notification-definitions', { name: 'Around the desk', events: ['TicketCreate', 'ArticleCreate'],
			recipients: ['AgentWritePermissions'],
			messages: [{ language: 'en', subject: 'New: <QBD_TICKET_Title>', body: 'Something came in at the desk.' }] });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		for (const title of ['Printer', 'Scanner']) await send('/tickets', { title, queueId: desk.id, body: 'It jams.' });`)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()
}

// toldAtTheBell is what the bell on the bar says of itself and of what stands behind it,
// each of the latest by its ticket and with a star while it is unread.
const toldAtTheBell = `[document.querySelector('#told-open').getAttribute('aria-label'),
	document.querySelector('#told-menu .row-menu-head')?.textContent ?? document.querySelector('#told-menu').textContent,
	[...document.querySelectorAll('#told-menu .told-line')].map((line) =>
		line.querySelector('.told-subject').textContent.replace('New: ', '') + (line.matches('.unread') ? '*' : '')).join(', '),
].join(' | ')`

// theBell is what the bell says of itself, the colour of its ground and of its sign, and
// what stands behind it, group by group with a star at what is unread.
const theBell = `[document.querySelector('#told-open').getAttribute('aria-label'),
	[...document.querySelectorAll('#told-open, #told-open > .sign')].map((node) => node.dataset.tone).join('/'),
	...[...document.querySelectorAll('#told-menu .row-menu-group')].map((group) => [...group.children].map((line) =>
		(line.querySelector('.told-subject') ?? line).textContent + (line.matches('.unread') ? '*' : '')).filter(Boolean).join(', '))].join(' | ')`

// The bell on the bar says on every screen how much an agent was told and has not read, and
// holds the latest of it. A line opens its ticket, which reads what was told about it, and
// the rest are marked read together, after which nothing asks for that any more.
func TestTheBellHoldsWhatAnAgentWasTold(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()

	p.run("the knowledge base", p.openScreen("faq"))
	p.waitEvaluates("what the agent was told", toldAtTheBell, "Notifications: 2 | Tickets (2) | Scanner*, Printer*")

	p.run("open the bell", p.click("#told-open"))
	p.waitShown("#told-menu")
	p.waitEvaluates("what a line says beside its subject", `(() => {
		const line = document.querySelector('#told-menu .told-line');
		const [mark, said, , time, text] = line.children;
		return [mark.dataset.tone, said.textContent, time.dateTime ? 'when' : '', time.title ? 'the day as well' : '', text.textContent].join(', ');
	})()`, "blue, Unread, when, the day as well, Something came in at the desk.")

	p.run("open the printer from what was said", p.click(`#told-menu .told-line:last-child`), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Printer")
	p.waitGone("#told-menu")
	p.waitEvaluates("what is left to read", toldAtTheBell, "Notifications: 1 | Tickets (1) | Scanner*, Printer")

	p.run("read the rest", p.click("#told-open"), p.click(`#told-menu [data-told="read"]`))
	p.waitEvaluates("nothing left to read", toldAtTheBell, "Notifications: 0 | Tickets | Scanner, Printer")
	p.waitEvaluates("what the bell still offers, and how it is drawn", `[
		...[...document.querySelectorAll('#told-menu [data-told]')].map((offer) => offer.dataset.told),
		...[...document.querySelectorAll('#told .sign')].map((sign) => sign.dataset.tone)].join(' ')`, "all grey grey grey")
}

// What an agent is told while the bell is open joins the lines without closing it, with the
// focus on the line that had it, and on the first once that line is one of the latest no
// more. The bell holds twenty of them; the card under My account goes further back.
func TestTheBellFollowsWhatAnAgentIsTold(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.run("open the tickets", p.openScreen("tickets"))

	const focused = `document.activeElement.querySelector?.('.told-subject')?.textContent + ' of '
		+ [...document.querySelectorAll('#told-menu .told-line')].indexOf(document.activeElement)`

	p.waitEvaluates("what the agent was told", toldAtTheBell, "Notifications: 2 | Tickets (2) | Scanner*, Printer*")
	p.run("go to the printer's line from the keyboard", chromedp.Focus("#told-open", chromedp.ByQuery),
		chromedp.KeyEvent(kb.ArrowDown), chromedp.KeyEvent(kb.ArrowDown))
	p.waitEvaluates("the line with the focus", focused, "New: Printer of 1")

	p.colleagueWrites("Scanner", "It scans nothing but black.")
	p.waitEvaluates("told without asking", toldAtTheBell, "Notifications: 3 | Tickets (3) | Scanner*, Scanner*, Printer*")
	p.waitEvaluates("the focus where it was", focused, "New: Printer of 2")

	// The scanner's ticket is the second there is, and a session is not counted as the
	// colleague's token is.
	colleague := adminSession(t, p)
	for told := range 20 {
		adminCall(t, colleague, p.app.BaseURL(), http.MethodPost, "/tickets/2/articles",
			map[string]any{"body": fmt.Sprintf("Page %d is black as well.", told+1)})
	}

	p.waitEvaluates("the latest twenty", toldAtTheBell,
		"Notifications: 23 | Tickets (23) | "+strings.TrimSuffix(strings.Repeat("Scanner*, ", 20), ", "))
	p.waitEvaluates("the focus on the first of them", focused, "New: Scanner of 0")

	const scrolled = `String(document.querySelector('#told-menu').scrollTop)`

	p.run("scroll to the ones before", chromedp.Evaluate(`void (document.querySelector('#told-menu').scrollTop = 200)`, nil))
	p.waitEvaluates("the lines scrolled", scrolled, "200")
	p.colleagueWrites("Printer", "It jams again.")
	p.waitEvaluates("one more", `document.querySelector('#told-open').getAttribute('aria-label')`, "Notifications: 24")
	p.waitEvaluates("the lines where they were", scrolled, "200")

	p.run("ask for all of them", p.click(`#told-menu [data-told="all"]`))
	p.waitShown("#told-card")
	p.waitEvaluates("everything the agent was told", `String(document.querySelectorAll('#table-told tbody tr').length)`, "24")
	p.waitEvaluates("the card under the bar", `(() => {
		const under = document.querySelector('.topbar').getBoundingClientRect().bottom;
		const from = document.querySelector('#told-card').getBoundingClientRect().top - under;
		return from > -1 && from < 40 ? 'yes' : 'from ' + from;
	})()`, "yes")
}

// All of what an agent was told stands under My account, the ones not read yet standing
// out. One is read where it stands or by opening its ticket, or all are at once, and the
// bell says so too.
func TestEverythingAnAgentWasToldIsUnderTheirAccount(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()

	const unread = `[...document.querySelectorAll('#table-told tbody tr.unread .told-subject')]
		.map((subject) => subject.textContent.replace('New: ', '')).join(', ')`

	p.run("open My account", p.openFromTheAccount("settings"))
	p.showTabOf("#told-card")
	p.waitEvaluates("what the agent was told", unread, "Scanner, Printer")

	p.run("read the scanner's where it stands", p.click("#table-told tbody tr:first-child td.actions button.link"))
	p.waitEvaluates("what is left on the card", unread, "Printer")
	p.waitEvaluates("what is left at the bell", toldAtTheBell, "Notifications: 1 | Tickets (1) | Scanner, Printer*")

	p.colleagueWrites("Scanner", "It scans nothing but black.")
	p.waitEvaluates("told without asking", unread, "Scanner, Printer")

	p.run("read the rest", p.click("#told-all-read"))
	p.waitGone("#table-told tbody tr.unread")
	p.waitGone("#told-all-read")
	p.waitEvaluates("nothing left at the bell", toldAtTheBell, "Notifications: 0 | Tickets | Scanner, Scanner, Printer")

	p.run("open the printer from the card", p.click("#table-told tbody tr:last-child a.told-subject"),
		chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Printer")
}

// An agent nobody told anything finds the bell saying so, quietly, and Escape puts the
// words away although they hold no line for the focus to stand on.
func TestTheBellSaysWhereNothingWasTold(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.waitEvaluates("nothing told", toldAtTheBell, "Notifications: 0 | Nothing yet. | ")
	p.waitEvaluates("how the bell is drawn", `document.querySelector('#told-open .sign').dataset.tone + document.querySelectorAll('#told-open.unread').length`, "grey0")

	p.run("open the bell from the keyboard", chromedp.Focus("#told-open", chromedp.ByQuery), chromedp.KeyEvent(kb.Enter))
	p.waitShown("#told-menu")
	p.run("put it away", chromedp.KeyEvent(kb.Escape))
	p.waitGone("#told-menu")
	p.waitEvaluates("the focus", `document.activeElement.id`, "told-open")

	// In another language with the rest of the page, not only once it was asked again.
	p.holdTheAnswerTo("GET /me/notifications")
	p.run("switch to German", p.chooseOption("#language-picker", "de"), saveTheAppearance())
	p.awaitTheHeldRequest()
	p.waitEvaluates("the bell in German", toldAtTheBell, "Benachrichtigungen: 0 | Noch nichts. | ")
	p.answerTheHeldRequest()
}

// What was told about a ticket the agent reaches no more is read by pressing it as well, or
// the bell would count it for good.
func TestWhatWasToldAboutATicketOutOfReachIsReadByPressingIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent("Ticket Agent Base Permission", "Ticket Agent (Service Desk)")
	p.waitEvaluates("what the agent was told", toldAtTheBell, "Notifications: 2 | Tickets (2) | Scanner*, Printer*")

	// The printer's ticket, the first there is, goes to a team the agent has no part in.
	colleague := adminSession(t, p)

	var teams struct {
		Items []struct {
			ID   uint
			Name string
		}
	}

	if err := json.Unmarshal(adminCall(t, colleague, p.app.BaseURL(), http.MethodGet, "/queues", nil), &teams); err != nil {
		t.Fatal(err)
	}

	for _, team := range teams.Items {
		if team.Name == "Junk" {
			adminCall(t, colleague, p.app.BaseURL(), http.MethodPut, "/tickets/1", map[string]any{"queueId": team.ID})
		}
	}

	p.run("open the printer from what was said", p.click("#told-open"), p.click("#told-menu .told-line:last-child"))
	p.waitForText("#toast", "not found")
	p.waitEvaluates("what is left to read", toldAtTheBell, "Notifications: 1 | Tickets (1) | Scanner*, Printer")
}

// Opening a ticket reads everything the agent was told about it, whatever way it is
// opened, or the notifications would go on calling new what has just been read; what they
// were told about any other ticket stays unread.
func TestOpeningATicketReadsWhatAnAgentWasToldAboutIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.colleagueWrites("Printer", "It jams again.")

	p.run("open the tickets", p.openScreen("tickets"))
	p.waitEvaluates("what the agent was told", toldAtTheBell, "Notifications: 3 | Tickets (3) | Printer*, Scanner*, Printer*")

	p.openTicketTitled("Printer")
	p.waitEvaluates("what is left once the printer was opened from the list", toldAtTheBell,
		"Notifications: 1 | Tickets (1) | Printer, Scanner*, Printer")
}

// On a telephone the bell is a line of More's sheet, with a dot on More itself while there
// is something to read. What stands behind it fits the screen and a thumb, stays clear of
// the bell as it grows, and puts the sheet away where a line of it is chosen. Signing out
// leaves nothing of it.
func TestOnATelephoneTheBellStandsBehindMore(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.run("a small telephone", chromedp.EmulateViewport(360, 600, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.waitShown("#dock-news")
	p.waitGone("#told-open")

	p.run("open More", p.click("#nav-toggle"))
	p.waitShown("#told-open")
	p.waitEvaluates("the bell by its name", `document.querySelector('#told-open').innerText.replace(/\s+/g, ' ')`, "Notifications 2")

	// Where it stands in the sheet, low enough for its menu to open over it.
	p.run("open the bell", chromedp.Evaluate(`void document.querySelector('#told-open').click()`, nil))
	p.waitShown("#told-menu")
	p.colleagueWrites("Scanner", "It scans nothing but black.")
	p.waitEvaluates("told while it is open", toldAtTheBell, "Notifications: 3 | Tickets (3) | Scanner*, Scanner*, Printer*")

	if small := p.tooSmallToPress("#told"); len(small) > 0 {
		t.Errorf("these are too small to press with a thumb: %v", small)
	}

	p.waitEvaluates("what was told within the screen, clear of its edges and of the bell", `(() => {
		const menu = document.querySelector('#told-menu');
		const box = menu.getBoundingClientRect();
		const bell = document.querySelector('#told-open').getBoundingClientRect();
		return box.left >= 8 && box.right <= innerWidth - 8 && box.top >= 8 && box.bottom <= bell.top
			&& menu.scrollWidth <= menu.clientWidth ? 'yes'
			: [box.left, box.right, box.top, box.bottom, bell.top, menu.scrollWidth, menu.clientWidth].map(Math.round).join(' ');
	})()`, "yes")
	p.saveShot(t, "bell-phone.png")

	p.run("open the scanner", p.click("#told-menu .told-line"), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Scanner")
	p.waitGone("#told-open")
	p.waitEvaluates("what is left to read", toldAtTheBell, "Notifications: 1 | Tickets (1) | Scanner, Scanner, Printer*")
	p.waitShown("#dock-news")

	p.run("read the rest", p.click("#nav-toggle"), p.click("#told-open"), p.click(`#told-menu [data-told="read"]`))
	p.waitGone("#dock-news")

	p.colleagueWrites("Printer", "It jams again.")
	p.waitShown("#dock-news")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.waitEvaluates("what is left of an account that signed out", `document.querySelector('#told').textContent.trim()
		+ [...document.querySelectorAll('#told-open.unread, #told-open[aria-label], #dock-news:not([hidden])')].map((left) => left.id).join(', ')
		+ cache.told.items.length + cache.told.unread`, "00")
}
