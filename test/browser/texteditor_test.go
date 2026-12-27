//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// theEditor is the field the cases here write in: the text of a text module.
const theEditor = "#form-template text-editor"

// openTheEditor opens the form of a new text module, whose text is formatted.
func (p *page) openTheEditor() {
	p.t.Helper()

	p.run("open the form of a text module", p.openScreen("communication"), p.startCreating("template"))
}

// pressKey presses a key as a keyboard does, which chromedp's own KeyEvent does not:
// a sign follows a key only where the page has not taken the key for itself, and
// none does while Ctrl is held.
func (p *page) pressKey(press markuptest.Press) {
	p.t.Helper()

	named := map[string]string{
		"Enter": kb.Enter, "Tab": kb.Tab, "Backspace": kb.Backspace, "Delete": kb.Delete, "Escape": kb.Escape, "Home": kb.Home, "End": kb.End,
		"ArrowLeft": kb.ArrowLeft, "ArrowRight": kb.ArrowRight, "ArrowUp": kb.ArrowUp, "ArrowDown": kb.ArrowDown,
	}

	var held input.Modifier

	if press.Ctrl {
		held |= input.ModifierCtrl
	}

	if press.Shift {
		held |= input.ModifierShift
	}

	key, isNamed := named[press.Key]
	if !isNamed {
		key = press.Key
	}

	var events []chromedp.Action

	for _, event := range kb.Encode([]rune(key)[0]) {
		event.Modifiers |= held

		switch {
		case event.Type == input.KeyDown:
			event.Type = input.KeyRawDown
		case event.Type == input.KeyChar && press.Ctrl:
			continue
		}

		events = append(events, event)
	}

	p.run(fmt.Sprintf("press %+v", press), events...)
}

// What somebody types stands in the text as they typed it, whichever of it the
// browser wrote by itself.
func TestATextIsWrittenAsItIsTyped(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	markuptest.PageTypes(t, theEditor, p.evalJSON, p.pressKey)

	// Firefox takes no Ctrl+Backspace from a driver, so this one is not in the table.
	for _, tc := range []struct{ before, after string }{
		{`<p>ab cd|</p>`, `<p>ab x|</p>`},
		{`<p>ab <em>cd|</em></p>`, `<p>ab <em>x|</em></p>`},
		{`<p>ab cd |<img data-cid="1" alt="x" class="align-right"></p>`, `<p>ab x|<img src="cid:1" alt="x" class="align-right"></p>`},
	} {
		p.writeInTheEditor(tc.before, "<Ctrl+Backspace>x")
		p.expectInTheEditor("a word deleted at once", tc.after)
	}
}

// writeInTheEditor puts a text into the editor, the selection marked in it, and
// presses keys there; see markuptest.Presses.
func (p *page) writeInTheEditor(marked, keys string) {
	p.t.Helper()

	var ready bool

	p.evalJSON(markuptest.EditorTakes(theEditor, marked), &ready)
	p.typeKeys(keys)
}

// typeKeys presses keys one after another, wherever the focus is.
func (p *page) typeKeys(keys string) {
	p.t.Helper()

	for _, press := range markuptest.Presses(keys) {
		p.pressKey(press)
	}
}

// writeFormatted is a step that writes a text into a field as somebody formatted it.
func writeFormatted(field, markup string) chromedp.Action {
	return chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).putIn(formattedText(%q))`, field, markup), nil)
}

// markupIn is the text that stands in an editor, as the elements it is made of.
func (p *page) markupIn(editor string) string {
	p.t.Helper()

	var markup string
	p.evalJSON(fmt.Sprintf(`JSON.stringify(markupOf(document.querySelector(%q).surface))`, editor), &markup)

	return markup
}

// expectInTheEditor fails unless a text stands in the editor, with its selection.
func (p *page) expectInTheEditor(what, marked string) {
	p.t.Helper()

	var held struct {
		Text  string `json:"text"`
		Sound bool   `json:"sound"`
	}

	p.evalJSON(markuptest.EditorHolds(theEditor), &held)

	if held.Text != marked {
		p.t.Errorf("%s:\nmade %s\nwant %s", what, held.Text, marked)
	}

	if !held.Sound {
		p.t.Errorf("%s left the text out of shape", what)
	}
}
