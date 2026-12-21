//go:build browser

package browser

import (
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The account's name opens its own places and the way out, as the design the
// maintainer chose on 2026-11-27 has it: controls beside a name made the bar too
// wide for the places to go on the same line. A press elsewhere and Escape close
// them. The appearance and the language were behind it too until 2026-12-04 -
// see TestTheAppearanceAndTheLanguageAreChosenOnMyAccountsProfile.
func TestTheAccountsNameOpensItsControls(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	controls := []string{`#account-places .tab[data-view="settings"]`, `#account-places .tab[data-view="administration"]`, "#logout"}

	for _, control := range controls {
		if p.visible(control) {
			t.Errorf("%s is on the bar before the account's name is pressed", control)
		}
	}

	p.run("open the account", p.click("#who"))

	for _, control := range controls {
		if !p.visible(control) {
			t.Errorf("%s is not behind the account's name", control)
		}
	}

	if p.attr("#who", "aria-expanded") != "true" {
		t.Error("the account's name does not say that what it opens is open")
	}

	p.run("press elsewhere", chromedp.MouseClickXY(20, 600))

	if p.visible("#logout") || p.attr("#who", "aria-expanded") != "false" {
		t.Error("a press beside what the account's name opened left it open")
	}

	p.run("open it again", p.click("#who"))
	p.run("press escape", chromedp.KeyEvent("\u001b"))

	if p.visible("#logout") {
		t.Error("Escape did not close what the account's name opened")
	}
}

// The account's role, beside its name in the bar and at the head of its
// controls, is shown by its name in every language, as the help desk QubitDesk
// follows shows its roles' names - and stays so across a change of language,
// which in the time recording this was cloned from left the bar's words in the
// language just left until the next reload.
func TestTheAccountsRoleIsShownByItsNameInEveryLanguage(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.becomeCustomer()

	for _, language := range []string{"de", "en"} {
		p.chooseLanguage(language)

		for _, place := range []string{"#who", "#account-head"} {
			if said := p.text(place); !strings.Contains(said, "Customer") || strings.Contains(said, "Kunde") {
				t.Errorf("in %s, %s says %q, want the role by its name, Customer", language, place, said)
			}
		}
	}
}
