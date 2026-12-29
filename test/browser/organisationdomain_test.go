//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// An organisation names its mail domains on its form, one a line - a list
// pasted with commas is taken as well - and opened again it shows them as they
// are kept; a contact added without an organisation at one of them belongs to it.
func TestAnOrganisationsDomainsAreNamedOnItsForm(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.goToAddress("organisations/new")
	p.waitForText("#organisation-form-title", "Add an organisation")
	p.writeInTheCustomersForm("organisation", "name", "Acme Industries")
	p.writeInTheCustomersForm("organisation", "domains", "Acme.example\n*.acme.example, acme-shop.example")
	p.run("add it", p.click("#organisation-submit"))
	p.waitForText("#organisation-heading", "Acme Industries")

	p.goToAddress("contacts/new")
	p.waitForText("#contact-form-title", "Add a contact")
	p.writeInTheCustomersForm("contact", "lastName", "Anders")
	p.writeInTheCustomersForm("contact", "email", "ann@mail.acme.example")
	p.run("add them, naming no organisation", p.click("#contact-submit"))
	p.waitForText("#contact-facts", "Primary organisationAcme Industries")

	p.run("to the organisation", p.click(`#contact-facts a[href="#organisations/1"]`))
	p.waitForText("#organisation-heading", "Acme Industries")
	p.run("correct it", p.click("#organisation-edit"), chromedp.WaitVisible("#form-organisation", chromedp.ByID))
	p.waitEvaluates("its domains", `document.querySelector('#form-organisation').elements.domains.value.replaceAll('\n', ' ')`,
		"*.acme.example acme-shop.example acme.example")
}
