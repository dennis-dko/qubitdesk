//go:build browser

package browser

import (
	"slices"
	"testing"

	"github.com/chromedp/chromedp"
)

// A field of tickets is set up under Settings, chosen where a ticket is opened
// and corrected, and shown in the ticket's detail in the words its option
// gives; the correction shows what the ticket holds, and one that leaves the
// field alone changes nothing about it.
func TestAFieldOfTicketsIsSetUpFilledInAndShown(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the system's settings", p.openScreen("admin"))
	p.showTabOf("#dynfield-card")
	p.run("add a field", p.startCreating("dynfield"),
		chromedp.SetValue(`#form-dynfield [name="label"]`, "Device", chromedp.ByQuery),
		chromedp.SetValue(`#form-dynfield [name="name"]`, "Device", chromedp.ByQuery),
		p.chooseOptionByText(`#form-dynfield [name="type"]`, "One of a list"),
		chromedp.SetValue(`#form-dynfield [name="options"]`, "laptop = Laptop\ndesktop = Desktop", chromedp.ByQuery),
		p.click("#dynfield-submit"))
	p.waitForText("#table-dynfield tbody", "One of a list")

	// The save reloads every screen, the ticket form among them, and a form
	// somebody has begun to fill in is left alone by that - so the ticket is
	// written once the reload has drawn the field into it.
	p.settled()

	p.run("open the tickets", p.click(`.tab[data-view="tickets"]`),
		chromedp.WaitVisible("#form-ticket", chromedp.ByID))
	p.waitForValue(`#form-ticket [name="queueId"]`)
	p.run("open a ticket for a laptop",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Printer jams", chromedp.ByQuery),
		chromedp.SetValue(`#form-ticket [name="body"]`, "It jams.", chromedp.ByQuery),
		p.chooseOptionByText(`#form-ticket [name="dynamic.Device"]`, "Laptop"),
		p.click("#ticket-submit"))
	p.run("it opens", chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
	p.waitForText("#ticket-facts", "Laptop")

	p.waitForValue(`#form-ticket [name="id"]`)

	if shown := p.value(`#form-ticket [name="dynamic.Device"]`); shown != "laptop" {
		t.Errorf("correcting the ticket shows the device %q; want the laptop it holds", shown)
	}

	p.run("correct its title alone",
		chromedp.SetValue(`#form-ticket [name="title"]`, "Printer jams daily", chromedp.ByQuery),
		p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Printer jams daily")

	var told []string

	p.awaitJSON(`(async () => (await api('/tickets/' + openTicketShown.id + '/history')).items
		.filter((line) => line.event === 'field').map((line) => line.newValue))()`, &told)

	if len(told) != 0 {
		t.Errorf("correcting the title alone wrote the field's history %v; want nothing about it", told)
	}

	p.run("correct its device", p.chooseOptionByText(`#form-ticket [name="dynamic.Device"]`, "Desktop"),
		p.click("#ticket-submit"))
	p.waitForText("#ticket-facts", "Desktop")

	var device []string

	p.awaitJSON(`(async () => (await api('/tickets/' + openTicketShown.id)).fields.Device)()`, &device)

	if !slices.Equal(device, []string{"desktop"}) {
		t.Errorf("the ticket holds the device %v; want the desktop chosen in the form", device)
	}
}
