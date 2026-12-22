//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A subject has the width of the text it stands over, wherever a form writes both:
// in an article and a ticket, a text module, what a notification says and what a
// macro writes. The last two gave it a fraction of the row, and a subject with a
// placeholder in it was cut off beside empty space.
func TestASubjectIsAsWideAsTheTextUnderIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.awaitJSON(`(async () => {
		const [desk] = (await api('/queues')).items;
		await api('/tickets', { method: 'POST', body: JSON.stringify({ title: 'Printer', queueId: desk.id, body: 'It jams.' }) });
		await loadTicketPage();

		return true;
	})()`, nil)

	alike := func(where, subject, text string) {
		t.Helper()

		var widths []int

		p.evalJSON(`JSON.stringify(['`+subject+`', '`+text+`'].map((selector) =>
			Math.round(document.querySelector(selector).getBoundingClientRect().width)))`, &widths)

		if widths[0] != widths[1] || widths[0] == 0 {
			t.Errorf("%s has a subject %d pixels wide over a text %d wide", where, widths[0], widths[1])
		}
	}

	p.run("write a text module", p.openScreen("communication"), p.startCreating("template"))
	alike("a text module", `#form-template [name="subject"]`, `#form-template [name="body"]`)

	p.run("leave it", p.click("#template-cancel"), p.startCreating("notification"))
	alike("a notification", `#notification-messages [data-part="subject"]`, `#notification-messages [data-part="body"]`)

	p.run("leave that as well", p.click("#notification-cancel"), p.openScreen("automation"), p.startCreating("macro"),
		p.chooseOptionByText("#macro-step-kind", "Add an article"), p.click("#macro-add-step"))
	alike("a macro's article", `#macro-steps [data-parameter="subject"]`, `#macro-steps [data-parameter="body"]`)

	p.run("and that", p.click("#macro-cancel"), p.click(`.tab[data-view="tickets"]`))
	p.openTicketTitled("Printer")
	p.run("write in the ticket", chromedp.WaitVisible("#form-article", chromedp.ByID))
	alike("an article", `#form-article [name="subject"]`, `#form-article [name="body"]`)
}
