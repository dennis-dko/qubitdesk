//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// What is done to somebody else's account says whose it was. "Role changed",
// "Password reset" and "Second factor removed" read the same for every account
// in a table full of them. Asked for by the maintainer on 2026-11-27: every
// notice says what it is about.
func TestWhatIsDoneToAnAccountNamesIt(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("add somebody", p.click(`.tab[data-view="users"]`),
		p.startCreating("user"),
		chromedp.SendKeys(`#form-user input[name="name"]`, "Wilma Flint", chromedp.ByQuery),
		chromedp.SendKeys(`#form-user input[name="email"]`, "wilma@example.com", chromedp.ByQuery),
		p.chooseOption(`#form-user select[name="role"]`, "agent"),
		chromedp.SendKeys(`#form-user input[name="password"]`, "wilma-password-1", chromedp.ByQuery),
		p.click(`#form-user button[type="submit"]`))

	p.waitForText("#table-users tbody", "wilma@example.com")

	// Her role, from the dropdown in her row - the one place a role is changed.
	p.run("change her role", chromedp.Evaluate(`(() => {
		const row = [...document.querySelectorAll('#table-users tbody tr')]
			.find((tr) => tr.textContent.includes('wilma@example.com'));
		const select = row.querySelector('select');
		select.value = [...select.options].map((o) => o.value).find((v) => v !== select.value);
		select.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, nil))

	p.waitForText("#toast", "Role changed for Wilma Flint")
}
