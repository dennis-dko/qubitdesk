//go:build firefox

package firefox

import (
	"fmt"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// The field an icon is chosen in works in Firefox as it does in Chrome, with the
// mouse and with the keys. It is made of what each browser has in a version of its
// own: a field of its form that is no input, a choice drawn over everything else,
// and the focus going where a press puts it.
func TestAnIconIsChosenInFirefox(t *testing.T) {
	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => { switchView('ticketsetup'); return true; })()`)
	b.click("#priority-new")
	b.waitFor(`document.querySelector('#form-priority')?.checkVisibility() === true`, "the form of a priority did not open")

	const (
		field  = "#form-priority .icon-face"
		choice = `document.querySelector('#form-priority .icon-menu')`
	)

	// Read as the form reads it, which is the same in every language Firefox speaks.
	holds := func(after, icon string) {
		t.Helper()

		b.waitFor(fmt.Sprintf(`document.querySelector('#form-priority').elements.icon.value === %q`, icon),
			after+" did not leave the field at "+icon)
	}

	b.click(field)
	b.waitFor(choice+`.matches(':popover-open')`, "a press on the field did not open the choice")
	b.click(`#form-priority .icon-cell[data-tone="teal"]`)
	b.click(`#form-priority .icon-cell[data-drawing="bell"]`)
	holds("pressing the bell in teal", `{"name":"bell","tone":"teal"}`)
	b.waitFor(fmt.Sprintf(`!%s.checkVisibility() && document.activeElement.matches(%q)`, choice, field),
		"taking a drawing did not close the choice with the focus back on the field")

	// Opened with the mouse again: this Firefox takes its window for one in the
	// background, where it presses no button of any page for a key.
	b.click(field)
	b.waitFor(`document.activeElement.dataset.drawing === 'bell'`, "the choice did not open at the drawing taken")
	b.pressKey(markuptest.Press{Key: "ArrowRight"})
	holds("an arrow", `{"name":"play","tone":"teal"}`)
	b.press(keyEscape)
	b.waitFor(fmt.Sprintf(`!%s.checkVisibility() && document.querySelector('#form-priority').checkVisibility()`, choice),
		"Escape did not close the choice alone")

	b.eval(`(() => {
		const form = document.querySelector('#form-priority');
		form.elements.name.value = '6 someday';
		form.elements.level.value = '6';
		return true;
	})()`)
	b.click("#priority-submit")
	b.waitFor(`[...document.querySelectorAll('#table-priority tbody tr')].some((row) => row.textContent.includes('6 someday') &&
		row.querySelector('.sign use')?.getAttribute('href') === '#sign-play' && row.querySelector('.sign').dataset.tone === 'teal')`,
		"the priority is not listed with the icon chosen")
}
