//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// The Android app's code on My account is described in the language chosen
// last, as every word around it is.
//
// The description is written by the script when the code arrives, once a
// session, and the language is chosen on another tab of the same screen: the
// code stays on its card through the switch, and kept the description of the
// language it arrived in - which is what a screen reader then read out in the
// middle of a page in another.
func TestTheAndroidAppsCodeIsDescribedInTheLanguageChosenLast(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	p.run("open the apps", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="apps"]`),
		chromedp.WaitVisible("#install-card", chromedp.ByID))
	p.waitShown("#install-qr")

	p.showTabOf("#appearance-card")
	p.chooseLanguage("de")
	p.showTabOf("#install-card")

	if got, want := p.attr("#install-qr", "alt"), "QR-Code, der die Android-App herunterlädt"; got != want {
		t.Errorf("after the switch to German the app's code is described as %q, want %q", got, want)
	}
}

// A calendar address's code, a new token's and a second factor's follow a
// language that arrives while they are on the screen.
//
// The first two leave with their tab and the third is shown in a window, so the
// language card cannot be reached while any of them is shown. A language chosen
// on another device can: it reaches this page with the next reading of the
// account, which draws every screen again in it and leaves an enrolment under way
// where it is - and each code kept the description it was given when it arrived.
func TestACodeOnTheScreenFollowsALanguageThatArrivesFromElsewhere(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyWorker()

	arrives := func(language string) {
		t.Helper()

		p.run("choose "+language+" on another device and read the account again", chromedp.Evaluate(fmt.Sprintf(
			`api('/me/language', { method: 'PUT', body: JSON.stringify({ language: %q }) })
				.then(() => refreshAll()).then(() => true)`, language), nil, awaitPromise))
		p.waitUntil("the page to speak "+language, fmt.Sprintf(`document.documentElement.lang === %q`, language))
	}

	p.run("make a calendar address", p.openFromTheAccount("settings"),
		p.click(`#settings-tabs [data-card-tab="apps"]`),
		chromedp.WaitVisible("#feed-card", chromedp.ByID),
		p.click("#feed-create"))
	p.waitShown("#feed-qr")

	arrives("de")

	if got, want := p.attr("#feed-qr", "alt"), "QR-Code der Kalenderadresse"; got != want {
		t.Errorf("after German arrived the calendar address's code is described as %q, want %q", got, want)
	}

	p.run("make a token", p.click(`#settings-tabs [data-card-tab="api"]`),
		chromedp.WaitVisible("#form-token", chromedp.ByID),
		chromedp.SendKeys(`#form-token input[name="name"]`, "Reader", chromedp.ByQuery),
		p.click(`#form-token button[type="submit"]`))
	p.waitShown("#token-qr")

	arrives("en")

	if got, want := p.attr("#token-qr", "alt"),
		"QR code with the address of this installation and the new token"; got != want {
		t.Errorf("after English arrived the token's code is described as %q, want %q", got, want)
	}

	p.run("put the token away", p.click("#token-secret-done"))
	p.showTabOf("#totp-card")
	p.run("begin a second factor", p.click("#totp-begin"))
	p.waitShown("#totp-qr")

	arrives("de")

	if got, want := p.attr("#totp-qr", "alt"), "QR-Code für die Authenticator-App"; got != want {
		t.Errorf("after German arrived the second factor's code is described as %q, want %q", got, want)
	}
}
