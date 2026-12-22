//go:build browser

package browser

import (
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// An agent enters an absence on My account's notices, in German: the colleague
// to choose is offered, saving says when they are away and who covers in the
// date the screen writes, and "Ich bin nicht abwesend" empties the card again.
func TestAnAbsenceIsEnteredAndTakenBackOnMyAccount(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.createOrdinaryAccount(t, "ben@example.com", "bens-password-1")
	p.becomeWorker()
	p.chooseLanguage("de")

	p.run("open My account", p.openFromTheAccount("settings"))
	p.showTabOf("#form-out-of-office")

	// Every account a case makes is called Erika, and the worker is left out of
	// its own list, so the Erika offered is the colleague.
	p.waitEvaluates("the colleague offered to cover",
		`String([...document.querySelectorAll('#away-substitute option')].some((o) => o.textContent === 'Erika'))`,
		"true")

	first := time.Now().UTC().AddDate(0, 0, 2)
	last := time.Now().UTC().AddDate(0, 0, 6)

	p.run("enter the absence", chromedp.Evaluate(fmt.Sprintf(`(() => {
		const form = document.querySelector('#form-out-of-office');
		setDateField(form.elements.start, %q);
		setDateField(form.elements.end, %q);
		const select = form.elements.substituteId;
		select.value = [...select.options].find((o) => o.textContent === 'Erika').value;
		select.dispatchEvent(new Event('change', { bubbles: true }));
	})()`, first.Format(time.DateOnly), last.Format(time.DateOnly)), nil))
	p.run("save it", p.click(`#form-out-of-office button[type="submit"]`))

	p.waitEvaluates("the card saying when and who covers",
		`document.querySelector('#away-state').textContent`,
		"Abwesend vom "+first.Format("02.01.2006")+" bis "+last.Format("02.01.2006")+". Erika vertritt dich.")

	if !p.visible("#away-clear") {
		t.Error("the absence saved offers no way to take it back")
	}

	p.run("take it back", p.click("#away-clear"))
	p.waitEvaluates("the card empty again", `JSON.stringify([
		document.querySelector('#away-state').textContent,
		document.querySelector('#form-out-of-office').elements.start.value,
		document.querySelector('#away-clear').hidden,
	])`, `["","",true]`)
}

// Whoever keeps the accounts says when an agent is away from the agent's row,
// in German: the window asks the days and who covers, saving writes the absence
// under the agent's name, and "Nicht abwesend" takes it away again.
func TestAnAbsenceIsSaidFromTheAccountsRow(t *testing.T) {
	t.Parallel()

	const email = "away@example.com"

	p := open(t)
	p.readyAdmin()
	p.chooseLanguage("de")
	p.createOrdinaryAccount(t, email, "aways-password-1")

	p.run("open the accounts", p.openScreen("users"), chromedp.Evaluate(`refreshAll()`, nil, awaitPromise))
	p.atRest()

	var id int

	p.evalJSON(fmt.Sprintf(`JSON.stringify(cache.users.find((u) => u.email === %q)?.id ?? 0)`, email), &id)

	if id == 0 {
		t.Fatal("the new account is not in the list")
	}

	row := fmt.Sprintf(`#table-users tr[data-record="%d"]`, id)
	first := time.Now().UTC().AddDate(0, 0, 2)
	last := time.Now().UTC().AddDate(0, 0, 6)

	p.run("open its absence", p.click(row+` [data-action="away"]`))
	p.waitShown("#form-user-away")
	p.run("say the days", chromedp.Evaluate(fmt.Sprintf(`(() => {
		const form = document.querySelector('#form-user-away');
		setDateField(form.elements.start, %q);
		setDateField(form.elements.end, %q);
	})()`, first.Format(time.DateOnly), last.Format(time.DateOnly)), nil))
	p.run("save", p.click(`#form-user-away button[type="submit"]`))
	p.waitGone("#form-user-away")

	p.waitEvaluates("the row saying when the agent is away", fmt.Sprintf(
		`String(document.querySelector('%s .away-state')?.textContent ?? '')`, row),
		"Abwesend vom "+first.Format("02.01.2006")+" bis "+last.Format("02.01.2006"))

	p.run("open its absence again", p.click(row+` [data-action="away"]`))
	p.waitShown("#user-away-clear")
	p.run("say it is not away", p.click("#user-away-clear"))
	p.waitGone("#form-user-away")

	p.waitEvaluates("the row without an absence", fmt.Sprintf(
		`String(document.querySelector('%s .away-state') === null)`, row), "true")
}

// The built-in administrator replacing the initial password in the setup
// wizard finds the absence card on My account offering somebody to choose -
// nobody, at the least. The card is held back until the password is replaced
// and filled only by a full reload, which the wizard does not do so as not to
// start again at its first step, and it used to come back with an empty choice.
func TestTheAbsenceCardOffersNobodyOnceTheWizardReplacesThePassword(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.signIn(harness.AdminEmail, harness.AdminPassword)
	p.waitGone("#login-screen")
	p.run("wait for the wizard", chromedp.WaitVisible("#setup-wizard", chromedp.ByID))

	p.run("replace the initial password in the wizard",
		chromedp.SendKeys(`#setup-step-fields input[name="currentPassword"]`, harness.AdminPassword, chromedp.ByQuery),
		chromedp.SendKeys(`#setup-step-fields input[name="newPassword"]`, adminPassword, chromedp.ByQuery),
		p.click("#setup-next"))
	p.waitGone("#password-banner")

	p.waitEvaluates("the absence card's choice of who covers", `String([...document.querySelectorAll(
		'#form-out-of-office [name="substituteId"] option')].map((option) => option.value + ':' + option.textContent))`,
		":Nobody")
}
