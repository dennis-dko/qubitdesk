package richtext

import (
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/markuptest"
)

// TestATextIsKeptAsWhatItSays reads every text of markuptest.Written, and what is
// kept once more: a text saved again without a change has to be the text that
// was there. The browser suite asks the same of the page's own reader.
func TestATextIsKeptAsWhatItSays(t *testing.T) {
	for _, tc := range markuptest.Written {
		t.Run(tc.Name, func(t *testing.T) {
			kept := Parse(tc.Markup).Markup()
			if kept != tc.Kept {
				t.Fatalf("read %q\nkept %q\nwant %q", tc.Markup, kept, tc.Kept)
			}

			if again := Parse(kept).Markup(); again != kept {
				t.Errorf("saved again without a change it becomes\n%q\nand was\n%q", again, kept)
			}
		})
	}
}

// TestCellsInNoTableStandOnLinesOfTheirOwn asks what no browser can be asked,
// because it drops such a cell: a mail that lost its table keeps the words that
// stood in one apart.
func TestCellsInNoTableStandOnLinesOfTheirOwn(t *testing.T) {
	const markup, want = `<tr><td>a</td><td>b</td></tr>`, `<p>a<br>b</p>`

	if kept := Parse(markup).Markup(); kept != want {
		t.Errorf("%q is kept as %q, want %q", markup, kept, want)
	}
}

// TestTheTextOfAFormattedOneReadsAsOne holds what a reader without formatting is
// given: every word, and what a list, a quote and a link would otherwise lose.
func TestTheTextOfAFormattedOneReadsAsOne(t *testing.T) {
	for _, tc := range []struct{ name, markup, text string }{
		{"paragraphs", `<p>a</p><p>b<br>c</p>`, "a\n\nb\nc"},
		{"an empty line", `<p>a</p><p><br></p><p>b</p>`, "a\n\n\n\nb"},
		{"marks", `<p><b>a</b> <i>b</i>&nbsp;c</p>`, "a b c"},
		{"a list", `<p>To do:</p><ul><li>a</li><li>b<ol><li>c</li><li>d</li></ol></li></ul><p>e</p>`,
			"To do:\n\n- a\n- b\n  1. c\n  2. d\n\ne"},
		{"a list of ten", `<ol>` + strings.Repeat(`<li>a<br>b</li>`, 10) + `</ol>`,
			"1. a\n   b\n2. a\n   b\n3. a\n   b\n4. a\n   b\n5. a\n   b\n6. a\n   b\n" +
				"7. a\n   b\n8. a\n   b\n9. a\n   b\n10. a\n    b"},
		{"a quote", `<blockquote><p>a</p><p>b</p><blockquote>c</blockquote></blockquote>`, "> a\n>\n> b\n>\n> > c"},
		{"a listing", "<pre>a\n  b</pre>", "a\n  b"},
		{"a listing that starts further in", "<pre>\n\n  a \nb</pre>", "  a\nb"},
		{"a space at the end of a line", `<p>a&nbsp;<br>b<b>&nbsp;</b></p><ul><li>c&nbsp;</li></ul>`, "a\nb\n\n- c"},
		{"a rule", `a<hr>b`, "a\n\n----------\n\nb"},
		{"a table", `<table><tr><th>a</th><th>b</th></tr><tr><td>c<br>d</td><td></td></tr></table>`, "a | b\nc d |"},
		{"a link", `<p>See <a href="https://example.com/a">the <b>guide</b></a>.</p>`, "See the guide <https://example.com/a>."},
		{"a link that says where it leads", `<a href="https://www.example.com/">example.com</a> <a href="mailto:a@example.com">a@example.com</a>`,
			"example.com a@example.com"},
		{"two links beside each other", `<a href="https://example.com/1">a</a><a href="https://example.com/2">b</a>`,
			"a <https://example.com/1>b <https://example.com/2>"},
		{"pictures", `<p>a <img src="cid:1" alt="The screen"></p><figcaption>b</figcaption><p><img src="cid:2"></p>`, "a [The screen]\n\nb\n\n[2]"},
		{"a picture in a link", `<a href="https://example.com/"><img src="cid:1" alt="Logo"></a>`, "[Logo] <https://example.com/>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if text := Parse(tc.markup).Text(); text != tc.text {
				t.Errorf("read %q\nsays %q\nwant %q", tc.markup, text, tc.text)
			}
		})
	}
}

