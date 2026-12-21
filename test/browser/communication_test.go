//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// An account whose role may set communication up and nothing else finds the
// notifications on a screen of their own, and not the text modules, which are
// kept with a right of their own; nor is it offered the ticket setup, which it
// may not set up.
func TestACommunicatorSetsCommunicationUpOnItsOwnScreen(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	var made bool

	p.awaitJSON(`(async () => {
		const send = (path, body) => api(path, { method: 'POST', body: JSON.stringify(body) });
		await send('/roles', { name: 'communicator', permissions: ['communication:write'] });
		await send('/users', { name: 'Cleo', email: 'cleo@example.com', role: 'communicator',
			password: 'cleo-password-1' });
		return true;
	})()`, &made)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("cleo@example.com", "cleo-password-1")
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	if p.offered("ticketsetup") {
		t.Error("a communicator is offered the ticket setup, which it may not set up")
	}

	p.run("open the communication", p.openScreen("communication"),
		chromedp.WaitVisible("#notification-card", chromedp.ByID))

	if p.visible("#template-card") {
		t.Error("a communicator is shown the text modules, which are kept with a right of their own")
	}
}
