//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// readyToldAgent signs in an agent who was told that a printer and then a scanner
// broke down, and who is told again whenever somebody writes in either. The agent is
// there before the tickets are, because a notification is sent to whoever is around a
// ticket when something happens to it.
func (p *page) readyToldAgent() {
	p.t.Helper()

	p.readyAdmin()
	p.createOrdinaryAccount(p.t, workerEmail, workerPassword)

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

// unreadAtTheDesk is what an agent was told and has not read, by the ticket, the latest first.
const unreadAtTheDesk = `[...document.querySelectorAll('#table-told tbody tr.unread .told-subject')]
	.map((subject) => subject.textContent.replace('New: ', '')).join(', ')`

// An agent reads on the Tickets screen what the notifications told them, the
// ones not read yet standing out: opening a ticket from there opens it and
// reads its notification, and the rest are marked read at once.
func TestAnAgentReadsWhatTheyWereToldOnTheTicketsScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`), chromedp.WaitVisible("#told-card", chromedp.ByID))
	p.waitEvaluates("what the agent was told", unreadAtTheDesk, "Scanner, Printer")
	p.waitShown("#told-all-read")

	p.run("open the printer from what was said", chromedp.Evaluate(`[...document.querySelectorAll('#table-told tbody tr')]
		.find((row) => row.textContent.includes('New: Printer')).querySelector('td.actions button.link').click()`, nil),
		chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-heading", "Printer")
	p.waitEvaluates("what is left once the printer was opened from there", unreadAtTheDesk, "Scanner")

	p.run("read the rest", p.click("#ticket-close"), p.click("#told-all-read"))
	p.waitGone("#table-told tbody tr.unread")
	p.waitGone("#told-all-read")
}

// Opening a ticket reads everything the agent was told about it, whatever way it is
// opened, or the notifications would go on calling new what has just been read; what they
// were told about any other ticket stays unread.
func TestOpeningATicketReadsWhatAnAgentWasToldAboutIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyToldAgent()
	p.colleagueWrites("Printer", "It jams again.")

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`), chromedp.WaitVisible("#told-card", chromedp.ByID))
	p.waitEvaluates("what the agent was told", unreadAtTheDesk, "Printer, Scanner, Printer")

	p.openTicketTitled("Printer")
	p.waitEvaluates("what is left once the printer was opened from the list", unreadAtTheDesk, "Scanner")
}
