//go:build browser

package browser

import (
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
)

// linkBox is the box the address of a link is written in, once its tool has opened it.
const linkBox = theEditor + " .written-box input"

// openTheLinkBox puts a text into the editor and opens the box of the tool that makes
// a link of what is selected in it.
func (p *page) openTheLinkBox(marked string) {
	p.t.Helper()

	p.writeInTheEditor(marked, "")
	p.run("ask for a link", p.click(tool("link")), chromedp.WaitVisible(linkBox, chromedp.ByQuery))
}

// A link is written in a box over the text: for the words selected, for the one the
// cursor stands in, and with neither as the address itself. The box takes an address
// as somebody writes one, says what it takes where it does not, and what it is opened
// for goes on looking selected meanwhile.
func TestALinkIsWrittenInABoxOverTheText(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	const link = `<a href="https://example.com/x">`

	for _, tc := range []struct{ what, before, holds, written, after string }{
		{"words selected", `<p>a [b] c</p>`, "", "https://example.com/x", `<p>a ` + link + `[b]</a> c</p>`},
		{"lines selected", `<p>a[b</p><p>c]d</p>`, "", "https://example.com/x", `<p>a` + link + `[b</a></p><p>` + link + `c]</a>d</p>`},
		{"nothing selected", `<p>a |</p>`, "", "https://example.com/x", `<p>a ` + link + `https://example.com/x|</a></p>`},
		{"a mailbox", `<p>|</p>`, "", "a.b@example.com", `<p><a href="mailto:a.b@example.com">a.b@example.com|</a></p>`},
		{"a page by its name", `<p>[b]</p>`, "", " example.com/x ", `<p>` + link + `[b]</a></p>`},
		{"a page at a port", `<p>[b]</p>`, "", "example.com:8443/x", `<p><a href="https://example.com:8443/x">[b]</a></p>`},
		{"a telephone", `<p>[b]</p>`, "", "TEL:0511 1234", `<p><a href="tel:0511 1234">[b]</a></p>`},
		{"a link the cursor is in", `<p>a ` + link + `b|c</a> d</p>`, "https://example.com/x", "https://example.com/y",
			`<p>a <a href="https://example.com/y">b|c</a> d</p>`},
		{"a placeholder", `<p>[b]</p>`, "", "https://example.com/?q=<QBD_TICKET_Number>",
			`<p><a href="https://example.com/?q=%3CQBD_TICKET_Number%3E">[b]</a></p>`},
		{"a placeholder and nothing selected", `<p>|</p>`, "", "mailto:<QBD_TICKET_Owner>",
			`<p><a href="mailto:%3CQBD_TICKET_Owner%3E">&lt;QBD_TICKET_Owner&gt;|</a></p>`},
		{"a link with a placeholder", `<p><a href="https://example.com/?q=%3CQBD_TICKET_Number%3E">b|</a></p>`,
			"https://example.com/?q=<QBD_TICKET_Number>", "https://example.com/x", `<p>` + link + `b|</a></p>`},
	} {
		p.openTheLinkBox(tc.before)

		if held := p.value(linkBox); held != tc.holds {
			t.Errorf("%s: the box opens with %q, want %q", tc.what, held, tc.holds)
		}

		p.run("write the address", chromedp.KeyEvent(tc.written))
		p.typeKeys("<Enter>")
		p.expectInTheEditor(tc.what, tc.after)

		if p.visible(linkBox) {
			t.Errorf("%s: the box stays open once the link is made", tc.what)
		}
	}

	if !p.visible("#form-template") {
		t.Error("Enter in the box of a link sent the form around it")
	}
}

// An address that leads nowhere is refused where it is written, in the words of the
// screen, and the text is left as it was. Escape puts the box away and nothing under
// it, and the button beside the box takes a link off its words.
func TestTheBoxOfALinkIsLeftAsItWasOpened(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	const text = `<p>a <a href="https://example.com/x">[b]</a> c</p>`

	held := func() (marked bool) {
		p.evalJSON(`JSON.stringify(CSS.highlights.has('text-held'))`, &marked)

		return marked
	}

	p.openTheLinkBox(text)

	if !held() {
		t.Error("nothing shows which words the address is for while it is written")
	}

	for written, want := range map[string]string{
		"javascript:alert(1)": "Please enter an address beginning with http://, https://, mailto: or tel:.",
		"https://":            "Please enter a web address.",
	} {
		p.typeKeys("<Ctrl+a>" + written + "<Enter>")

		if said := p.refusalOf(linkBox); said != want {
			t.Errorf("%q is refused with %q, want %q", written, said, want)
		}
	}

	p.typeKeys("<Escape>")

	if p.visible(linkBox) {
		t.Error("the box stays after Escape")
	}

	if held() {
		t.Error("the words the box was for look selected once it is gone")
	}

	if !p.visible("#form-template") {
		t.Fatal("Escape in the box of a link closed the window under it")
	}

	p.expectInTheEditor("the box left", text)
	p.typeKeys("x")
	p.expectInTheEditor("typed once the box was left", `<p>a x| c</p>`)

	p.openTheLinkBox(text)
	p.run("take the link off", p.click(theEditor+" .written-box .secondary"))
	p.expectInTheEditor("the link taken off", `<p>a [b] c</p>`)
	p.run("ask for a link again", p.click(tool("link")), chromedp.WaitVisible(linkBox, chromedp.ByQuery))

	if p.count(theEditor+" .written-box .secondary") > 0 {
		t.Error("where there is no link the box offers to take one off")
	}
}

// refusalOf is what a field says it is refused for, or nothing where it is not.
func (p *page) refusalOf(selector string) string {
	p.t.Helper()

	var said string

	p.evalJSON(fmt.Sprintf(`JSON.stringify((({ validity, validationMessage }) => (validity.valid ? '' : validationMessage))(
		document.querySelector(%q)))`, selector), &said)

	return said
}
