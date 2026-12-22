//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// focusInTheEditor is what holds the focus: a tool by its name, an entry of an open
// menu by its words, the text, or the name of whatever field it is.
func (p *page) focusInTheEditor() string {
	p.t.Helper()

	var holder string

	p.evalJSON(`JSON.stringify((() => {
		const at = document.activeElement;
		if (at.matches('.text-surface')) return 'the text';
		if (at.closest('.text-menu')) return 'entry ' + (at.getAttribute('aria-label') ?? at.textContent);
		if (at.closest('.text-tools')) return 'tool ' + (at.dataset.tool ?? 'more');

		return at.name || at.id || at.localName;
	})())`, &holder)

	return holder
}

// Whoever works with the keys alone reaches everything the mouse does. The row of
// tools is one stop on the way through a form rather than twenty-four, the arrows go
// along it, and a menu opened from it holds the focus until something is chosen or
// it is put away, with Escape closing it and nothing under it.
func TestTheToolsOfTheEditorAreWorkedWithTheKeys(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.run("have every tool in sight", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).tools.showAll()`, theEditor), nil))
	p.writeInTheEditor(`<p>a [b]</p>`, "")

	expect := func(what, want string) {
		t.Helper()

		if got := p.focusInTheEditor(); got != want {
			t.Fatalf("%s: the focus is on %q, want it on %q", what, got, want)
		}
	}

	p.typeKeys("<Shift+Tab>")
	expect("Shift+Tab out of the text", "tool more")
	p.typeKeys("<Home>")
	expect("Home", "tool undo")
	p.typeKeys("<ArrowLeft>")
	expect("an arrow before the first", "tool more")
	p.typeKeys("<ArrowRight><ArrowRight><ArrowRight>")
	expect("arrows along the row", "tool kind")
	p.typeKeys("<Shift+Tab>")
	expect("Shift+Tab out of the tools", "subject")
	p.typeKeys("<Tab>")
	expect("Tab into the tools again", "tool kind")
	p.typeKeys("<Tab>")
	expect("Tab into the text", "the text")
	p.expectInTheEditor("the text come back to", `<p>a [b]</p>`)
	p.typeKeys("<Shift+Tab>")
	expect("Shift+Tab out of the text again", "tool kind")

	// A menu opens on what there is, and what is chosen is done to what was selected.
	p.typeKeys("<Enter>")
	expect("the kinds of line", "entry Paragraph")
	p.typeKeys("<ArrowDown><ArrowDown>")
	expect("arrows down the menu", "entry Heading 2")
	p.typeKeys("<Enter>")
	expect("a kind chosen", "the text")
	p.expectInTheEditor("a heading by the keys", `<h2>a [b]</h2>`)

	// Escape goes back to the tool, and leaves the window and the text alone.
	p.typeKeys("<Shift+Tab><Enter>")
	expect("the kinds of line again", "entry Heading 2")
	p.typeKeys("<Escape>")
	expect("Escape", "tool kind")

	if !p.visible("#form-template") {
		t.Fatal("Escape in a menu of the editor closed the window under it")
	}

	// A tool that opens nothing does what it does where the focus is, which stays there.
	p.typeKeys("<ArrowRight> ")
	expect("bold by the keys", "the text")
	p.expectInTheEditor("bold by the keys", `<h2>a <strong>[b]</strong></h2>`)

	// The size of a table is walked both ways.
	p.writeInTheEditor(`<p>|</p>`, "")
	p.run("go to the table", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).focus()`, tool("table")), nil))
	p.typeKeys("<Enter>")
	expect("the sizes of a table", "entry 2 columns, 1 rows")
	p.typeKeys("<ArrowDown><ArrowRight>")
	expect("arrows over the sizes", "entry 3 columns, 2 rows")
	p.typeKeys("<Enter>")
	p.expectInTheEditor("a table by the keys", `<table><tbody><tr>`+strings.Join([]string{
		`<td><p>|</p></td><td><p><br></p></td><td><p><br></p></td>`, `<td><p><br></p></td><td><p><br></p></td><td><p><br></p></td>`,
	}, `</tr><tr>`)+`</tr></tbody></table><p><br></p>`)

	// And with the focus in the text, a menu opened by its key comes back to it.
	p.typeKeys("<Ctrl+k>")
	expect("the link box by its key", "entry Address of the link")
	p.typeKeys("<Escape>")
	expect("the box left", "the text")
}