// TestATextWithoutFormattingIsPlain holds which texts need no markup beside them.
func TestATextWithoutFormattingIsPlain(t *testing.T) {
	for _, plain := range []string{``, `a`, `<p>a</p><p><br></p><p>b<br>c</p>`, `<div>a</div>`, `<span style="color:#010203">a</span>`} {
		if !Parse(plain).Plain() {
			t.Errorf("%q is held to be formatted", plain)
		}
	}

	for _, formatted := range []string{
		`<b>a</b>`, `<h2>a</h2>`, `<ul><li>a</li></ul>`, `<p align="center">a</p>`, `a<hr>`, `<pre>a</pre>`,
		`<a href="https://example.com/">a</a>`, `<blockquote>a</blockquote>`, `<font color="#b42318">a</font>`,
		`<img src="cid:1">`, `<figcaption>a</figcaption>`,
	} {
		if Parse(formatted).Plain() {
			t.Errorf("%q is held to be plain", formatted)
		}
	}
}

// TestATextOfNothingIsEmpty holds what nobody wrote anything into.
func TestATextOfNothingIsEmpty(t *testing.T) {
	for _, nothing := range []string{``, ` `, `<p></p>`, `<p><br></p>`, `<div><b>&nbsp;</b></div>`, `<ul><li></li></ul>`, `<script>a</script>`,
		`<img src="https://example.com/pixel">`, `<img alt=" ">`} {
		if document := Parse(nothing); !document.Empty() || document.Markup() != "" || document.Text() != "" {
			t.Errorf("%q is kept as %q", nothing, document.Markup())
		}
	}

	if Parse(`<hr>`).Empty() || Parse(`<img src="cid:1">`).Empty() {
		t.Error("a rule or a picture is held to be nothing")
	}
}

// TestPlainWordsBecomeATextOfTheirParagraphs holds what plain words are beside a
// formatted text: their paragraphs and lines, none of what they say read as
// markup, and the words they were again once they are read as plain text.
func TestPlainWordsBecomeATextOfTheirParagraphs(t *testing.T) {
	for _, tc := range []struct{ words, want string }{
		{"", ``},
		{" \n\n", ``},
		{"a", `<p>a</p>`},
		{"a\nb\n\nc", `<p>a<br>b</p><p>c</p>`},
		{"a\r\nb\r\n\r\nc\r\n", `<p>a<br>b</p><p>c</p>`},
		{"a\n\n\n\nb", `<p>a</p><p><br></p><p>b</p>`},
		{"a <b>b</b> & c", `<p>a &lt;b&gt;b&lt;/b&gt; &amp; c</p>`},
		{"- a\n- b", `<p>- a<br>- b</p>`},
		{"a\n b\n  c   d\n\n    e", "<p>a<br>\u00a0b<br>\u00a0\u00a0c \u00a0 d</p><p>\u00a0\u00a0 \u00a0e</p>"},
	} {
		document := FromText(tc.words)
		if made := document.Markup(); made != tc.want {
			t.Errorf("%q becomes %q, want %q", tc.words, made, tc.want)
		}

		words := strings.TrimSpace(strings.ReplaceAll(tc.words, "\r\n", "\n"))
		if said := document.Text(); said != words {
			t.Errorf("%q says %q as a text", tc.words, said)
		}

		if !document.Plain() {
			t.Errorf("%q is held to be formatted", tc.words)
		}

		if again := Parse(tc.want).Markup(); again != tc.want {
			t.Errorf("%q becomes %q, which is read as %q", tc.words, tc.want, again)
		}
	}

	if made, want := FromText("a\tb  \n \nc").Markup(), "<p>a \u00a0 \u00a0b</p><p>c</p>"; made != want {
		t.Errorf("a tab and the spaces nobody sees become %q, want %q", made, want)
	}
}

