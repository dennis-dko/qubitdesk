//go:build browser

package browser

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// An answer by mail is written on the ticket once mail can go out. The channel
// is offered only then - the server refuses an answer by mail while no outgoing
// server is set up - and from the moment the card setting one up is saved.
// Choosing it shows whom the answer goes to, put in from the address it is
// offered to - here the contact's, who has not written by mail - and leaves out
// the switch for the customer's eyes, which an answer sent to them is whatever
// it says. Written with a file, the answer says whom it goes to, that it waits
// to go out, and the file it takes along.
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

	p.openTicketTitled("Printer jams")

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
		`#form-article [data-file]`:                           true,
	} {
		if got := p.visible(selector); got != want {
			t.Errorf("while the channel is email, %s is shown: %v, want %v", selector, got, want)
		}
	}

	report := filepath.Join(tempdir.New(t), "jam report.txt")
	if err := os.WriteFile(report, []byte("The roller is worn."), 0o600); err != nil {
		t.Fatal(err)
	}

	p.run("choose the report", chromedp.SetUploadFiles(`#form-article [name="files"]`, []string{report}, chromedp.ByQuery))
	p.waitForText(`[data-files-of="article-attach"]`, "jam report.txt")
	p.run("write the answer",
		chromedp.SendKeys(`#form-article .text-surface`, "It is fixed.", chromedp.ByQuery),
		p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "It is fixed.")

	var answer struct{ Signs, Facts, Files string }

	p.evalJSON(`JSON.stringify(((card) => ({
		Signs: [...card.querySelectorAll('.article-came use')].map((sign) => sign.getAttribute('href')).join(' '),
		Facts: [...card.querySelectorAll('.ticket-facts > *')].map((said) => said.textContent).join(' '),
		Files: card.querySelector('.file-marks').textContent,
	}))(document.querySelector('#ticket-articles > li:last-child')))`, &answer)

	if answer.Facts != "To Carl Customer <carl@example.com> Sending waiting to go out" || answer.Files != "jam report.txt 1 kB" ||
		answer.Signs != "#sign-people #sign-letter #sign-clip" {
		t.Errorf("the answer written says %+v; want whom it goes to, that it waits to go out, its file and no warning", answer)
	}
}

