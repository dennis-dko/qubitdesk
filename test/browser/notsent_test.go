//go:build browser

package browser

import (
	"net/http"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// An answer by mail that the server turned away reached nobody, so whoever wrote it is told
// without asking: the bell turns red on every screen and names it before anything else, with
// whom it did not reach and why. Marking everything read leaves it standing, because
// it is read in its ticket alone. Its line opens the ticket at the answer, Back leads to where
// it was pressed, and the bell is calm again.
func TestAnAnswerThatWasNotSentIsToldAtTheBell(t *testing.T) {
	t.Parallel()

	// What it says, the colour of its ground and of its sign, and what stands behind it, with a star at what is unread.
	const theBell = `[document.querySelector('#told-open').getAttribute('aria-label'),
		[...document.querySelectorAll('#told-open, #told-open > .sign')].map((node) => node.dataset.tone).join('/'),
		...[...document.querySelectorAll('#told-menu .row-menu-group')].map((group) => [...group.children].map((line) =>
			(line.querySelector('.told-subject') ?? line).textContent + (line.matches('.unread') ? '*' : '')).join(', '))].join(' | ')`

	smtp := smtptest.Start(t, "", "")
	smtp.Refuse("carl@example.com")

	p := open(t)
	p.readyToldAgent()

	adminCall(t, adminSession(t, p), p.app.BaseURL(), http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "from": "desk@example.com",
	})

	// The third article there is, between what the ticket was opened with and a note.
	p.makeThroughTheAPI(`await send('/tickets/1/articles', { channel: 'email', to: 'carl@example.com', body: 'It is fixed.' });
		await send('/tickets/1/articles', { body: 'Carl was told.' });`)
	p.run("the knowledge base", p.openScreen("faq"))
	p.waitEvaluates("the bell while the answer waits", theBell, "Notifications: 2 | blue/blue | Tickets (2), New: Scanner*, New: Printer*")

	p.waitEvaluatesWithin(90*time.Second, "the bell once it was turned away", theBell,
		"Notifications: 3, Emails not sent (1) | red/red | Emails not sent (1), Printer* | Tickets (2), New: Scanner*, New: Printer*")
	p.waitEvaluates("what it says as it is pointed at, whom the answer did not reach and why",
		`document.querySelector('#told-open').title + ' | ' + document.querySelector('#told-menu .told-text').textContent`,
		"Notifications, Emails not sent (1) | carl@example.com: 550 5.1.1 No such user here. 5.1.1 Check the address.")

	p.run("mark everything read", p.click("#told-open"), p.click(`#told-menu [data-told="read"]`))
	p.waitEvaluates("what stays", theBell,
		"Notifications: 1, Emails not sent (1) | red/red | Emails not sent (1), Printer* | Tickets, New: Scanner, New: Printer")

	p.run("open the answer", p.click("#told-open"), p.click("#told-menu .told-line"), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitEvaluates("the answer under the reader's eyes", articleInHand, "#tickets/1 3 of 1 3")
	p.waitEvaluates("the bell once it is read", theBell, "Notifications: 0 | grey/grey | Tickets, New: Scanner, New: Printer")

	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", "document.querySelector('.view:not([hidden])').id", "view-faq")
}