// TestTextsAreJoinedOneAfterAnother holds a text put together of several to say
// each of them, and none of them to be changed by it.
func TestTextsAreJoinedOneAfterAnother(t *testing.T) {
	first, second := FromText("You are covering."), Parse(`<ul><li>a</li></ul>`)

	joined := Join(first, Document{}, second)
	if want := `<p>You are covering.</p><ul><li>a</li></ul>`; joined.Markup() != want {
		t.Errorf("the two joined read %q, want %q", joined.Markup(), want)
	}

	if first.Markup() != `<p>You are covering.</p>` || second.Markup() != `<ul><li>a</li></ul>` {
		t.Errorf("joining changed what was joined: %q and %q", first.Markup(), second.Markup())
	}
}

// TestWhatFillsATextIsNoMarkup fills placeholders with what a customer chose: a
// ticket's title is somebody else's words, and written into markup as they stand
// they would be theirs to format - or to run.
func TestWhatFillsATextIsNoMarkup(t *testing.T) {
	fill := func(text string) string {
		return strings.NewReplacer(
			"<QBD_TICKET_Title>", `<img src=x onerror=alert(1)> & "more"`,
			"<QBD_TICKET_Body>", "one\ntwo\x00",
			"<QBD_TICKET_TicketID>", "42",
			"<QBD_TICKET_Address>", "a b&c/d@example.com",
			"<QBD_TICKET_Nothing>", "",
		).Replace(text)
	}

	for _, tc := range []struct{ name, markup, want string }{
		{"in a paragraph", `<p><b>&lt;QBD_TICKET_Title&gt;</b></p>`,
			`<p><strong>&lt;img src=x onerror=alert(1)&gt; &amp; "more"</strong></p>`},
		{"with several lines", `<ul><li>&lt;QBD_TICKET_Body&gt;</li></ul>`, `<ul><li>one<br>two</li></ul>`},
		{"with nothing", `<p>a <b>&lt;QBD_TICKET_Nothing&gt;</b></p>`, `<p>a </p>`},
		{"with nothing in a listing", `<p>a</p><pre>&lt;QBD_TICKET_Nothing&gt;</pre>`, `<p>a</p>`},
		{"with nothing in a table and a list", `<table><tr><td>&lt;QBD_TICKET_Nothing&gt;</td><td>b</td></tr></table>` +
			`<ul><li>&lt;QBD_TICKET_Nothing&gt;</li></ul>`,
			`<table><tbody><tr><td><br></td><td>b</td></tr></tbody></table><ul><li><br></li></ul>`},
		{"in a link", `<a href="https://desk.example.com/tickets/<QBD_TICKET_TicketID>">#&lt;QBD_TICKET_TicketID&gt;</a>`,
			`<p><a href="https://desk.example.com/tickets/42">#42</a></p>`},
		{"in what a link asks a page for", `<a href="https://desk.example.com/?q=<QBD_TICKET_TicketID>">a</a>`,
			`<p><a href="https://desk.example.com/?q=42">a</a></p>`},
		{"beside a picture", `<p><img src="cid:1" alt="a">&lt;QBD_TICKET_TicketID&gt;</p>`, `<p><img src="cid:1" alt="a">42</p>`},
		{"in a link to a mailbox", `<a href="mailto:<QBD_TICKET_TicketID>@example.com">a</a>`, `<p><a href="mailto:42@example.com">a</a></p>`},
		{"escaped in a link", `<a href="https://desk.example.com/?q=%3CQBD_TICKET_Address%3E&x=%3CQBD_NO_Such%3E">a</a>`,
			`<p><a href="https://desk.example.com/?q=a%20b%26c%2Fd%40example.com&amp;x=%3CQBD_NO_Such%3E">a</a></p>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := Parse(tc.markup)
			before := document.Markup()

			if filled := document.Fill(fill).Markup(); filled != tc.want {
				t.Errorf("filled %q\nwant   %q", filled, tc.want)
			}

			if document.Markup() != before {
				t.Errorf("filling changed the text it was filled from: %q", document.Markup())
			}

			// A text filled is sent as well, in both the ways a mail says it.
			if filled := document.Fill(fill); filled.Mail() == "" || strings.Contains(filled.Text(), "QBD_TICKET") {
				t.Errorf("a mail would say %q", filled.Text())
			}
		})
	}
}

// TestATextKeepsThePicturesThereIsAFileFor reads texts whose pictures have a file,
// have none, and say nothing in words, which their file's name then does.
func TestATextKeepsThePicturesThereIsAFileFor(t *testing.T) {
	files := map[string]string{"1": "screen.png", "2": " a \n b "}
	file := func(id string) (string, bool) {
		name, there := files[id]

		return name, there
	}

	for _, tc := range []struct{ name, markup, want string }{
		{"one with its own words", `<p>a <img src="cid:1" alt="b" width="80" align="left"></p>`, `<p>a <img src="cid:1" alt="b" width="80" class="align-left"></p>`},
		{"ones by their file's name", `<p><img src="cid:1"><img src="cid:2"></p>`, `<p><img src="cid:1" alt="screen.png"><img src="cid:2" alt="a b"></p>`},
		{"one without a file, for its words", `<p>a <img src="cid:3" alt="b"> <b>c<img src="cid:1">d</b></p>`,
			`<p>a [b] <strong>c<img src="cid:1" alt="screen.png">d</strong></p>`},
		{"one with neither", `<p><img src="cid:3"></p><p>a <img src="cid:3"> b</p><ul><li><img src="cid:3"></li><li><img src="cid:1"></li></ul>`,
			`<p>a b</p><ul><li><img src="cid:1" alt="screen.png"></li></ul>`},
		{"nothing but one with neither", `<p><img src="cid:3"></p>`, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := Parse(tc.markup)
			before := document.Markup()
			kept := document.Keeping(file)

			if kept.Markup() != tc.want {
				t.Errorf("kept %q\nwant %q", kept.Markup(), tc.want)
			}

			if again := Parse(kept.Markup()); again.Markup() != kept.Markup() || again.Text() != kept.Text() {
				t.Errorf("read again it is %q", again.Markup())
			}

			if document.Markup() != before {
				t.Errorf("the text it was kept of has become %q", document.Markup())
			}
		})
	}

	if without := Parse(`<p>a <img src="cid:1" alt="b"><img src="cid:2"></p>`).WithoutPictures().Markup(); without != `<p>a [b]</p>` {
		t.Errorf("without its pictures a text is %q", without)
	}

	if ids := Parse(`<ul><li><img src="cid:1"></li></ul><p><img src="cid:2"><img src="cid:1"></p>`).Pictures(); !slices.Equal(ids, []string{"1", "2"}) {
		t.Errorf("the pictures of a text are %q", ids)
	}
}

// TestAMailSaysEveryLookOnItsElement holds a mail to what a mail program can
// show: no class it has no stylesheet for, no mark element Outlook does not
// know, and nothing fetched from anywhere.
func TestAMailSaysEveryLookOnItsElement(t *testing.T) {
	page := Parse(`<h1>a</h1><p align="center"><span class="tone-red">b</span><mark>c</mark></p>` +
		`<table><tr><th>d</th><td align="right">e</td></tr></table><ul><li>f</li></ul><blockquote>g</blockquote>` +
		`<pre>h</pre><hr><p><code>i</code> <a href="https://example.com/">j</a></p>` +
		`<p><img src="cid:1" alt="k" width="400"><img src="cid:2" align="right"></p><figcaption>l</figcaption>`).Mail()

	for _, want := range []string{
		`<!DOCTYPE html>`, `charset=utf-8`,
		`<p style="margin:0 0 12px;text-align:center"><span style="color:#b42318">b</span>` +
			`<span style="background-color:#fdf0a8;color:#1d2939">c</span></p>`,
		`<td style="padding:4px 8px;border:1px solid #d0d5dd;text-align:left;vertical-align:top;text-align:right">e</td>`,
		`<a href="https://example.com/">j</a>`, `<li>f</li>`,
		`<img src="cid:1" alt="k" width="400" style="max-width:100%;height:auto;border:0">`,
		`<img src="cid:2" alt="" align="right" style="max-width:100%;height:auto;border:0;float:right;margin:0 0 8px 12px">`,
		`<p style="margin:0 0 12px;font-size:12px;color:#475467">l</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the mail does not say %q:\n%s", want, page)
		}
	}

	for _, element := range regexp.MustCompile(`<(h1|p|table|th|td|ul|blockquote|pre|hr|code|img)\b[^>]*>`).FindAllString(page, -1) {
		if !strings.Contains(element, ` style="`) {
			t.Errorf("%s says nothing about how it looks", element)
		}
	}

	for _, never := range []string{"class=", "<mark", "<figcaption", "url(", "<script", "<link", `src="http`} {
		if strings.Contains(page, never) {
			t.Errorf("the mail carries %q:\n%s", never, page)
		}
	}
}

