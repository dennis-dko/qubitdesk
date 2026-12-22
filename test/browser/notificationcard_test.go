//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A notification is set up on the ticket setup screen: the events and the
// recipients it names, the tickets it is about, and what it says in the
// languages it speaks, by mail and to an agent who is away as well. A language
// left empty is not spoken, and one half written asks for the rest rather than
// being sent to be refused. Opened again, the form shows the notification as it
// was saved, what it says as it was formatted.
func TestANotificationIsSetUpOnTheTicketSetupScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.openScreen("communication"), p.startCreating("notification"))

	const english = `#notification-messages [data-language="en"]`

	const german = `#notification-messages [data-language="de"]`

	p.run("name it and say when and to whom",
		chromedp.SetValue(`#form-notification [name="name"]`, "Opened at the desk", chromedp.ByQuery),
		chromedp.Evaluate(`document.querySelector('#notification-events [data-event="TicketCreate"]').click();
			document.querySelector('#notification-recipients [data-recipient="AgentWritePermissions"]').click();
			document.querySelector('#notification-senders [data-sender="customer"]').click();`, nil),
		p.askForQueue("#notification-filter", "Service Desk"),
		chromedp.SetValue(`#form-notification [name="customerVisible"]`, "true", chromedp.ByQuery),
		chromedp.SetValue(english+`[data-part="subject"]`, "New: <QBD_TICKET_Title>", chromedp.ByQuery),
		writeFormatted(english+`[data-part="body"]`, "<p>Opened <strong>just</strong> now.</p>"))

	required := func(selector string) bool {
		var asked bool

		p.evalJSON(`JSON.stringify(document.querySelector('`+selector+`').required)`, &asked)

		return asked
	}

	if required(german + `[data-part="body"]`) {
		t.Error("the German text is asked for while nothing is written in German")
	}

	p.run("begin the German", chromedp.SetValue(german+`[data-part="subject"]`, "Neu", chromedp.ByQuery))

	if !required(german + `[data-part="body"]`) {
		t.Error("a German subject without a text does not ask for the text, which the server refuses")
	}

	// Emptied from script, because chromedp's SetValue takes an empty value for one
	// it could not set; the input event is the one typing raises.
	p.run("leave the German after all",
		chromedp.Evaluate(`(() => {
			const subject = document.querySelector('`+german+`[data-part="subject"]');
			subject.value = '';
			subject.dispatchEvent(new Event('input', { bubbles: true }));
		})()`, nil),
		chromedp.Click(`#form-notification [name="byMail"]`, chromedp.ByQuery),
		chromedp.Click(`#form-notification [name="despiteOutOfOffice"]`, chromedp.ByQuery),
		p.click("#notification-submit"))
	p.waitForText("#table-notification tbody", "Opened at the desk")

	if row := p.text("#table-notification tbody"); !strings.Contains(row, "Ticket opened") ||
		!strings.Contains(row, "Those who work in its team") {
		t.Errorf("the notification's row reads %q; want its event and its recipients in words", row)
	}

	var saved struct {
		Languages []string `json:"languages"`
		Queues    []uint   `json:"queues"`
		Desk      uint     `json:"desk"`
		ByMail    bool     `json:"byMail"`
		Despite   bool     `json:"despite"`
		Senders   []string `json:"senders"`
		Visible   *bool    `json:"visible"`
	}

	p.awaitJSON(`(async () => {
		const made = (await api('/notification-definitions')).items.find((n) => n.name === 'Opened at the desk');
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		return { languages: made.messages.map((m) => m.language), queues: made.filter.groups[0].conditions[0].values.map(Number), desk: desk.id,
			byMail: made.byMail, despite: made.despiteOutOfOffice, senders: made.articles.senders,
			visible: made.articles.customerVisible };
	})()`, &saved)

	if !slices.Equal(saved.Languages, []string{"en"}) || !slices.Equal(saved.Queues, []uint{saved.Desk}) ||
		!saved.ByMail || !saved.Despite {
		t.Errorf("the server keeps the notification speaking %v about the queues %v, by mail %v, to the absent %v; "+
			"want English about the desk, by mail, to the absent too", saved.Languages, saved.Queues, saved.ByMail,
			saved.Despite)
	}

	if !slices.Equal(saved.Senders, []string{"customer"}) || saved.Visible == nil || !*saved.Visible {
		t.Errorf("the server keeps the notification about articles by %v, seen by the customer %v; want the "+
			"customer's, seen by them", saved.Senders, saved.Visible)
	}

	p.run("open it again", chromedp.Evaluate(`[...document.querySelectorAll('#table-notification tbody tr')]
		.find((row) => row.textContent.includes('Opened at the desk')).querySelector('button.link:not(.danger)').click()`, nil))
	p.waitForText("#notification-form-title", "Opened at the desk")

	if got := p.markupIn(english + `[data-part="body"]`); got != "<p>Opened <strong>just</strong> now.</p>" {
		t.Errorf("the opened notification says %q in English; want it as it was formatted", got)
	}

	var ticked bool

	p.evalJSON(`JSON.stringify(document.querySelector('#notification-events [data-event="TicketCreate"]').checked)`, &ticked)

	var byMail bool

	p.evalJSON(`JSON.stringify(document.querySelector('#form-notification [name="byMail"]').checked)`, &byMail)

	var despite bool

	p.evalJSON(`JSON.stringify(document.querySelector('#form-notification [name="despiteOutOfOffice"]').checked)`,
		&despite)

	var customer bool

	p.evalJSON(`JSON.stringify(document.querySelector('#notification-senders [data-sender="customer"]').checked)`,
		&customer)

	if !customer || p.value(`#form-notification [name="customerVisible"]`) != "true" {
		t.Errorf("the opened notification shows the customer's articles %v, seen by them %q", customer,
			p.value(`#form-notification [name="customerVisible"]`))
	}

	if !ticked || !byMail || !despite || p.value(english+`[data-part="subject"]`) != "New: <QBD_TICKET_Title>" {
		t.Errorf("the opened notification shows its event %v, by mail %v, to the absent %v and its subject %q",
			ticked, byMail, despite, p.value(english+`[data-part="subject"]`))
	}
}

// The usual notifications are set up from their card with one press, and the
// card lists them at once.
func TestTheUsualNotificationsAreSetUpFromTheirCard(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.openScreen("communication"),
		chromedp.WaitVisible("#notification-usual", chromedp.ByID))
	p.run("set up the usual ones", p.click("#notification-usual"))
	p.waitForText("#table-notification tbody", "New ticket in my teams")

	var count int

	p.awaitJSON(`api('/notification-definitions').then((list) => list.items.length)`, &count)

	if count != 12 {
		t.Errorf("one press set up %d notifications; want the twelve usual ones", count)
	}
}
