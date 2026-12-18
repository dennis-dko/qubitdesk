//go:build browser

package browser

import (
	"context"
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The password form says "not correct" only where the server said the address
// or the password was wrong, which it says with a 401 and nothing else. What
// else turns a sign-in away is said as itself, the way the ticket and the
// passkey already said it: somebody told that a right password is wrong goes
// and changes it.

// The rate limit turns the right password away as well as the wrong ones for as
// long as its window lasts. Called "not correct", it told somebody who had
// mistyped a few times that the password they then typed right was wrong, once
// more with every attempt, while the window ran.
func TestASignInTheRateLimitTurnsAwayIsNotCalledWrong(t *testing.T) {
	t.Parallel()

	p := openWith(t, "RATE_LIMIT=5", "RATE_LIMIT_WINDOW=1m")

	// Spent from the page, as mistyped passwords would spend it, and under an
	// address nobody has, so no account is touched by the spending.
	var refusedAfter int

	p.awaitJSON(`(async () => {
		for (let i = 1; i <= 10; i += 1) {
			const answer = await fetch('/api/v1/auth/login', {
				method: 'POST',
				credentials: 'same-origin',
				headers: { 'Content-Type': 'application/json' },
				body: JSON.stringify({ email: 'nobody@example.org', password: 'not-the-password' }),
			});
			if (answer.status === 429) return i;
		}
		return 0;
	})()`, &refusedAfter)

	if refusedAfter == 0 {
		t.Fatal("the rate limit never turned a sign-in away, so this case measures nothing")
	}

	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitShown("#login-error")

	if said := p.text("#login-error"); strings.Contains(said, "not correct") ||
		!strings.Contains(said, "too many requests") {
		t.Errorf("the right password, turned away by the rate limit, was told %q", said)
	}
}

// A sign-in that never reached the server was "not correct" as well, although
// nothing had looked at the password.
func TestASignInThatCannotReachTheServerSaysSo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("wait for the form", chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.connection(false)

	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitShown("#login-error")

	if said := p.text("#login-error"); strings.Contains(said, "not correct") ||
		!strings.Contains(said, "could not be reached") {
		t.Errorf("a sign-in that never reached the server was told %q", said)
	}
}

// A second press while the first sign-in is on its way is not a sign-in of its
// own: the first is the answer, and it is still coming. Answered as a failure,
// it put "not correct" over a sign-in about to succeed and emptied the password
// field, which an account with a second factor sends again with its code.
func TestASecondPressOfTheSignInIsNotAFailedSignIn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("wait for the form", chromedp.WaitVisible("#form-login", chromedp.ByID))

	// Both presses in one turn of the page, so the second certainly finds the
	// first still on its way; every word the form says is kept from then on.
	p.run("press sign-in twice", chromedp.Evaluate(`
		(() => {
			const form = document.querySelector('#form-login');
			const error = document.querySelector('#login-error');

			form.elements.email.value = 'admin@local';
			form.elements.password.value = 'changeme123';

			window.signInSaid = [];
			new MutationObserver(() => window.signInSaid.push(error.textContent))
				.observe(error, { childList: true, characterData: true, subtree: true });

			form.requestSubmit();
			form.requestSubmit();

			return 1;
		})()`, nil))

	p.waitGone("#login-screen")

	var said []string

	p.run("read what the form said", chromedp.Evaluate(`window.signInSaid`, &said))

	for _, sentence := range said {
		if strings.Contains(sentence, "not correct") {
			t.Errorf("a second press of a sign-in that succeeded said %q", sentence)
		}
	}
}

// connection takes the page's network away or gives it back, the way a train
// tunnel does: for the page, the service worker and navigator.onLine alike.
func (p *page) connection(on bool) {
	p.t.Helper()

	conditions := []*network.Conditions{}
	if !on {
		conditions = append(conditions, &network.Conditions{Offline: true, DownloadThroughput: -1, UploadThroughput: -1})
	}

	p.run("take the connection away or give it back", network.Enable(),
		chromedp.ActionFunc(func(ctx context.Context) error {
			_, err := network.EmulateNetworkConditionsByRule(conditions).WithEmulateOfflineServiceWorker(!on).Do(ctx)

			return err
		}),
		network.OverrideNetworkState(!on, 0, -1, -1))
}