// TestATextNestedTooDeeplyIsReadFlatter reads a correspondence quoted more often
// than it is shown, and markup nobody wrote, and holds every word to be kept.
func TestATextNestedTooDeeplyIsReadFlatter(t *testing.T) {
	const turns = 40

	document := Parse(strings.Repeat(`<blockquote><p>said</p>`, turns) + strings.Repeat(`</blockquote>`, turns))

	if said := strings.Count(document.Text(), "said"); said != turns {
		t.Errorf("%d of %d turns are kept", said, turns)
	}

	if deep := strings.Count(document.Markup(), "<blockquote>"); deep != maxDepth {
		t.Errorf("the quotes are kept %d deep, want %d", deep, maxDepth)
	}

	if again := Parse(document.Markup()).Markup(); again != document.Markup() {
		t.Error("saved again without a change it is another text")
	}

	// Nobody nests five thousand elements, and somebody who does loses no word.
	for _, piece := range []string{`<div>said `, `<b title="%d"><span>said `, `<table><tr><td>said<td>`, `<ul><li>said `} {
		markup := strings.Repeat(piece, 5000) + strings.Repeat(`</div>`, 5000)

		if said := strings.Count(Parse(markup).Text(), "said"); said != 5000 {
			t.Errorf("%d of 5000 words are kept in %s five thousand deep", said, piece)
		}
	}
}

