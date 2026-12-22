//go:build browser

package browser

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
)

// The field a formatted text is written in stands in its form as the browser's own
// fields do: a press on its label is one on it, an empty one and one too long are
// refused in the words of the screen with the cursor where it is to be mended, what
// it was given is handed on as it was, and a form given up leaves nothing behind.
func TestAFormattedFieldStandsInItsFormAsAnyOther(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	press := func(what string) {
		t.Helper()
		p.run(what, p.click("#template-submit"))
	}

	// On its words: the middle of the label is the field that stands in it.
	var words struct {
		X, Y float64
	}

	p.evalJSON(`JSON.stringify((() => {
		const range = document.createRange();
		range.selectNodeContents(document.querySelector('#form-template label:has(text-editor)').firstChild);
		const box = range.getBoundingClientRect();
		return { x: box.left + box.width / 2, y: box.top + box.height / 2 };
	})())`, &words)
	p.run("press the label", chromedp.MouseClickXY(words.X, words.Y))

	if holder := p.focusInTheEditor(); holder != "the text" {
		t.Errorf("a press on the label of the field leaves the focus on %q", holder)
	}

	p.run("name the module", chromedp.SetValue(`#form-template [name="name"]`, "Formatted", chromedp.ByQuery))
	press("save it without a text")

	if said := p.refusalOf(theEditor); said != "Please fill in this field." {
		t.Errorf("a text left out is refused with %q", said)
	}

	if holder := p.focusInTheEditor(); holder != "the text" {
		t.Errorf("a field refused leaves the focus on %q", holder)
	}

	p.typeKeys("a")
	p.expectInTheEditor("typed where the refusal points", `<p>a|</p>`)

	if said := p.refusalOf(theEditor); said != "" {
		t.Errorf("the field goes on refusing with %q what it takes", said)
	}

	p.run("write more than it holds", chromedp.Evaluate(fmt.Sprintf(`(() => {
		const editor = document.querySelector(%q);
		editor.paste(Object.assign(new DataTransfer(), { getData: (type) => (type === 'text/plain' ? 'ä'.repeat(editor.maxLength) : '') }));
	})()`, theEditor), nil))
	press("save it with too much")

	if said := p.refusalOf(theEditor); said != "At most 10000 characters." {
		t.Errorf("a text too long is refused with %q", said)
	}

	// Given up, it is gone, and nothing takes it back into a form begun anew.
	p.run("give it up", p.click("#template-cancel"), p.startCreating("template"))
	p.typeKeys("<Ctrl+z>")

	if words := p.value(theEditor); words != "" {
		t.Errorf("a form begun anew holds %q of the one given up", words)
	}
}

// What a text was formatted as is what it is saved as, opened with and saved as
// again; and where its last formatting was taken off, it is words alone.
func TestAFormattedFieldKeepsWhatItWasGiven(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	const written = `<h2>Hello</h2><p>We <strong>have</strong> it.</p><ul><li><p>a</p></li></ul>` +
		`<table><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr></tbody></table><p>End|</p>`

	const kept = `<h2>Hello</h2><p>We <strong>have</strong> it.</p><ul><li>a</li></ul>` +
		`<table><tbody><tr><td>1</td><td>2</td></tr></tbody></table><p>End</p>`

	type module struct{ Body, BodyHTML, Comment string }

	stored := func() (found module) {
		t.Helper()
		p.awaitJSON(`(async () => {
			const { body, bodyHtml = '', comment } = (await api('/response-templates')).items.find(({ name }) => name === 'Formatted');
			return { body, bodyHtml, comment };
		})()`, &found)

		return found
	}

	save := func() {
		t.Helper()
		p.run("save it", p.click("#template-submit"))
		p.waitGone("#form-template")
	}

	reopen := func() {
		t.Helper()
		p.run("open it again", chromedp.Evaluate(`[...document.querySelectorAll('#table-template tbody tr')]
			.find((tr) => tr.textContent.includes('Formatted')).querySelector('[data-action="edit"]').click()`, nil))
		p.waitForValue(`#form-template [name="id"]`)
	}

	p.run("name the module", chromedp.SetValue(`#form-template [name="name"]`, "Formatted", chromedp.ByQuery))
	p.writeInTheEditor(written, "!<Backspace>")
	save()
	p.waitForText("#table-template tbody", "Formatted")

	first := stored()
	if first.BodyHTML != kept || !strings.HasPrefix(first.Body, "Hello\n\nWe have it.") {
		t.Errorf("the module is kept as %q\nsaying %q\nwant %q", first.BodyHTML, first.Body, kept)
	}

	reopen()
	p.run("change the comment alone", chromedp.SetValue(`#form-template [name="comment"]`, "again", chromedp.ByQuery))
	save()

	if again := stored(); again != (module{first.Body, first.BodyHTML, "again"}) {
		t.Errorf("saved again with another comment the module is %+v; want what it was, %+v", again, first)
	}

	reopen()
	p.writeInTheEditor(`<h2>[Hello]</h2>`, "")
	p.run("take the formatting off", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).tools.use(textTool('clear'))`, theEditor), nil))
	save()

	if plain := stored(); plain.BodyHTML != "" || plain.Body != "Hello" {
		t.Errorf("without its formatting the module is kept as %q saying %q; want words alone", plain.BodyHTML, plain.Body)
	}
}

// A field hands over the words where nothing in them is formatted, as a field of the
// browser's would, and the markup where anything is; what it was given and nobody has
// written in, it hands over as it was given. A text that was emptied is no words, by
// the name of the words: as markup it would leave the ones there were.
func TestAFormattedFieldHandsOverWordsOrMarkup(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	expect := func(what, want string) {
		t.Helper()

		var written string
		p.evalJSON(fmt.Sprintf(`JSON.stringify(JSON.stringify(document.querySelector(%q).written()))`, theEditor), &written)

		if written != want {
			t.Errorf("%s is handed over as %s, want %s", what, written, want)
		}
	}

	give := func(words, markup string) {
		t.Helper()
		p.run("give the field a text", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).write(%q, %q)`, theEditor, words, markup), nil))
	}

	give("a\n\nb", "")
	expect("what it was given", `{"body":"a\n\nb"}`)
	p.run("go into the text", p.click(theEditor+" .text-surface"))
	p.typeKeys("<Ctrl+End> c<Enter>d")
	expect("what somebody typed", `{"body":"a\n\nb c\n\nd"}`)
	p.typeKeys("<Ctrl+b>e")
	expect("a sign in bold", `{"bodyHtml":"<p>a</p><p>b c</p><p>d<strong>e</strong></p>"}`)
	p.typeKeys("<Ctrl+a><Backspace>")
	expect("a text that was emptied", `{"body":""}`)
	p.writeInTheEditor(`<h2>a|</h2>`, "<Backspace>")
	expect("a heading that was emptied", `{"body":""}`)

	give("a", "<p><b>a</b></p>")
	expect("a formatted text it was given", `{"bodyHtml":"<p><b>a</b></p>"}`)
}

