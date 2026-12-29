//go:build browser

package browser

import (
	"slices"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// Every account hangs on a contact, and the contact says so: the administrator's own signs in to
// the agents' portal, can neither be deleted nor given the customers' portal, and correcting it
// holds its name and its address, which are the account's, while saying why. One like it is
// nobody's account, and its name is its own.
func TestAnAccountsContactReadsAsTheStaffs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("open the customers", p.openScreen("customers"))
	p.waitEvaluates("the contacts listed", columnsOf("#table-contact", "firstName lastName email portal agent"),
		"System | Administrator | "+harness.AdminEmail+" | – | yes")
	p.pressRowOf("#table-contact", harness.AdminEmail)
	p.waitForText("#contact-facts", "AccessAgent portal")

	if offers := p.actionsOffered("#contact-actions"); !slices.Equal(offers, []string{"Edit", "Duplicate", "New ticket"}) {
		t.Errorf("the administrator's contact is offered %q", offers)
	}

	const held = `['firstName', 'lastName', 'email'].filter((name) => document.querySelector('#form-contact').elements[name].readOnly).join(' ')
		+ ' ' + document.querySelector('#contact-follows-account').checkVisibility()`

	p.run("correct it", p.click("#contact-edit"), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.waitEvaluates("what of it is held", held, "firstName lastName email true")
	p.goToAddress("contacts/1/copy")
	p.waitForText("#contact-form-title", "Add a contact")
	p.waitEvaluates("what is held of one like it", held, " false")
}
