//go:build browser

package browser

import (
	"fmt"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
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
