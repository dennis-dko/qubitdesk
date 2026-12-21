//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// What is done to somebody else's account says whose it was. "User saved",
// "Password reset" and "Second factor removed" read the same for every account
// in a table full of them. Asked for by the maintainer on 2026-11-27: every
// notice says what it is about.
func TestWhatIsDoneToAnAccountNamesIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("add somebody", p.openScreen("users"),
		p.startCreating("user"),
		chromedp.SendKeys(`#form-user input[name="name"]`, "Wilma Flint", chromedp.ByQuery),
		chromedp.SendKeys(`#form-user input[name="email"]`, "wilma@example.com", chromedp.ByQuery),
		p.tickRoles("Ticket Agent"),
		chromedp.SendKeys(`#form-user input[name="password"]`, "wilma-password-1", chromedp.ByQuery),
		p.click(`#form-user button[type="submit"]`))

	p.waitForText("#table-users tbody", "wilma@example.com")

	// Her roles, from the account form - the one place they are chosen.
	p.run("change her roles", p.click(`#table-users tbody button[data-action="edit"]`),
		chromedp.WaitVisible("#user-cancel", chromedp.ByID),
		p.tickRoles("Ticket Agent", "Superuser"),
		p.click(`#form-user button[type="submit"]`))

	p.waitForText("#toast", "User Wilma Flint saved")
	p.waitForText("#table-users tbody", "Ticket Agent, Superuser")
}
