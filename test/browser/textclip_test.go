//go:build browser

package browser

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/chromedp/cdproto/input"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// clipboard is what one program hands another: words, and the same as markup.
type clipboard struct {
	Markup string `json:"markup"`
	Words  string `json:"words"`
}

// handOver has the editor take an event of a clipboard - its kind, its type, and more
// of what it says - and answers what that clipboard holds afterwards. It is one of the
// page's own: the machine's is somebody's.
func (p *page) handOver(kind, event, more string, given clipboard) clipboard {
	p.t.Helper()

	written, err := json.Marshal(given)
	if err != nil {
		p.t.Fatal(err)
	}

	var left clipboard

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const { surface } = document.querySelector(%q);
		const { markup, words } = %s;
		const data = new DataTransfer();

		if (markup) data.setData('text/html', markup);
		if (words) data.setData('text/plain', words);
		surface.dispatchEvent(new %s(%q, { %s bubbles: true, cancelable: true, clipboardData: data, dataTransfer: data }));

		return { markup: data.getData('text/html'), words: data.getData('text/plain') };
	})())`, theEditor, written, kind, event, more), &left)

	return left
}

// pasteInTheEditor pastes something where the cursor stands.
func (p *page) pasteInTheEditor(given clipboard) {
	p.t.Helper()
	p.handOver("ClipboardEvent", "paste", "", given)
}

// What is pasted comes in as the text it is, from wherever it was copied: with the
// formatting a text can have, without a look of its own, and as signs where only
// signs can stand.
func TestWhatIsPastedComesInAsTheTextItIs(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	const link = `<a href="https://example.com/x">`

	for _, tc := range []struct {
		what, before string
		given        clipboard
		after        string
	}{
		{"words of a page", `<p>a |d</p>`,
			clipboard{`<meta charset="utf-8"><span style="font-weight: 700; color: rgb(12, 34, 56); font-family: Arial">b</span><span> c</span>`, "b c"},
			`<p>a <strong>b</strong> c|d</p>`},
		{"words with the space behind them", `<p>|c</p>`, clipboard{`<b>a b</b>`, "a b "}, `<p><strong>a b</strong> |c</p>`},
		{"words alone", `<p>a|d</p>`, clipboard{"", "b c"}, `<p>ab c|d</p>`},
		{"lines of words", `<p>a|</p>`, clipboard{"", "b\r\nc\r\n\r\nd"}, `<p>ab<br>c</p><p>d|</p>`},
		{"words for others", `<p>a[b]<strong>c</strong></p>`, clipboard{"", "x"}, `<p>ax|<strong>c</strong></p>`},
		{"a table of a spreadsheet", `<p>a|</p>`,
			clipboard{`<table><tr><td>1</td><td>2</td></tr><tr><td>3</td><td>4</td></tr></table>`, "1\t2\n3\t4"},
			`<p>a</p><table><tbody><tr><td><p>1</p></td><td><p>2</p></td></tr><tr><td><p>3</p></td><td><p>4|</p></td></tr></tbody></table><p><br></p>`},
		{"a script and a picture", `<p>a|</p>`, clipboard{`<script>alert(1)</script><img src="x" onerror="alert(1)">`, ""}, `<p>a|</p>`},
		{"a picture for words", `<p>a[b]</p>`, clipboard{`<img src="x">`, ""}, `<p>a[b]</p>`},
		{"a picture at an address", `<p>a|</p>`, clipboard{`b <img src="https://example.com/c.png" alt="c"> d`, ""}, `<p>ab [c] d|</p>`},
		{"into a listing", "<pre>a|</pre><p>c</p>", clipboard{`<b>b</b>`, "b\n  c"}, "<pre>ab\n  c|</pre><p>c</p>"},
		{"an address", `<p>see |</p>`, clipboard{"", "https://example.com/x"}, `<p>see ` + link + `https://example.com/x|</a></p>`},
		{"an address for words", `<p>see [here]</p>`, clipboard{"", "https://example.com/x\n"}, `<p>see ` + link + `[here]</a></p>`},
		{"an address into a listing", "<pre>see [here]</pre><p>c</p>", clipboard{"", "https://example.com/x"},
			"<pre>see https://example.com/x|</pre><p>c</p>"},
		{"an address into a link", `<p>` + link + `a|b</a></p>`, clipboard{"", "https://example.com/y"}, `<p>` + link + `ahttps://example.com/y|b</a></p>`},
		{"a script as an address", `<p>see [here]</p>`, clipboard{"", "javascript:alert(1)"}, `<p>see javascript:alert(1)|</p>`},
	} {
		p.writeInTheEditor(tc.before, "")
		p.pasteInTheEditor(tc.given)
		p.expectInTheEditor(tc.what, tc.after)
	}

	// One step back is all of it.
	p.writeInTheEditor(`<p>a[b]c</p>`, "")
	p.pasteInTheEditor(clipboard{"", "x\n\ny"})
	p.typeKeys("<Ctrl+z>")
	p.expectInTheEditor("a paste taken back", `<p>a[b]c</p>`)
}

