//go:build browser

package browser

import (
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// Signing out takes the appearance with it.
//
// Appearance is chosen per device, which is right while somebody is using it
// and wrong the moment they leave: the next person at that machine arrived to
// the last one's dark mode, on a screen with nothing else of theirs on it.
func TestSigningOutForgetsTheAppearance(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	// In the evening, whatever the time where the case runs: "automatic" is dark
	// then, so the colour cannot tell a choice of dark that was kept from one
	// still on its way to the server, and only what is kept tells them apart.
	p.run("open the page in the evening",
		emulation.SetTimezoneOverride(zoneAt(time.Now(), 22)),
		chromedp.Reload(),
		chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.settled()
	p.waitEvaluates("the automatic appearance", `document.documentElement.dataset.theme`, "dark")

	p.chooseTheme("dark")

	var chosen struct {
		Preference string `json:"preference"`
		Stored     string `json:"stored"`
	}

	p.evalJSON(`JSON.stringify({
		preference: document.documentElement.dataset.themePreference,
		stored: localStorage.getItem('qubitdesk.theme') ?? '',
	})`, &chosen)

	if chosen.Preference != "dark" || chosen.Stored != "dark" {
		t.Fatalf("choosing dark left the page at %+v, so this proves nothing", chosen)
	}

	p.run("sign out", pressSignOut(),
		chromedp.WaitVisible("#form-login", chromedp.ByID))

	var after struct {
		Preference string `json:"preference"`
		Stored     string `json:"stored"`
		Picker     string `json:"picker"`
	}

	p.evalJSON(`JSON.stringify({
		preference: document.documentElement.dataset.themePreference,
		stored: localStorage.getItem('qubitdesk.theme') ?? '',
		picker: document.querySelector('#theme-picker').value,
	})`, &after)

	if after.Stored != "" {
		t.Errorf("the appearance %q is still kept on this device after signing out",
			after.Stored)
	}

	if after.Preference != "auto" {
		t.Errorf("the page follows %q rather than the time of day after signing out",
			after.Preference)
	}

	if after.Picker != "auto" {
		t.Errorf("the picker still offers %q as the current choice", after.Picker)
	}
}

// The picker writes to localStorage and stamps the document once its card is
// saved; both have to happen or the choice is lost on the next page load.
func TestTheAppearancePickerChangesTheTheme(t *testing.T) {
	t.Parallel()

	p := open(t)

	for _, want := range []string{"dark", "light"} {
		p.chooseTheme(want)
	}
}