// TestALongTextIsReadAsFastAsItIsLong reads a megabyte of what a mail is made of,
// each in a few tenths of a second at the most. A third of it took over twenty
// seconds while a run was put together as a string, copied whole for every piece
// added to it - which is what somebody writing a mail could have held the server
// with. The last goes ever deeper, and looks for what is open all the way up.
func TestALongTextIsReadAsFastAsItIsLong(t *testing.T) {
	const patience = 5 * time.Second

	for _, piece := range []string{
		`a<br>`, `a<b></b>`, `a <i> </i>`, `<p>a</p>`, `<li>a`, `<span style="color:red;;;">a</span>`,
		`<table><tr><td>a<td>b</table>`, `<q></b>`, `<img src=cid:a>`,
	} {
		started := time.Now()

		document := Parse(strings.Repeat(piece, 1_000_000/len(piece)))
		_, _ = document.Markup(), document.Text()

		if took := time.Since(started); took > patience {
			t.Errorf("a megabyte of %s took %v", piece, took)
		}
	}
}

// TestMarkupTakesNoMoreRoomThanItIsLong reads formatting that is opened and never
// closed over thousands of paragraphs. A browser opens it again in every one of
// them, an element for each, and so did this package while it read as one:
// twenty-two kilobytes took 155 megabytes, and what a mail may bring in would
// have ended the process. What is written has to stay in proportion as well: a
// link goes over every paragraph it holds, its address with it.
func TestMarkupTakesNoMoreRoomThanItIsLong(t *testing.T) {
	const (
		length = 200_000
		read   = 1000 // bytes taken for each byte of markup
		write  = 40   // bytes written for each byte of markup
	)

	opened := new(strings.Builder)
	opened.WriteString(`<p>`)

	for i := range 200 {
		fmt.Fprintf(opened, `<b title="%d">`, i)
	}

	for _, tc := range []struct{ name, before, piece string }{
		{"formatting left open", opened.String(), `<p>x`},
		{"formatting that takes away what the last one gave", `<p>` + strings.Repeat(`<b><i style="font-weight:normal">`, 100), `<p>x`},
		{"a link around a list", `<a href="https://example.com/` + strings.Repeat("a", 1900) + `"><ul>`, `<li>x`},
		{"a link left open", `<p><a href="https://example.com/` + strings.Repeat("a", 1900) + `">`, `<p>x`},
		{"every mark there is", `<p><a href="https://example.com/"><b><i><u><s><sub><code><font color="#b42318"><mark>`, `<p>x`},
		{"cells", ``, `<table><tr><td>x<td>y</table>`},
		{"pictures in a link", `<a href="https://example.com/` + strings.Repeat("a", 1900) + `">`, `<img src=cid:a>`},
		{"tables left open", ``, `<table><tr><td>x<td>y`},
		{"lists", strings.Repeat(`<ul><li>`, 16), `<br>x`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			markup := tc.before + strings.Repeat(tc.piece, length/len(tc.piece))

			var before, after runtime.MemStats

			runtime.ReadMemStats(&before)

			document := Parse(markup)

			runtime.ReadMemStats(&after)

			if took := after.TotalAlloc - before.TotalAlloc; took > uint64(read*len(markup)) {
				t.Errorf("%d bytes of markup took %d to read, %d for each", len(markup), took, took/uint64(len(markup)))
			}

			for form, long := range map[string]int{
				"markup": len(document.Markup()), "a mail": len(document.Mail()), "text": len(document.Text()),
			} {
				if long > write*len(markup) {
					t.Errorf("%d bytes of markup are %d bytes of %s, %d for each", len(markup), long, form, long/len(markup))
				}
			}
		})
	}
}

