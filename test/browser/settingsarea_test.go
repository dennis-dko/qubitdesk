//go:build browser

package browser

import (
	"testing"

	"github.com/chromedp/chromedp"
)

// TestWhatSetsTheInstallationUpIsUnderSettings holds the areas that set the
// installation up where the maintainer moved them on 2026-12-20: off the bar,
// under Settings in the account's menu, drawn as a strip of places over
// whichever of them is shown and gone with them. Settings opens the first area
// a role may open, so that a role that may read the accounts and nothing else
// of the setup lands on them rather than on a screen it may not have, and is
// offered no other area.
func TestWhatSetsTheInstallationUpIsUnderSettings(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))
	p.readyAdmin()

	var bar []string

	p.run("read the bar's places", chromedp.Evaluate(
		`[...document.querySelectorAll('#tabs > .tab:not([hidden])')].map((tab) => tab.dataset.view)`, &bar))

	for _, place := range bar {
		if settingsAreas[place] {
			t.Errorf("the bar still holds %s, which is an area of Settings", place)
		}
	}

	for area := range settingsAreas {
		if !p.offered(area) {
			t.Errorf("the administrator is not offered %s under Settings", area)
		}
	}

	p.run("open Settings from the menu", p.click("#who"),
		p.click(`#account-places .tab[data-view="administration"]`))
	p.waitShown("#view-admin")

	var marked struct {
		Strip    bool `json:"strip"`
		Settings bool `json:"settings"`
		System   bool `json:"system"`
		Round    bool `json:"round"`
	}

	readMarks := func() {
		p.evalJSON(`JSON.stringify({
			strip: document.querySelector('#settings-areas').checkVisibility(),
			settings: document.querySelector('#tab-admin').getAttribute('aria-current') === 'true',
			system: document.querySelector('#settings-areas .tab[data-view="admin"]').getAttribute('aria-current') === 'true',
			round: document.querySelector('#who').classList.contains('current'),
		})`, &marked)
	}

	readMarks()

	if !marked.Strip || !marked.Settings || !marked.System || !marked.Round {
		t.Errorf("Settings opened with its areas shown %v, itself marked %v, the system marked %v and the round mark marked %v; want all four",
			marked.Strip, marked.Settings, marked.System, marked.Round)
	}

	p.run("open the accounts from the strip", p.click(`#settings-areas .tab[data-view="users"]`))
	p.waitShown("#view-users")
	readMarks()

	if !marked.Strip || !marked.Settings || marked.System || !marked.Round {
		t.Errorf("the accounts show the areas %v, Settings marked %v, the system marked %v and the round mark marked %v; want the system alone unmarked",
			marked.Strip, marked.Settings, marked.System, marked.Round)
	}

	p.run("go back to the tickets", p.click(`#tabs .tab[data-view="tickets"]`))
	p.waitShown("#view-tickets")

	if p.visible("#settings-areas") {
		t.Error("the areas of Settings stay over the tickets")
	}

	var made string

	p.awaitJSON(`(async () => {
		await api('/roles', { method: 'POST', body: JSON.stringify({
			name: 'personnel', description: 'Reads the accounts', permissions: ['users:read'],
		}) });
		await api('/users', { method: 'POST', body: JSON.stringify({
			name: 'Paula Personal', email: 'paula@example.com', role: 'personnel', password: 'paula-password-1',
		}) });
		return 'made';
	})()`, &made)

	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.signIn("paula@example.com", "paula-password-1")
	p.waitGone("#login-screen")
	p.settleWelcome()

	for area := range settingsAreas {
		if offered := p.offered(area); offered != (area == "users") {
			t.Errorf("a role reading the accounts alone is offered %s under Settings %v", area, offered)
		}
	}

	p.run("open Settings from the menu", p.click("#who"),
		p.click(`#account-places .tab[data-view="administration"]`))
	p.waitShown("#view-users")

	if p.visible("#view-admin") {
		t.Error("Settings opened the system for a role that may not set it")
	}
}
