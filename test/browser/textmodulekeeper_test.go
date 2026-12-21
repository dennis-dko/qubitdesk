//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// Whoever keeps the text modules alone reaches the communication area through
// Settings and finds the text modules there, and none of the notifications or
// the mail their right does not set up: the screen is filled for either right
// with what that right reads. A text module is offered in a team chosen from
// the rules' own choices, since its keeper may not set the teams up.
func TestWhoeverKeepsTheTextModulesFindsThemAndNothingElse(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		await api('/roles', { method: 'POST', body: JSON.stringify({ name: 'texter', permissions: ['textmodules:write'] }) });
		await api('/response-templates', { method: 'POST', body: JSON.stringify({ name: 'Thanks', body: 'Thank you.' }) });
		return true;
	})()`, &made)
	p.createAccount(t, "texter@example.com", "texter-password-1", "texter")

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("texter@example.com", "texter-password-1")
	p.waitGone("#login-screen")
	p.settleWelcome()

	p.run("open the communication", p.openScreen("communication"))
	p.waitForText("#table-template tbody", "Thanks")

	for _, card := range []string{"#notification-card", "#mailbox-card", "#mailserver-card", "#mailfilter-card"} {
		if p.visible(card) {
			t.Errorf("whoever keeps the text modules alone is shown %s", card)
		}
	}

	p.run("offer a text module in the desk", p.startCreating("template"),
		p.chooseOptionByText(`#form-template [name="queueId"]`, "Service Desk"))
}