// What is copied out of a text is the text and not how this page draws it: another
// program is told the colours in the way it reads them, one that takes words alone is
// given those, and a text of this application takes back what it was.
func TestWhatIsCopiedIsTheTextAlone(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	for _, tc := range []struct {
		what, text string
		copied     clipboard
	}{
		{"words", `<p>a <strong>b[c</strong> d]</p>`, clipboard{`<p><strong>c</strong> d</p>`, "c d"}},
		{"a line", `<p>a</p><h2>[b</h2><p>]c</p>`, clipboard{`<h2>b</h2>`, "b"}},
		{"lines", `<p>a[b</p><p>c]d</p>`, clipboard{`<p>b</p><p>c</p>`, "b\n\nc"}},
		{"a list", `<ul><li><p>a</p></li><li><p>[b</p></li><li><p>c]</p></li></ul>`,
			clipboard{`<ul><li><p>b</p></li><li><p>c</p></li></ul>`, "b\nc"}},
		{"a colour", `<p class="align-center">a</p><p><span class="tone-red">[b]</span></p>`,
			clipboard{`<p><span class="tone-red" style="color: rgb(180, 35, 24);">b</span></p>`, "b"}},
	} {
		p.writeInTheEditor(tc.text, "")

		if copied := p.handOver("ClipboardEvent", "copy", "", clipboard{}); copied != tc.copied {
			t.Errorf("%s of %s:\ncopied %+v\nwant   %+v", tc.what, tc.text, copied, tc.copied)
		}

		p.expectInTheEditor(tc.what+" copied", tc.text)
	}

	// A picture goes along as it is shown here, with the id it has here, and stays where it was.
	p.writeInTheEditor(`<p>a[<img data-cid="1" alt="x" class="align-right">b]</p>`, "")

	want := clipboard{`<p><img data-cid="1" alt="x" class="align-right" src="` + markuptest.PictureAddress + `" style="float: right;">b</p>`, "[x]b"}
	if copied := p.handOver("ClipboardEvent", "copy", "", clipboard{}); copied != want {
		t.Errorf("a picture:\ncopied %+v\nwant   %+v", copied, want)
	}

	p.expectInTheEditor("a picture copied", `<p>a[<img src="cid:1" alt="x" class="align-right">b]</p>`)

	// Alone it is drawn as selected, which is nobody else's.
	p.writeInTheEditor(`<p>a[<img data-cid="1" alt="x">]b</p>`, "")
	p.waitEvaluates("how it is drawn", `String(document.querySelector('`+theEditor+` img').hasAttribute('data-chosen'))`, "true")

	want = clipboard{`<p><img data-cid="1" alt="x" src="` + markuptest.PictureAddress + `"></p>`, "[x]"}
	if copied := p.handOver("ClipboardEvent", "copy", "", clipboard{}); copied != want {
		t.Errorf("a picture alone:\ncopied %+v\nwant   %+v", copied, want)
	}

	// Cut out of one place and pasted into another, a text is what it was.
	p.writeInTheEditor(`<p>a[b</p><ul><li><p><mark class="tone-green">c</mark>]d</p></li></ul>`, "")
	cut := p.handOver("ClipboardEvent", "cut", "", clipboard{})
	p.expectInTheEditor("cut out", `<p>a|d</p>`)

	p.writeInTheEditor(`<p>x|</p>`, "")
	p.pasteInTheEditor(cut)
	p.expectInTheEditor("pasted elsewhere", `<p>xb</p><ul><li><p><mark class="tone-green">c|</mark></p></li></ul>`)
}

