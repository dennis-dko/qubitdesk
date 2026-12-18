//go:build browser

package browser

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// An answer by mail is written on the ticket once mail can go out. The channel
// is offered only then - the server refuses an answer by mail while no outgoing
// server is set up - and from the moment the card setting one up is saved.
// Choosing it shows whom the answer goes to, put in from the address it is
// offered to - here the contact's, who has not written by mail - and leaves out
// what an answer by mail does not carry: the switch for the customer's eyes,
// and files. Written, the answer says whom it goes to and that it waits to go
// out.
func TestAnAnswerByMailIsWrittenOnTheTicket(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const carl = await send('/contacts', { name: 'Carl Customer', email: 'carl@example.com' });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.', contactId: carl.id });`)

	offered := func() []string {
		var channels []string

		p.evalJSON(`JSON.stringify([...document.querySelectorAll('#form-article [name="channel"] option')]
			.map((option) => option.value))`, &channels)

		return channels
	}

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer jams")

	if got := offered(); slices.Contains(got, "email") {
		t.Errorf("with no outgoing server set up the article form offers %v", got)
	}

	p.run("open the communication", p.openScreen("communication"),
		chromedp.WaitVisible("#mailserver-card", chromedp.ByID))
	p.run("set the server up",
		chromedp.SetValue(`#form-mailserver [name="host"]`, "127.0.0.1", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="port"]`, strconv.Itoa(smtp.Port), chromedp.ByQuery),
		chromedp.SetValue(`#form-mailserver [name="security"]`, "none", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="username"]`, "desk@example.com", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="password"]`, "desk-password", chromedp.ByQuery),
		chromedp.SendKeys(`#form-mailserver [name="from"]`, "desk@example.com", chromedp.ByQuery),
		p.click("#mailserver-submit"))
	p.waitForText("#toast", "Outgoing mail saved")
	p.atRest()

	p.run("back to the ticket", p.openScreen("tickets"), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))

	if got := offered(); !slices.Contains(got, "email") {
		t.Fatalf("once an outgoing server is set up the article form offers %v", got)
	}

	p.run("answer by mail", chromedp.Evaluate(`(() => {
		const channel = document.querySelector('#form-article [name="channel"]');
		channel.value = 'email';
		channel.dispatchEvent(new Event('change', { bubbles: true }));
		return true;
	})()`, nil))

	if got := p.value(`#form-article [name="to"]`); got != "Carl Customer <carl@example.com>" {
		t.Errorf("the answer by mail is offered to %q, want the contact's address", got)
	}

	for selector, want := range map[string]bool{
		`#form-article [name="to"]`:                           true,
		`#form-article [name="bcc"]`:                          true,
		`#form-article label:has(> [name="customerVisible"])`: false,
		`#form-article [data-file]`:                           false,
	} {
		if got := p.visible(selector); got != want {
			t.Errorf("while the channel is email, %s is shown: %v, want %v", selector, got, want)
		}
	}

	p.run("write the answer",
		chromedp.SendKeys(`#form-article [name="body"]`, "It is fixed.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "It is fixed.")

	if got := p.text("#ticket-articles"); !strings.Contains(got, "to Carl Customer <carl@example.com>") ||
		!strings.Contains(got, "waiting to go out") {
		t.Errorf("the answer written reads %q; want whom it goes to and that it waits to go out", got)
	}
}