// What an article says about where it went fits a telephone however long the
// address. An address has nowhere to break, and the line naming whom an answer
// by mail went to ran past the edge of its card - measured at 360 pixels, as
// a line wider than its box rather than a page wider than the screen, which
// is why the page's own width said nothing. A card grows with a line it cannot
// break, so each is held against the list it stands in as well as against its
// own box. The card is open for it: folded, it says nothing of where it went.
func TestAnAnswerByMailToALongAddressFitsATelephone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	const carl = "Carl Customer-Longname <carl.customer.with.a.long.address@example.com>"

	p.makeThroughTheAPI(`
		await api('/mail-server', { method: 'PUT', body: JSON.stringify(
			{ host: '127.0.0.1', port: 2525, security: 'none', from: 'desk@example.com' }) });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const ticket = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets/' + ticket.id + '/articles', { channel: 'email', body: 'It is fixed.', to: ` + jsString(carl) + ` });`)

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer jams")
	p.waitForText("#ticket-articles", "waiting to go out")
	p.run("a telephone", chromedp.EmulateViewport(360, 780, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open the answer", p.click("#ticket-articles > li:last-child summary"))

	var seen struct {
		Told string
		Over []string
	}

	p.evalJSON(`JSON.stringify(((card) => ({
		Told: card.querySelector('.ticket-facts').innerText.replace(/\s+/g, ' '),
		Over: [card, ...card.querySelectorAll('details, .ticket-facts, dd')].filter((part) => part.scrollWidth > part.clientWidth + 1 ||
				part.getBoundingClientRect().right > card.parentElement.getBoundingClientRect().right + 1)
			.map((part) => part.scrollWidth + ' in ' + part.clientWidth + ': ' + part.textContent.slice(0, 80)),
	}))(document.querySelector('#ticket-articles > li:last-child')))`, &seen)

	if !strings.Contains(seen.Told, carl) || len(seen.Over) > 0 {
		t.Errorf("on a telephone the answer says %q, and past their boxes run %q", seen.Told, seen.Over)
	}
}

// An article is forwarded from where it stands in the ticket: the form goes
// over to mail, to nobody yet, under "Fwd:" and the article's subject, with the
// article quoted and its files said to go along, and the switch for the
// customer's eyes offered, because a forward is mostly to somebody else. A
// reload keeps the forward begun, as it keeps any draft. Written, the forward
// names whom it went to and carries the file, kept from the customer; the form
// forwards nothing after it.
func TestAnArticleIsForwardedOnTheTicket(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`
		await api('/mail-server', { method: 'PUT', body: JSON.stringify({ host: '127.0.0.1', port: ` +
		strconv.Itoa(smtp.Port) + `, security: 'none', username: 'desk@example.com', password: 'desk-password',
			from: 'desk@example.com' }) });
		me.sendsMail = (await api('/me')).sendsMail;
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		const ticket = await send('/tickets', { title: 'Printer jams', queueId: desk.id, body: 'It jams.' });
		await send('/tickets/' + ticket.id + '/articles', { channel: 'note', subject: 'Photo of the jam',
			body: 'See the photo.', attachments: [{ filename: 'jam.png', contentType: 'image/png', content: btoa('png') }] });`)

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer jams")
	p.waitForText("#ticket-articles", "See the photo.")
	p.run("forward the note", chromedp.Evaluate(`[...document.querySelectorAll('#ticket-articles > li')]
		.find((entry) => entry.textContent.includes('See the photo.'))
		.querySelector('.row button.link').click()`, nil))

	var form struct {
		Channel string `json:"channel"`
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}

	p.evalJSON(`JSON.stringify((() => {
		const form = document.querySelector('#form-article');
		return { channel: form.elements.channel.value, to: form.elements.to.value,
			subject: form.elements.subject.value, body: form.elements.body.value };
	})())`, &form)

	if form.Channel != "email" || form.To != "" || form.Subject != "Fwd: Photo of the jam" ||
		!strings.Contains(form.Body, "Forwarded message") || !strings.Contains(form.Body, "See the photo.") {
		t.Errorf("forwarding fills the form with %+v; want mail to nobody yet, Fwd: and the note quoted", form)
	}

	if got := p.text("#article-forwarding"); !strings.Contains(got, "jam.png") {
		t.Errorf("the form says %q about what it forwards; want the note's file named", got)
	}

	if !p.visible(`#form-article label:has(> [name="customerVisible"])`) {
		t.Error("a forward hides the switch for the customer's eyes, which it does not decide")
	}

	p.run("name the vendor", chromedp.SendKeys(`#form-article [name="to"]`, "vendor@example.com", chromedp.ByQuery))
	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settleWizard()
	p.settled()
	p.run("open the tickets again", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer jams")

	if got := p.text("#article-forwarding"); !strings.Contains(got, "jam.png") {
		t.Errorf("after a reload the form says %q about what it forwards; want the forward begun", got)
	}

	p.run("forward it to the vendor", p.click(`#form-article button[type="submit"]`))
	p.waitForText("#ticket-articles", "vendor@example.com")

	var forward string

	p.evalJSON(`JSON.stringify(document.querySelector('#ticket-articles > li:last-child').textContent)`, &forward)

	if !strings.Contains(forward, "jam.png") || strings.Contains(forward, "Visible in the customer portal") ||
		!strings.Contains(forward, "Fwd: Photo of the jam") {
		t.Errorf("the forward reads %q; want it with the file, kept from the customer, under Fwd:", forward)
	}

	if p.visible("#article-forwarding") || p.value(`#form-article [name="forwards"]`) != "" {
		t.Error("once the forward is written the form goes on forwarding")
	}
}

// An answer by mail is signed with its queue's signature as the channel is
// chosen: filled for the ticket and the agent writing, as it was formatted, below
// the place to write, and once however often the channel is chosen - which keeps the
// focus. A text module goes above it, and a forward puts it above what it quotes,
// which stays as it was formatted.
func TestAnAnswerByMailIsSignedWithItsQueuesSignature(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.makeThroughTheAPI(`
		await api('/mail-server', { method: 'PUT', body: JSON.stringify(
			{ host: '127.0.0.1', port: 2525, security: 'none', from: 'desk@example.com' }) });
		me.sendsMail = (await api('/me')).sendsMail;
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await api('/queues/' + desk.id, { method: 'PUT', body: JSON.stringify({ signatureHtml:
			'<p>Kind regards<br>&lt;QBD_CURRENT_UserFirstname&gt;</p><p><strong>&lt;QBD_QUEUE_Name&gt;</strong></p>' }) });
		await send('/response-templates', { name: 'On it', body: 'We are on it.' });
		await send('/tickets', { title: 'Printer jams', queueId: desk.id, bodyHtml: '<p>It jams.</p><ul><li>daily</li></ul>' });`)

	p.run("open the tickets", p.openScreen("tickets"), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.openTicketTitled("Printer jams")

	choose := func(channel string) chromedp.Action {
		return chromedp.Evaluate(`(() => {
			const choice = document.querySelector('#form-article [name="channel"]');
			choice.value = `+jsString(channel)+`;
			choice.dispatchEvent(new Event('change', { bubbles: true }));
			return true;
		})()`, nil)
	}

	const signature = "<p>Kind regards<br>System</p><p><strong>Service Desk</strong></p>"

	expect := func(what, want string) {
		t.Helper()

		if got := p.markupIn("#form-article text-editor"); got != want {
			t.Errorf("%s the text is\n%s\nwant\n%s", what, got, want)
		}
	}

	p.run("answer by mail", chromedp.Focus(`#form-article [name="channel"]`, chromedp.ByQuery), choose("email"))
	expect("signed,", "<p><br></p>"+signature)

	var holder string

	if p.evalJSON(`JSON.stringify(document.activeElement.name)`, &holder); holder != "channel" {
		t.Errorf("signing the answer takes the focus from the channel to %q", holder)
	}

	p.run("a note after all, and mail again", choose("note"), choose("email"))
	expect("signed once,", "<p><br></p>"+signature)

	p.startFromTheTemplate("On it")
	expect("with the module above the signature,", "<p>We are on it.</p>"+signature)

	p.run("start over", chromedp.Evaluate(`document.querySelector('#form-article').reset()`, nil))
	p.run("forward the opening", chromedp.Evaluate(`[...document.querySelectorAll('#ticket-articles > li')]
		.find((entry) => entry.textContent.includes('It jams.')).querySelector('.row button.link').click()`, nil))

	forward := p.markupIn("#form-article text-editor")
	above, below, quoted := strings.Cut(forward, "<p>---------- Forwarded message ----------<br>")

	if !quoted || above != "<p><br></p>"+signature || !strings.HasSuffix(below, "</p><p>It jams.</p><ul><li><p>daily</p></li></ul>") {
		t.Errorf("a forward is\n%s\nwant the place to write, the signature, and what it quotes as it was formatted", forward)
	}

	if p.evalJSON(`JSON.stringify(document.activeElement.name)`, &holder); holder != "to" {
		t.Errorf("forwarding leaves the focus on %q, want whom it goes to", holder)
	}
}
