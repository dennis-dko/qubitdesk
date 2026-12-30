//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// An administrator takes an account out of use from its row - here a lock to
// the end of a day - and the row says so; the account's owner is told at the
// sign-in, in German and in the date the screen writes, once their password has
// matched, where a wrong password is told what every wrong one is.
//
// The maintainer's choice on 2026-12-06: kept out without the hours recorded
// against the account going with it, and told why rather than left to wonder
// why a password that is right stopped working.
func TestAnAccountIsLockedFromItsRowAndToldSoAtTheSignIn(t *testing.T) {
	t.Parallel()

	const email, password = "leaver@example.com", "leavers-password-1"

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.createOrdinaryAccount(t, email, password)

	// Awaited rather than left to atRest, which finds nothing in flight between two
	// of refreshAll's requests, before the accounts are read again: on a CI runner
	// the account created a line earlier was then not in the list yet.
	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()

	var id int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(cache.users.find((u) => u.email === %q)?.id ?? 0)`, email), &id)

	if id == 0 {
		t.Fatal("the new account is not in the list")
	}

	row := fmt.Sprintf(`#table-users tr[data-record="%d"]`, id)
	lastDay := time.Now().UTC().AddDate(0, 0, 3)

	p.run("open its access", p.click(row+` [data-action="access"]`))
	p.waitShown("#form-access")
	p.run("lock it, for no day yet", chromedp.Evaluate(`(({ elements: { access } }) => {
		access.value = 'locked';
		access.dispatchEvent(new Event('change'));
	})(document.querySelector('#form-access'))`, nil), p.click(`#form-access button[type="submit"]`))
	// In the box that is seen: the browser's own one beside it is out of sight.
	p.waitEvaluates("where the day is asked for", `document.activeElement.className + ': ' + document.activeElement.validationMessage`,
		"date-shown: Bitte fülle dieses Feld aus.")
	p.run("say the day", chromedp.Evaluate(fmt.Sprintf(
		`setDateField(document.querySelector('#form-access').elements.until, %q)`, lastDay.Format(time.DateOnly)), nil))

	p.run("save", p.click(`#form-access button[type="submit"]`))
	p.waitGone("#form-access")

	shown := lastDay.Format("02.01.2006")

	p.waitEvaluates("the row saying the account is locked", fmt.Sprintf(
		`String(document.querySelector('%s .access-state')?.textContent ?? '')`, row),
		"Gesperrt bis "+shown)

	// The sign-in speaks the browser's language, the account having said
	// nothing yet - so a German browser, which --lang alone does not make of
	// the Chromium CI runs, as speakingGerman says.
	p.run("sign out", pressSignOut(), chromedp.WaitVisible("#form-login", chromedp.ByID))
	p.run("a German browser", speakingGerman())
	p.reloadSignedOut()

	p.signIn(email, "not-the-password-at-all")
	p.waitShown("#login-error")

	if wrong := p.text("#login-error"); strings.Contains(wrong, "gesperrt") {
		t.Errorf("a wrong password was told how the account stands: %q", wrong)
	}

	p.run("clear the form", chromedp.Evaluate(`document.querySelector('#form-login').reset()`, nil))
	p.signIn(email, password)
	p.waitEvaluates("the sign-in saying the account is locked",
		`String(document.querySelector('#login-error')?.textContent ?? '')`,
		"Dieses Konto ist bis einschließlich "+shown+" gesperrt.")
}
