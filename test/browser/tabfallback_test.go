//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// A tab that only stands in for an empty one is not remembered as a choice.
//
// The overview's first tab holds what a role reads with tickets:read, its
// second the statistics, read with reports:read. An account whose role reads
// the statistics alone finds the first tab empty, so the screen shows the
// second. Remembered as though somebody had chosen it, it outlived the account:
// the choice is kept for the browser's tab rather than for the account, so the
// next person signing in at the same desk found the overview open on the
// statistics instead of on their own tickets.
func TestATabStandingInForAnEmptyOneIsNotRemembered(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	if status := p.askThePage("POST", "/roles",
		`JSON.stringify({ name: 'Controller', description: 'Reads the statistics', permissions: ['reports:read'] })`); status != "201" {
		t.Fatalf("creating the role answered %s", status)
	}

	p.createAccount(t, "carla@example.com", "carla-password-1", "Controller")
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("carla@example.com", "carla-password-1")
	p.waitGone("#login-screen")
	p.settled()
	p.settleWelcome()

	p.run("open the overview", p.click(`.tab[data-view="overview"]`))
	p.settled()

	if !p.visible("#report-card") {
		t.Fatal("the overview does not show the statistics to an account that reads nothing else, so nothing stands in here")
	}

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.readyAdminAgain()

	p.run("open the overview", p.click(`.tab[data-view="overview"]`))
	p.settled()

	if selected := p.attr(`#overview-tabs [data-card-tab="glance"]`, "aria-selected"); selected != "true" || !p.visible("#overview-mine-card") {
		t.Errorf("the overview opened on another tab than its first (At a glance says aria-selected=%q)", selected)
	}

	// And a tab somebody did choose is still remembered.
	p.run("choose the statistics", p.click(`#overview-tabs [data-card-tab="statistics"]`),
		p.click(`.tab[data-view="tickets"]`), p.click(`.tab[data-view="overview"]`))
	p.settled()

	if !p.visible("#report-card") {
		t.Error("the overview did not come back on the tab that was chosen")
	}
}
