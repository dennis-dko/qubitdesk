//go:build browser

package browser

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A text module is set up on the ticket setup screen for a queue, with a
// comment it shows again when it is opened, and whoever writes in a ticket of
// that queue starts an article from it: its subject where the article has none,
// its text on lines of its own where the cursor was left, as it was formatted, the
// ticket's placeholders filled and the cursor behind it. It is offered beside the
// salutations the installation ships, and neither a template of another queue nor a
// retired one is.
func TestAnArticleStartsFromAnAnswerTemplate(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		const hardware = await send('/queues', { name: 'Hardware' });
		await send('/response-templates', { name: 'Hardware only', body: 'Not for the desk.', queueId: hardware.id });
		const desk = (await api('/queues')).items.find((queue) => queue.name === 'Service Desk');
		await send('/tickets', { title: 'Printer', queueId: desk.id, body: 'It jams.' });
		await refreshAll();
		return true;
	})()`, &made)

	if !made {
		t.Fatal("could not make the other queue's template and open the ticket")
	}

	p.run("open the communication", p.openScreen("communication"), p.startCreating("template"))
	p.run("set the desk's template up",
		chromedp.SetValue(`#form-template [name="name"]`, "Desk thanks", chromedp.ByQuery),
		p.chooseOptionByText(`#form-template [name="queueId"]`, "Service Desk"),
		chromedp.SetValue(`#form-template [name="subject"]`, "Re: <QBD_TICKET_Title>", chromedp.ByQuery),
		chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).write('', '<p>We have <em>&lt;QBD_TICKET_Title&gt;</em> in hand.</p>')`, theEditor), nil),
		chromedp.SetValue(`#form-template [name="comment"]`, "For the desk's printers", chromedp.ByQuery),
		p.click("#template-submit"))
	p.waitForText("#table-template tbody", "Desk thanks")

	if row := p.text("#table-template tbody"); !strings.Contains(row, "Service Desk") || !strings.Contains(row, "Hardware") {
		t.Errorf("the templates read %q; want each with its queue", row)
	}

	p.run("open the desk's template again", chromedp.Evaluate(`[...document.querySelectorAll('#table-template tbody tr')]
		.find((tr) => tr.textContent.includes('Desk thanks')).querySelector('[data-action="edit"]').click()`, nil))
	p.waitForValue(`#form-template [name="id"]`)

	if comment := p.value(`#form-template [name="comment"]`); comment != "For the desk's printers" {
		t.Errorf("the template opened again holds the comment %q; want the one it was given", comment)
	}

	p.run("leave it as it is", p.click("#template-cancel"))

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`), chromedp.WaitVisible("#table-tickets", chromedp.ByID))
	p.waitForText("#table-tickets tbody", "Printer")
	p.run("open the printer", chromedp.Evaluate(`[...document.querySelectorAll('#table-tickets tbody tr')]
		.find((row) => row.textContent.includes('Printer')).querySelector('button.link').click()`, nil),
		chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForNode(`#form-article [name="template"] option[value]:not([value=""])`)

	var offered []string

	p.evalJSON(`JSON.stringify([...document.querySelectorAll('#form-article [name="template"] option')]
		.filter((option) => option.value).map((option) => option.textContent))`, &offered)

	if want := []string{"Anrede", "Desk thanks", "Salutation"}; !slices.Equal(offered, want) {
		t.Fatalf("the article offers the templates %v; want %v", offered, want)
	}

	p.run("write a greeting", chromedp.SendKeys(`#form-article .text-surface`, "Hello.", chromedp.ByQuery))
	p.startFromTheTemplate("Desk thanks")

	if choice := p.value(`#form-article [name="template"]`); choice != "" {
		t.Errorf("the choice of template stays at %q once used; want it back at none", choice)
	}

	if subject := p.value(`#form-article [name="subject"]`); subject != "Re: Printer" {
		t.Errorf("the article's subject reads %q, want the template's, filled", subject)
	}

	p.typeKeys("!")

	if text := p.markupIn("#form-article text-editor"); text != "<p>Hello.</p><p>We have <em>Printer</em> in hand.!</p>" {
		t.Errorf("the article is %q; want the greeting, the template's text, filled, and the cursor behind it", text)
	}
}

// startFromTheTemplate chooses a template in the form of the ticket that is open.
// From script rather than through SetValue, which reads the value back: choosing a
// template puts the choice back to none once it is used, which is the point, and
// SetValue takes that for a value it could not set.
func (p *page) startFromTheTemplate(name string) {
	p.t.Helper()

	p.waitForNode(`#form-article [name="template"] option[value]:not([value=""])`)
	p.run("start from the template "+name, chromedp.Evaluate(`(() => {
		const choice = document.querySelector('#form-article [name="template"]');
		choice.value = [...choice.options].find((option) => option.textContent === `+jsString(name)+`).value;
		choice.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))
}