// Text half written is there again after a reload with what it was formatted as, down
// to the line above it somebody was about to write in, and is saved as that.
func TestAFormattedTextHalfWrittenOutlivesAReload(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.writeInTheEditor(`<p>x|</p><ul><li><p>a <strong>b</strong></p></li></ul>`, "<Backspace>")
	p.run("reload", chromedp.Reload(), chromedp.WaitVisible("#tabs", chromedp.ByID))
	p.waitGone("#login-screen")
	p.settleWizard()
	p.settled()

	p.expectInTheEditor("after a reload", `<p>|</p><ul><li><p>a <strong>b</strong></p></li></ul>`)

	var written map[string]string
	p.evalJSON(fmt.Sprintf(`JSON.stringify(document.querySelector(%q).written())`, theEditor), &written)

	if len(written) != 1 || !strings.Contains(written["bodyHtml"], "<strong>b</strong>") {
		t.Errorf("after a reload the field hands over %v; want the word in bold", written)
	}
}

// The text can be written as the HTML it is kept as. What is written there is the
// text from the first sign on, a tool that has nothing to do there does nothing, and
// it is one step to take back.
func TestATextIsWrittenAsHTML(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.run("have every tool in sight", chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).tools.showAll()`, theEditor), nil))
	p.writeInTheEditor(`<h2>a</h2><ul><li><p>b|</p></li></ul>`, "")

	const source = theEditor + " .text-source"

	p.run("show the HTML", p.click(tool("source")), chromedp.WaitVisible(source, chromedp.ByQuery))

	if got, want := p.value(source), "<h2>a</h2>\n<ul>\n<li><p>b</p></li>\n</ul>"; got != want {
		t.Errorf("the text reads as\n%s\nwant\n%s", got, want)
	}

	if p.visible(theEditor + " .text-surface") {
		t.Error("the text stands beside its HTML")
	}

	p.run("press a tool for the text", p.click(tool("strong")))
	p.typeKeys("<Ctrl+a>")
	p.run("write other HTML", chromedp.KeyEvent(`<p>c <b>d</b><script>alert(1)</script></p>`))

	if words := p.value(theEditor); words != "c d" {
		t.Errorf("what is written as HTML says %q, want %q", words, "c d")
	}

	p.run("show the text", p.click(tool("source")))
	p.waitGone(source)
	p.expectInTheEditor("written as HTML", `<p>|c <strong>d</strong></p>`)
	p.typeKeys("<Ctrl+z>")
	p.expectInTheEditor("the HTML taken back", `<h2>a</h2><ul><li><p>b|</p></li></ul>`)
}

// Taking back goes as far as what the form put into the field and no further, and a
// pause in the typing ends a step.
func TestAStepBackEndsWhereAPauseWas(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.writeInTheEditor(`<p>given |</p>`, "ab")
	p.run("let more than a second pass", chromedp.Evaluate(`(() => { const now = Date.now(); Date.now = () => now + TYPING_PAUSE; })()`, nil))
	p.typeKeys("cd")
	p.expectInTheEditor("typed", `<p>given abcd|</p>`)

	for _, want := range []string{`<p>given ab|</p>`, `<p>given&nbsp;|</p>`, `<p>given&nbsp;|</p>`} {
		p.typeKeys("<Ctrl+z>")
		p.expectInTheEditor("a step back", want)
	}
}