// FuzzWhatIsKeptIsKept reads whatever comes and holds what is kept to be nothing
// but this package's own markup, the same when it is read again, and to be
// written in every way there is, its words filled with nothing included.
func FuzzWhatIsKeptIsKept(f *testing.F) {
	for _, tc := range markuptest.Written {
		f.Add(tc.Markup)
	}

	tags := regexp.MustCompile(`<[^>]*>`)
	known := regexp.MustCompile(`^(?:</?(?:p|h[1-6]|figcaption|pre|ul|ol|li|blockquote|table|tbody|tr|td|th|a|strong|em|u|s|sub|sup|code|span|mark)>` +
		`|<(?:br|hr)>|<(?:p|h[1-6]|figcaption|td|th)(?: class="align-(?:center|right|justify)")?(?: colspan="\d+")?(?: rowspan="\d+")?>` +
		`|<(?:span|mark) class="tone-[a-z]+">|<a href="(?:https?://|mailto:|tel:)[^"<>]+">` +
		`|<img src="cid:[^"<> ]+" alt="[^"<>]*"(?: width="\d+")?(?: class="align-(?:left|right)")?>)$`)

	f.Fuzz(func(t *testing.T, markup string) {
		document := Parse(markup)
		kept := document.Markup()

		for _, tag := range tags.FindAllString(kept, -1) {
			if !known.MatchString(tag) {
				t.Fatalf("%q is kept with %q", markup, tag)
			}
		}

		if twice := Parse(kept); twice.Markup() != kept || twice.Text() != document.Text() {
			t.Fatalf("%q is kept as\n%q and then as\n%q, saying\n%q and then\n%q", markup, kept, twice.Markup(), document.Text(), twice.Text())
		}

		plain := FromText(strings.ToValidUTF8(markup, ""))
		if read := Parse(plain.Markup()); read.Markup() != plain.Markup() || read.Text() != plain.Text() || !plain.Plain() {
			t.Fatalf("%q as plain words is\n%q, read as\n%q", markup, plain.Markup(), read.Markup())
		}

		if strings.ContainsAny(document.Text(), "\x00\u200B\uFFFC") {
			t.Fatalf("%q says %q", markup, document.Text())
		}

		for _, said := range []string{"", "\n", "a\nb"} {
			filled := document.Fill(func(string) string { return said })
			_, _, _ = filled.Markup(), filled.Mail(), filled.Text()
		}
	})
}
