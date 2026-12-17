//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// The appearance and the language are chosen on My account's Profile tab,
// beside the picture, and the account's menu holds only where to go and the way
// out - on a wide screen under the round, and on a telephone in More's sheet.
//
// Moved there by the maintainer on 2026-12-04: they are settings of the
// account, as its picture is, and the menu is for going somewhere.
func TestTheAppearanceAndTheLanguageAreChosenOnMyAccountsProfile(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()
	p.run("a laptop", chromedp.EmulateViewport(1280, 900))

	pickers := jsStrings([]string{"#theme-picker", "#language-picker"})

	heldBy := func(where string) []string {
		t.Helper()

		var found []string

		p.run("look in "+where, chromedp.Evaluate(fmt.Sprintf(`%s.filter((picker) =>
			document.querySelector(%q).contains(document.querySelector(picker)))`, pickers, where), &found))

		return found
	}

	if found := heldBy("#topbar-controls"); len(found) > 0 {
		t.Errorf("the account's menu still holds %v", found)
	}

	p.run("open My account", p.openFromTheAccount("settings"))
	p.run("open its profile", p.click(`#settings-tabs [data-card-tab="profile"]`))

	var card struct {
		Holds bool `json:"holds"`
		Shown bool `json:"shown"`
	}

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const card = document.querySelector('#appearance-card');
		const pickers = %s.map((picker) => document.querySelector(picker));

		return {
			holds: Boolean(card) && pickers.every((picker) => card.contains(picker)),
			shown: pickers.every((picker) => picker.checkVisibility()),
		};
	})())`, pickers), &card)

	if !card.Holds || !card.Shown {
		t.Errorf("My account's profile holds the appearance and the language %v and shows them %v, want both",
			card.Holds, card.Shown)
	}

	// Chosen there, both wait for the card's Save button as every other setting
	// does - the maintainer's decision on 2026-12-07 - and then take hold, on the
	// page and on the account.
	p.run("choose dark", p.chooseOption("#theme-picker", "dark"))
	p.run("choose German", p.chooseOption("#language-picker", "de"))
	p.atRest()

	// A reload of every screen before the card is saved - which any save
	// elsewhere and any notice of a change starts - leaves the choice in it.
	p.run("reload every screen", chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))

	var chosen struct {
		Theme    string `json:"theme"`
		Language string `json:"language"`
	}

	p.evalJSON(`JSON.stringify({
		theme: document.querySelector('#theme-picker').value,
		language: document.querySelector('#language-picker').value,
	})`, &chosen)

	if chosen.Theme != "dark" || chosen.Language != "de" {
		t.Errorf("a reload put the card back to %+v while dark and German waited to be saved", chosen)
	}

	var waiting struct {
		Theme    string `json:"theme"`
		Language string `json:"language"`
	}

	p.evalJSON(`JSON.stringify({
		theme: document.documentElement.dataset.themePreference,
		language: document.documentElement.lang,
	})`, &waiting)

	if stored := p.storedAccount(t); waiting.Theme == "dark" || waiting.Language == "de" ||
		stored.Theme == "dark" || stored.Language == "de" {
		t.Errorf("chosen and not saved, the page is at %+v and the account holds theme %q and "+
			"language %q - want both as they were until the card is saved",
			waiting, stored.Theme, stored.Language)
	}

	p.run("save the card", p.click("#appearance-card button[type=submit]"))
	p.waitEvaluates("the dark appearance", `document.documentElement.dataset.themePreference`, "dark")
	p.waitEvaluates("the German page", `document.documentElement.lang`, "de")

	// The save is answered in the language just chosen, which the screen speaks
	// from then on. Worked out when the card was sent, the answer came in the
	// language being left. Read from the German dictionary rather than through t,
	// which would say English on both sides if that dictionary never arrived.
	p.waitEvaluates("the answer to saving, in German", `String([...document.querySelectorAll('#toast > *')]
		.some((shown) => shown.dataset.message === dictionaries.de['appearance.saved']))`, "true")

	if stored := p.storedAccount(t); stored.Theme != "dark" || stored.Language != "de" {
		t.Errorf("saved, the account holds theme %q and language %q, want dark and de",
			stored.Theme, stored.Language)
	}

	// And More's sheet on a telephone holds them no longer either.
	p.run("a telephone", chromedp.EmulateViewport(390, 844, chromedp.EmulateMobile, chromedp.EmulateTouch))
	p.run("open More", p.click("#nav-toggle"))

	if found := heldBy("#tabs"); len(found) > 0 {
		t.Errorf("More's sheet still holds %v", found)
	}
}