// A word put together sign by sign, as a telephone's keyboard writes every one and
// the keyboards of many a language any, stands where it was written and under the
// marks chosen for it - although the browser writes it by itself, and says so only
// once it has.
func TestAWordPutTogetherIsTakenIn(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()

	compose := func(parts ...string) {
		t.Helper()

		for _, part := range parts {
			end := int64(len([]rune(part)))
			p.run("compose "+part, input.ImeSetComposition(part, end, end))
			p.drawn() // as slowly as somebody types
		}

		if word := parts[len(parts)-1]; word != "" {
			p.run("take the word", input.InsertText(word))
		}
	}

	for _, tc := range []struct{ what, before, keys, after string }{
		{"a word", `<p>a |</p>`, "", `<p>a hello|</p>`},
		{"a word in an empty text", `<p>|</p>`, "", `<p>hello|</p>`},
		{"a word in bold", `<p>a |</p>`, "<Ctrl+b>", `<p>a <strong>hello|</strong></p>`},
		{"a word behind one in bold", `<p><strong>a|</strong></p>`, "<Ctrl+b>", `<p><strong>a</strong>hello|</p>`},
		{"a word behind a link", `<p><a href="https://example.com">a|</a></p>`, "", `<p><a href="https://example.com">a</a>hello|</p>`},
		{"a word for another", `<p>a [b] c</p>`, "", `<p>a hello| c</p>`},
		{"a word for lines", `<p>a[b</p><h2>c]d</h2>`, "", `<p>ahello|d</p>`},
		{"a word over cells", `<table><tbody><tr><td><p>a[b</p></td><td><p>c]d</p></td></tr></tbody></table><p>e</p>`, "",
			`<table><tbody><tr><td><p>ahello|</p></td><td><p>d</p></td></tr></tbody></table><p>e</p>`},
		{"a word for everything", `<h1>[a</h1><ul><li><p>b]</p></li></ul>`, "", `<p>hello|</p>`},
		{"a word for a picture", `<p>a[<img data-cid="1" alt="x">]b</p>`, "", `<p>ahello|b</p>`},
		{"a word before a picture that words go on beside", `<p>a |<img data-cid="1" alt="x" class="align-right"></p>`, "", `<p>a hello|<img src="cid:1" alt="x" class="align-right"></p>`},
		{"a word behind one", `<p>a<img data-cid="1" alt="x" class="align-right">| b</p>`, "", `<p>a<img src="cid:1" alt="x" class="align-right">hello| b</p>`},
	} {
		p.writeInTheEditor(tc.before, tc.keys)
		compose("h", "hel", "hello")
		p.expectInTheEditor(tc.what, tc.after)
	}

	p.waitEvaluates("where that picture stands", `getComputedStyle(document.querySelector('`+theEditor+` img')).float`, "right")

	// One that is given up leaves the text as it was, and the cursor where it stood.
	for _, tc := range []struct{ what, before, after string }{
		{"a word given up", `<p>a |b</p>`, `<p>a |b</p>`},
		{"one before a picture that words go on beside", `<p>|<img data-cid="1" alt="x" class="align-right"></p>`, `<p>|<img src="cid:1" alt="x" class="align-right"></p>`},
		{"one behind a space before one", `<p>a |<img data-cid="1" alt="x" class="align-right"></p>`, `<p>a |<img src="cid:1" alt="x" class="align-right"></p>`},
	} {
		p.writeInTheEditor(tc.before, "")
		compose("h", "")
		p.expectInTheEditor(tc.what, tc.after)
	}

	// And it is one step to take back.
	p.writeInTheEditor(`<p>a |</p>`, "")
	compose("h", "hello")
	p.typeKeys("<Ctrl+z>")
	p.expectInTheEditor("a word taken back", `<p>a&nbsp;|</p>`)
}

// What is let go over a text goes in where it is let go, and a file does not have the
// browser leave the page for it.
func TestWhatIsDroppedGoesInWhereItIsLetGo(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()
	p.openTheEditor()
	p.writeInTheEditor(`<p>first|</p><p>second</p>`, "")

	var at struct{ X, Y float64 }

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const box = document.querySelector(%q).surface.lastElementChild.getBoundingClientRect();
		return { X: box.left + 1, Y: box.top + box.height / 2 };
	})())`, theEditor), &at)

	p.handOver("DragEvent", "drop", fmt.Sprintf("clientX: %f, clientY: %f,", at.X, at.Y), clipboard{"", "the "})
	p.expectInTheEditor("dropped before the second line", `<p>first</p><p>the |second</p>`)

	var left []string

	p.evalJSON(fmt.Sprintf(`JSON.stringify((() => {
		const { surface } = document.querySelector(%q);
		const data = new DataTransfer();
		data.items.add(new File(['x'], 'x.txt', { type: 'text/plain' }));

		return ['dragover', 'drop'].filter((type) => surface.dispatchEvent(
			new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: data })));
	})())`, theEditor), &left)

	if len(left) > 0 {
		t.Errorf("a file let go over the text is the browser's to open at its %v, which leaves the page and what was written", left)
	}
}
