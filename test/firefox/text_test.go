//go:build firefox

package firefox

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// Firefox reads, changes and writes a formatted text as Chrome does. What a style
// attribute says is read as text and a list is made by the page's own code for
// exactly this: the two engines' own answers to both are different texts, and
// each types and deletes its own way where it is left to.
func TestFirefoxReadsAndWritesATextAlike(t *testing.T) {
	app := harness.Start(t)
	b := openBrowser(t)

	b.goTo(app.BaseURL())

	markuptest.PageReads(t, b.evalJSON, func(markup string) markuptest.Document { return richtext.Parse(markup) })
	markuptest.PageChanges(t, b.evalJSON)

	signIn(t, b)
	b.goTo(app.BaseURL())
	settleGreeting(b)
	b.eval(`(() => { switchView('communication'); return true; })()`)
	b.click("#template-new")
	b.waitFor(`document.querySelector('#form-template')?.checkVisibility() === true`, "the form of a text module did not open")

	markuptest.PageTypes(t, "#form-template text-editor", b.evalJSON, b.pressKey)
}

// pressKey presses a key a table of keys names as the browsers do, with those held
// down under it.
func (b *browser) pressKey(press markuptest.Press) {
	b.t.Helper()

	named := map[string]string{
		"Enter": "\uE006", "Tab": "\uE004", "Backspace": "\uE003", "Delete": "\uE017",
		"ArrowLeft": "\uE012", "ArrowUp": "\uE013", "ArrowRight": "\uE014", "ArrowDown": "\uE015", "End": "\uE010", "Home": "\uE011",
	}

	var keys []string

	if press.Ctrl {
		keys = append(keys, keyControl)
	}

	if press.Shift {
		keys = append(keys, "\uE008")
	}

	key, isNamed := named[press.Key]
	if !isNamed {
		key = press.Key
	}

	b.press(append(keys, key)...)
}
