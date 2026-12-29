//go:build browser

package browser

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// A ticket is opened for a contact found by typing, or from the contact's own screen, whose form
// holds them already; either way it is for the organisation they belong to first as well. The
// address of that form is one for whoever reads the contacts: anybody else opens a ticket for
// nobody by it.
func TestATicketIsOpenedForAContact(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.beginATicket()

	const (
		contact = `#form-ticket [name="contactId"]`
		says    = `[...document.querySelectorAll('#ticket-facts dl > div')].map((fact) => fact.textContent).filter((fact) => /^(Contact|Organisation)/.test(fact)).join(' | ')`
	)

	p.run("find Ann", chromedp.SendKeys(`#form-ticket [name="contactSearch"]`, "ann", chromedp.ByQuery))
	p.run("choose her", p.chooseOptionByText(contact, "Ann Anders <ann@harbour.example>"))

	open := func(title string) {
		t.Helper()

		p.searchFor(`#form-ticket [name="title"]`, title)
		p.searchFor(`#form-ticket [name="body"]`, "The badge reader at the door is dead.")
		p.run("open it", p.click("#ticket-submit"), chromedp.WaitVisible("#ticket-detail", chromedp.ByID))
		p.waitForText("#ticket-heading", title)
		p.waitEvaluates("whom "+title+" is for", says, "OrganisationHarbour Logistics | ContactAnn Anders")
	}

	open("Badge reader broken")
	p.goToAddress("contacts/2")
	p.waitForText("#contact-heading", "Ann Anders")
	p.run("a new ticket", p.click("#contact-new-ticket"), chromedp.WaitVisible("#form-ticket", chromedp.ByID))
	p.waitEvaluates("whom it is for", `document.querySelector('`+contact+`').selectedOptions[0]?.textContent + ' | ' + location.hash`,
		"Ann Anders <ann@harbour.example> | #tickets/new?contact=2")
	open("Badge reader broken again")
	p.run("back", chromedp.Evaluate("history.back()", nil))
	p.waitEvaluates("where Back leads", screenAndAddress, "contact #contacts/2")
	p.waitForText("#table-contact-tickets tbody", "Badge reader broken again")

	p.makeThroughTheAPI(`await send('/roles', { name: 'Tickets alone', permissions: ['tickets:read', 'tickets:create'], allTeams: 'write' });`)
	p.becomeColleague("Tickets alone", "Agent User")
	p.goToAddress("tickets/new?contact=2")
	p.waitEvaluates("the form somebody opens who does not read the contacts",
		screenAndAddress+` + ' ' + document.querySelector('`+contact+`').selectedOptions[0]?.textContent`, "ticket-form #tickets/new nobody")
}

// Saving a contact or a ticket keeps an organisation that no list holds.
//
// A listing answers two hundred at most, and the screen first filled its
// choices of organisation from one: a contact of the organisation past the two
// hundredth was drawn as working nowhere, and saving her - or a ticket for her -
// took the organisation off. Built as it happened, with two hundred
// organisations sorted before the one that matters.
func TestSavingKeepsAnOrganisationNoListHolds(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(`for (let i = 1; i <= 200; i++) await send('/organisations', { name: 'Aardvark ' + String(i).padStart(3, '0') });
		const zeta = await send('/organisations', { name: 'Zeta Works' });
		const zoe = await send('/contacts', { name: 'Zoe Zimmer', organisationId: zeta.id });
		await send('/tickets', { title: 'Lift stuck', queueId: (await api('/queues')).items[0].id, body: 'Between two floors.', contactId: zoe.id });`)

	// Made with her name whole, she is corrected in its two parts.
	p.goToAddress("contacts/2/edit")
	p.waitEvaluates("the form holding Zoe", inTheCustomersForm("contact"),
		"Contact (Zoe Zimmer) | firstName=Zoe | lastName=Zimmer | organisationIds=Zeta Works | organisationId=Zeta Works | validity=valid")
	p.waitForText(`#form-contact [name="organisationIds"]`, "Aardvark 001")
	p.run("have her work for another as well", chromedp.Evaluate(`(() => {
		const { organisationIds } = document.querySelector('#form-contact').elements;
		[...organisationIds.options].find((option) => option.textContent === 'Aardvark 001').selected = true;
		organisationIds.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil), p.click("#contact-submit"))
	p.waitEvaluates("whom she works for", columnsOf("#table-contact-organisations", "name"), "Aardvark 001, Zeta Works")
	p.waitForText("#contact-facts", "Primary organisationZeta Works")

	p.goToAddress("tickets/1/edit")
	p.waitForValue(`#form-ticket [name="title"]`)
	p.searchFor(`#form-ticket [name="title"]`, "Lift stuck again")
	p.run("correct its title", p.click("#ticket-submit"))
	p.waitForText("#ticket-heading", "Lift stuck again")
	p.waitForText("#ticket-facts", "OrganisationZeta Works")
}

// chooseOptionByText chooses the option of a select that reads text, once the
// select offers it: the choices of a search arrive a moment after the typing.
func (p *page) chooseOptionByText(selector, text string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		deadline := time.Now().Add(waitPatience)

		for {
			var value string

			if err := chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(
				`[...(document.querySelector(%s)?.options ?? [])].find((o) => o.textContent === %s)?.value ?? ''`,
				jsString(selector), jsString(text)), &value)); err != nil {
				return err
			}

			if value != "" {
				return chromedp.Run(ctx, chromedp.SetValue(selector, value, chromedp.ByQuery))
			}

			if time.Now().After(deadline) {
				return fmt.Errorf("%s never offered %q", selector, text)
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	})
}
