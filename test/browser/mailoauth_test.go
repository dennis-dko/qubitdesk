//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/oidctest"
)

// A sign-in profile is set up on the communication screen from a preset, which
// fills in a provider's addresses and scope, and shows the address to register
// at the provider. Signing in at the provider through it goes there and back:
// the page returns with the code gone from its address, says the sign-in
// worked, and the profile's row says when it was made.
func TestASignInAtAMailProviderGoesThereAndBackInTheBrowser(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)

	p := open(t)
	p.readyAdmin()

	p.run("open the communication", p.click(`.tab[data-view="communication"]`),
		chromedp.WaitVisible("#mailoauth-card", chromedp.ByID), p.startCreating("mailoauth"))
	p.run("start from Microsoft 365", p.chooseOptionByText(`#form-mailoauth [name="preset"]`, "Microsoft 365"))

	if address := p.value(`#form-mailoauth [name="authUrl"]`); !strings.HasPrefix(address,
		"https://login.microsoftonline.com/") {
		t.Errorf("the preset filled in the sign-in address %q", address)
	}

	if redirect := p.text("#mailoauth-redirect"); !strings.HasSuffix(redirect, "/mail-oauth/done") {
		t.Errorf("the address to register reads %q", redirect)
	}

	p.run("point it at the test provider and keep it",
		chromedp.SetValue(`#form-mailoauth [name="authUrl"]`, provider.URL+"/authorize", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailoauth [name="tokenUrl"]`, provider.URL+"/token", chromedp.ByQuery),
		chromedp.SetValue(`#form-mailoauth [name="clientId"]`, oidctest.ClientID, chromedp.ByQuery),
		chromedp.SetValue(`#form-mailoauth [name="clientSecret"]`, oidctest.ClientSecret, chromedp.ByQuery),
		p.click("#mailoauth-submit"))
	p.waitForText("#table-mailoauth tbody", "Microsoft 365")
	p.waitForText("#table-mailoauth tbody", "not yet")

	p.run("sign in at the provider", p.click(`#table-mailoauth tbody button[data-action="authorize"]`))

	// Away to the provider and back, which loads the page again.
	p.waitForText("#toast", "Signed in at the provider through Microsoft 365.")

	if row := p.text("#table-mailoauth tbody tr"); strings.Contains(row, "not yet") {
		t.Errorf("the profile's row reads %q after the sign-in, want when it was made", row)
	}

	var address string

	p.run("read the address", chromedp.Evaluate(`location.pathname + location.search`, &address))

	if address != "/" {
		t.Errorf("the address still reads %q after the way back, want the code and the state gone", address)
	}
}
