//go:build firefox

package firefox

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The help behind a field's question mark is drawn under its mark in Firefox as
// well, and put away by Escape and by a press into the field. The browser does
// all of it - opening, placing and closing - and no script of the page would
// notice one that does not.
func TestAHelpTextStandsUnderItsMarkInFirefox(t *testing.T) {
	const (
		mark = `document.querySelector('#form-ticket-filter .help-mark')`
		help = `document.querySelector('#ticket-search-help')`
	)

	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())
	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => { switchView('tickets'); return true; })()`)
	b.waitFor(mark+`?.checkVisibility() === true`, "the question mark beside the search never came up")

	b.click("#form-ticket-filter .help-mark")
	b.waitFor(help+`.matches(':popover-open')`, "a press on the question mark did not open the help")

	var stands struct {
		Under  float64 `json:"under"`
		Beside bool    `json:"beside"`
	}

	b.evalJSON(`(() => {
		const mark = `+mark+`.getBoundingClientRect();
		const help = `+help+`.getBoundingClientRect();
		return JSON.stringify({ under: help.top - mark.bottom, beside: help.right < mark.left || help.left > mark.right });
	})()`, &stands)

	if stands.Under < 0 || stands.Under > 16 || stands.Beside {
		t.Errorf("the help is not drawn under its question mark: %+v", stands)
	}

	b.press(keyEscape)
	b.waitFor(`!`+help+`.checkVisibility()`, "Escape did not put the help away")

	b.click("#form-ticket-filter .help-mark")
	b.waitFor(help+`.matches(':popover-open')`, "a second press did not open the help again")
	b.click(`#form-ticket-filter [name="text"]`)
	b.waitFor(`!`+help+`.checkVisibility() && document.activeElement.name === 'text'`,
		"a press into the field did not put the help away and the cursor in the field")
}
