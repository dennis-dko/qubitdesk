//go:build browser

package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// An organisation names its mail domains on its form, one a line - a list
// pasted with commas is taken as well - and opened again it shows them as they
// are kept; a contact added without an organisation at one of them is drawn as
// working at it.
func TestAnOrganisationsDomainsAreNamedOnItsForm(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open the customers", p.click(`.tab[data-view="customers"]`), p.startCreating("organisation"))

	p.run("name an organisation and its domains",
		chromedp.SetValue(`#form-organisation [name="name"]`, "Acme Industries", chromedp.ByQuery),
		chromedp.SetValue(`#form-organisation [name="domains"]`, "Acme.example\n*.acme.example, acme-shop.example",
			chromedp.ByQuery),
		p.click("#organisation-submit"))
	p.waitForText("#table-organisation tbody", "Acme Industries")

	p.run("add a contact naming no organisation", p.startCreating("contact"),
		chromedp.SetValue(`#form-contact [name="firstName"]`, "Ann", chromedp.ByQuery),
		chromedp.SetValue(`#form-contact [name="lastName"]`, "Anders", chromedp.ByQuery),
		chromedp.SetValue(`#form-contact [name="email"]`, "ann@mail.acme.example", chromedp.ByQuery),
		p.click("#contact-submit"))
	p.waitForText("#table-contact tbody", "Ann Anders")

	if row := p.text(`#table-contact tbody tr`); !strings.Contains(row, "Acme Industries") {
		t.Errorf("a contact at one of Acme's domains is drawn as %q, want it working at Acme Industries", row)
	}

	p.run("open the organisation again", p.click(`#table-organisation tbody td.actions button.link:not(.danger)`),
		chromedp.WaitVisible("#form-organisation", chromedp.ByID))

	want := "*.acme.example\nacme-shop.example\nacme.example"

	for deadline := time.Now().Add(waitPatience); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if p.value(`#form-organisation [name="domains"]`) == want {
			return
		}
	}

	t.Errorf("the organisation opened again shows the domains %q, want %q",
		p.value(`#form-organisation [name="domains"]`), want)
}
