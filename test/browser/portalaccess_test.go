//go:build browser

package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// A contact is given the portal on their own screen: the question names the address they sign in
// with and generates a password the account then signs in with, a new password is given the same
// way, and taking the access away erases the account. The screen says where they sign in and whose
// tickets they see there, for as long as they do, and takes nobody back who has gone on.
func TestAContactIsGivenThePortalOnTheirScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.makeThroughTheAPI(theHarboursCustomers)
	p.goToAddress("contacts/2/edit")
	p.waitForText("#contact-form-title", "Ann Anders")
	p.run("have her see the organisation's tickets", p.click(`#form-contact [name="seesOrganisation"]`), p.click("#contact-submit"))
	p.waitForText("#contact-heading", "Ann Anders")

	stands := func(when, access string, offers ...string) {
		t.Helper()

		p.waitEvaluates("what is said of her access "+when, `[...document.querySelectorAll('#contact-facts dl > div')]
			.map((fact) => fact.textContent).filter((fact) => /^(Access|Sees)/.test(fact)).join(' | ')`, access)

		if offered := p.actionsOffered("#contact-actions"); !slices.Equal(offered, append([]string{"Edit", "Duplicate", "New ticket"}, append(offers, "Delete")...)) {
			t.Errorf("%s her screen offers %q", when, offered)
		}
	}

	var password string

	give := func(button, done string) {
		t.Helper()

		p.run("ask for "+button, p.click(button), chromedp.WaitVisible("#portal-password-field", chromedp.ByID))

		if asked := p.text(".confirm-card"); !strings.Contains(asked, "Ann Anders") {
			t.Errorf("the question does not name the contact: %q", asked)
		}

		p.run("let it choose a password", p.click("#portal-password-generate"),
			chromedp.Value("#portal-password-field", &password, chromedp.ByID), p.click(".confirm-card button.confirm-proceed"))
		p.waitForText("#toast", done)
	}

	const (
		seen   = "AccessCustomer portal | Sees in the portaltheir own tickets and the organisation's"
		listed = `[...document.querySelectorAll('#table-users tbody tr')].filter((row) => row.textContent.includes('ann@harbour.example'))
			.map((row) => row.querySelector('td:not(.pick)').textContent.trim()).join()`
	)

	stands("before she has any", "", "Give portal access")
	give("#contact-portal-give", "Portal access given")
	stands("once she has it", seen, "New portal password", "Take portal access away")
	p.waitEvaluates("whether an account of hers is listed", listed, "Ann Anders")
	give("#contact-portal-password", "New portal password set")
	stands("with a new password", seen, "New portal password", "Take portal access away")

	p.run("correct her name", p.click("#contact-edit"), chromedp.WaitVisible("#form-contact", chromedp.ByID))
	p.writeInTheCustomersForm("contact", "lastName", "Ahrens")
	p.run("send it", p.click("#contact-submit"))
	p.waitForText("#contact-heading", "Ann Ahrens")
	p.waitEvaluates("what her account is called by now", listed, "Ann Ahrens")

	p.holdTheAnswerTo("DELETE /contacts/2/portal-access")
	p.run("take it away", p.click("#contact-portal-take"), chromedp.WaitVisible(".confirm-overlay", chromedp.ByQuery),
		p.click(".confirm-actions button.danger"))
	p.awaitTheHeldRequest()
	p.goToAddress("contacts/3")
	p.waitForText("#contact-heading", "Bob Berg")
	p.answerTheHeldRequest()
	p.waitForText("#toast", "Portal access taken away")
	p.atRest()
	p.waitEvaluates("whose screen somebody is at who went on", screenAndAddress+` + ' ' + document.querySelector('#contact-heading').textContent`, "contact #contacts/3 Bob Berg")
	p.waitEvaluates("whether an account of hers is listed still", listed, "")
	p.goToAddress("contacts/2")
	p.waitForText("#contact-heading", "Ann Ahrens")
	stands("once it is taken away", "", "Give portal access")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("ann@harbour.example", password)
	p.run("she is turned away", chromedp.WaitVisible("#login-error", chromedp.ByID))

	if !p.visible("#login-screen") {
		t.Error("the account whose portal access was taken away still signs in")
	}
}
