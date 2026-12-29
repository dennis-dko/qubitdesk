//go:build browser

package browser

import (
	"context"
	"testing"

	"github.com/chromedp/chromedp"
)

// settingsAreas are the screens Settings holds, reached from the account's
// menu and then from the strip of its areas.
var settingsAreas = map[string]bool{
	"admin": true, "users": true, "roles": true, "ticketsetup": true, "communication": true, "automation": true,
	"assetsetup": true, "faqsetup": true,
}

// openFromTheAccount opens a screen the account's menu leads to - My account,
// and the areas of Settings for a role that may open them - the way somebody
// does: the round mark on the bar, then the screen's line in the menu it opens,
// and for an area of Settings its place on the strip of areas, unless Settings
// opened on it.
func (p *page) openFromTheAccount(view string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		line := view
		if settingsAreas[view] {
			line = "administration"
		}

		var where string

		// Behind the round on the bar on a wide screen, and in More's sheet on a
		// telephone, where the round stands in More's place - see placeTheAccount.
		if err := chromedp.Evaluate(`(() => {
			const tab = document.querySelector('#account-places .tab[data-view="`+line+`"]');
			if (tab && tab.checkVisibility()) return '';
			return document.querySelector('#who').checkVisibility() ? '#who' : '#nav-toggle';
		})()`, &where).Do(ctx); err != nil {
			return err
		}

		if where != "" {
			if err := p.click(where).Do(ctx); err != nil {
				return err
			}
		}

		if err := p.click(`#account-places .tab[data-view="` + line + `"]`).Do(ctx); err != nil {
			return err
		}

		if line == view {
			return nil
		}

		if err := chromedp.WaitVisible("#settings-areas", chromedp.ByID).Do(ctx); err != nil {
			return err
		}

		var there bool

		if err := chromedp.Evaluate(`document.querySelector('#view-`+view+`').checkVisibility()`, &there).Do(ctx); err != nil {
			return err
		}

		if there {
			return nil
		}

		return p.click(`#settings-areas .tab[data-view="` + view + `"]`).Do(ctx)
	})
}

// offered reports whether the account's menu holds a screen's line for this
// account: the right that gates it hides the line, whether or not the menu is
// open to show it.
func (p *page) offered(view string) bool {
	p.t.Helper()

	var shown bool

	p.run("ask the account's menu for "+view, chromedp.Evaluate(`(() => {
		const line = (name) => document.querySelector('#account-places .tab[data-view="' + name + '"]');
		const area = document.querySelector('#settings-areas .tab[data-view="`+view+`"]');
		if (area) return Boolean(line('administration') && !line('administration').hidden && !area.hidden);
		const tab = line('`+view+`');
		return Boolean(tab && !tab.hidden);
	})()`, &shown))

	return shown
}

// TestMyAccountAndSettingsAreBehindThePicture holds the account's own places
// where the maintainer chose to have them on 2026-12-03: in the menu behind the
// account's round mark rather than among the places work is done in, on the bar
// and in a telephone's More - My account for everybody, Settings for a role that
// may open them. Going to one closes the menu and marks the round mark.
func TestMyAccountAndSettingsAreBehindThePicture(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.readyAdmin()

	inTheBar := func() []string {
		var views []string

		p.run("read the bar's places", chromedp.Evaluate(
			`[...document.querySelectorAll('#tabs > .tab:not([hidden])')].map((tab) => tab.dataset.view)`, &views))

		return views
	}

	for _, view := range inTheBar() {
		if view == "settings" || view == "admin" {
			t.Errorf("the bar still holds %s, which is behind the account's round mark", view)
		}
	}

	if !p.offered("settings") || !p.offered("admin") {
		t.Errorf("the administrator's menu offers My account %v and Settings %v, want both",
			p.offered("settings"), p.offered("admin"))
	}

	p.run("open Settings from the menu", p.openFromTheAccount("admin"))
	p.waitShown("#view-admin")

	var after struct {
		Open    bool `json:"open"`
		Current bool `json:"current"`
	}

	p.evalJSON(`JSON.stringify({
		open: document.querySelector('#account').classList.contains('open'),
		current: document.querySelector('#who').classList.contains('current'),
	})`, &after)

	if after.Open || !after.Current {
		t.Errorf("after going to Settings the menu is open %v and the round mark marked %v, want closed and marked",
			after.Open, after.Current)
	}

	// An ordinary account is offered My account and not Settings, and on a
	// telephone it stands with the account at the foot of More's sheet, where the
	// account's round stands in More's place - not among the places to go.
	p.createOrdinaryAccount(t, workerEmail, workerPassword)
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn(workerEmail, workerPassword)
	p.waitGone("#login-screen")
	p.settleWelcome()

	if !p.offered("settings") || p.offered("admin") {
		t.Errorf("an ordinary account's menu offers My account %v and Settings %v, want only My account",
			p.offered("settings"), p.offered("admin"))
	}

	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open More", p.click("#nav-toggle"))

	for _, view := range inTheBar() {
		if view == "settings" || view == "admin" {
			t.Errorf("a telephone's More holds %s among the places to go", view)
		}
	}

	var atTheFoot bool

	p.evalJSON(`JSON.stringify(document.querySelector('#sheet-account')
		.contains(document.querySelector('#account-places .tab[data-view="settings"]')))`, &atTheFoot)

	if !atTheFoot {
		t.Error("a telephone's More does not hold My account at its foot with the account")
	}

	p.run("close More", chromedp.KeyEvent("\u001b"))
	p.run("open My account from the menu", p.openFromTheAccount("settings"))
	p.waitShown("#view-settings")
}

// openScreen opens a screen as somebody does: from the account's menu where it
// is one of the account's own places or an area of Settings, and from the bar
// otherwise.
func (p *page) openScreen(view string) chromedp.Action {
	return chromedp.ActionFunc(func(ctx context.Context) error {
		var own bool

		if err := chromedp.Evaluate(`Boolean(document.querySelector('#account-places .tab[data-view="`+view+`"], #settings-areas .tab[data-view="`+view+`"]'))`, &own).Do(ctx); err != nil {
			return err
		}

		if own {
			return p.openFromTheAccount(view).Do(ctx)
		}

		return p.click(`.tab[data-view="` + view + `"]`).Do(ctx)
	})
}
