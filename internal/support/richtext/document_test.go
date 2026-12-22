package richtext

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// read is markup read, for a case that is not about markup nobody can read.
func read(t testing.TB, markup string) Document {
	t.Helper()

	document, err := Parse(markup)
	if err != nil {
		t.Fatalf("reading %q: %v", markup, err)
	}

	return document
}

// written are texts as somebody hands them over, and how each is kept.
var written = []struct {
	name, markup, kept string
}{
	// What the page's editor writes, in the two engines it is typed in.
	{"a line", `Hello`, `<p>Hello</p>`},
	{"two lines of Chrome's", `<div>Hello</div><div>World</div>`, `<p>Hello<br>World</p>`},
	{"two paragraphs", `<p>Hello</p><p>World</p>`, `<p>Hello</p><p>World</p>`},
	{"an empty line between", `<p>a</p><p><br></p><p>b</p>`, `<p>a</p><p><br></p><p>b</p>`},
	{"empty lines around", `<p><br></p><p>a</p><p>&nbsp;</p><p></p>`, `<p>a</p>`},
	{"the line break that holds the cursor", `<p>a<br></p>`, `<p>a</p>`},
	{"a line break that is meant", `<p>a<br><br></p>`, `<p>a<br><br></p>`},
	{"line breaks within", `<p>a <br> b</p>`, `<p>a<br>b</p>`},
	{"marks as elements", `<b>a</b> <i>b</i> <u>c</u> <strike>d</strike> x<sub>2</sub><sup>3</sup>`,
		`<p><strong>a</strong> <em>b</em> <u>c</u> <s>d</s> x<sub>2</sub><sup>3</sup></p>`},
	{"marks as styles", `<span style="font-weight: bold">a</span><span style="font-style:italic">b</span>` +
		`<span style="text-decoration: underline line-through;">c</span>`,
		`<p><strong>a</strong><em>b</em><u><s>c</s></u></p>`},
	{"a mark taken away inside another", `<b>a<span style="font-weight: normal">b</span>c</b>`,
		`<p><strong>a</strong>b<strong>c</strong></p>`},
	{"the same marks however they are nested", `<i><b>a</b></i><b><i>b</i></b>`, `<p><strong><em>ab</em></strong></p>`},
	{"marks that overlap", `<b>a<i>b</i></b><i>c</i>`, `<p><strong>a<em>b</em></strong><em>c</em></p>`},
	{"a mark on nothing", `a<b></b>b`, `<p>ab</p>`},
	{"a mark over a line break", `<b>a<br>b</b>`, `<p><strong>a<br>b</strong></p>`},
	{"code in a line", `run <code>task test</code>`, `<p>run <code>task test</code></p>`},
	{"a colour of the palette, as Firefox writes it", `<font color="#b42318">a</font>`,
		`<p><span class="tone-red">a</span></p>`},
	{"a colour of the palette, as Chrome writes it", `<span style="color: rgb(23, 92, 211);">a</span>`,
		`<p><span class="tone-blue">a</span></p>`},
	{"a colour of somebody's own", `<span style="color: #010203">a</span>`, `<p>a</p>`},
	{"a highlight", `<span style="background-color: rgb(253, 240, 168)">a</span><mark>b</mark><mark class="tone-green">c</mark>`,
		`<p><mark class="tone-yellow">ab</mark><mark class="tone-green">c</mark></p>`},
	{"a class nobody here knows", `<span class="tone-gold huge">a</span>`, `<p>a</p>`},
	{"headings", `<h1>One</h1><h3>Three</h3>text`, `<h1>One</h1><h3>Three</h3><p>text</p>`},
	{"an alignment as a style", `<p style="text-align: center;">a</p>`, `<p class="align-center">a</p>`},
	{"an alignment as an attribute", `<div align="right"><p>a</p><p align="left">b</p></div>`,
		`<p class="align-right">a</p><p>b</p>`},
	{"an alignment nobody can have", `<p class="align-expression(1)">a</p>`, `<p>a</p>`},
	{"a rule", `a<hr>b`, `<p>a</p><hr><p>b</p>`},
	{"a list", `<ul><li>a</li><li><b>b</b></li></ul>`, `<ul><li>a</li><li><strong>b</strong></li></ul>`},
	{"a list Chrome put into a paragraph", `<p>x<ul><li>a</li></ul></p>`, `<p>x</p><ul><li>a</li></ul>`},
	{"a list in an entry", `<ol><li>a<ul><li>b</li></ul></li><li>c</li></ol>`,
		`<ol><li>a<ul><li>b</li></ul></li><li>c</li></ol>`},
	{"a list moved in, as an editor writes it", `<ul><li>a</li><ul><li>b</li></ul></ul>`,
		`<ul><li>a<ul><li>b</li></ul></li></ul>`},
	{"a list moved in at once", `<ul><ul><li>b</li></ul></ul>`, `<ul><li><ul><li>b</li></ul></li></ul>`},
	{"entries of paragraphs", `<ul><li><p>a</p></li><li><p>b</p><p>c</p></li></ul>`,
		`<ul><li>a</li><li><p>b</p><p>c</p></li></ul>`},
	{"entries that say nothing", `<ul><li><br></li><li>a</li><li> </li></ul><ol><li></li></ol>`, `<ul><li>a</li></ul>`},
	{"an entry without a list", `<li>a</li><li>b</li>`, `<p>a<br>b</p>`},
	{"a quote", `<blockquote>a</blockquote>`, `<blockquote><p>a</p></blockquote>`},
	{"a quote in a quote", `<blockquote><p>a</p><blockquote><p>b</p></blockquote></blockquote>`,
		`<blockquote><p>a</p><blockquote><p>b</p></blockquote></blockquote>`},
	{"a listing", "<pre>if a {\n  <b>b</b>\n}\n</pre>", "<pre>if a {\n  b\n}</pre>"},
	{"a listing in lines of an editor's", `<pre>a<br>b</pre>`, "<pre>a\nb</pre>"},
	{"a listing starting with an empty line", "<pre>\n\na</pre>", "<pre>\n\na</pre>"},
	{"a table", `<table><tr><th>a</th><th>b</th></tr><tr><td>c</td><td></td></tr></table>`,
		`<table><tbody><tr><th>a</th><th>b</th></tr><tr><td>c</td><td></td></tr></tbody></table>`},
	{"a table's cells over others", `<table><tr><td colspan="2" rowspan="1">a</td><td rowspan="900">b</td></tr></table>`,
		`<table><tbody><tr><td colspan="2">a</td><td>b</td></tr></tbody></table>`},
	{"a table's cell aligned", `<table><tr><td align="right">1</td><td><p>a</p><p>b</p></td></tr></table>`,
		`<table><tbody><tr><td class="align-right">1</td><td><p>a</p><p>b</p></td></tr></tbody></table>`},
	{"a table that says nothing", `<table><tr><td></td><td><br></td></tr></table>a`, `<p>a</p>`},
	{"what stands beside a table's cells", `<table>stray<tr><td>a</td><td>b</td></tr></table>`,
		`<p>stray</p><table><tbody><tr><td>a</td><td>b</td></tr></tbody></table>`},
	{"a table that only lays a page out", `<table><tr><td>a</td></tr><tr><td><p>b</p></td></tr></table>`, `<p>a</p><p>b</p>`},
	{"tables in a table", `<table><tr><td>a</td><td><table><tr><td>b</td><td>c</td></tr></table></td></tr></table>`,
		`<p>a</p><table><tbody><tr><td>b</td><td>c</td></tr></tbody></table>`},
	{"a table said to lay a page out", `<table role="presentation"><tr><td>a</td><td>b</td></tr></table>`, `<p>a<br>b</p>`},

	// Links.
	{"a link", `<a href="https://example.com/a?b=1&amp;c=2" onclick="x()" target="_blank">here</a>`,
		`<p><a href="https://example.com/a?b=1&amp;c=2">here</a></p>`},
	{"a mailbox and a telephone", `<a href="mailto:a@example.com">a</a> <a href="tel:+491234">b</a>`,
		`<p><a href="mailto:a@example.com">a</a> <a href="tel:+491234">b</a></p>`},
	{"a link in marks", `<a href="https://example.com/"><b>a</b> b</a>`,
		`<p><a href="https://example.com/"><strong>a</strong> b</a></p>`},
	{"a link underlined by its style", `<a href="https://example.com/" style="text-decoration:underline">a</a>`,
		`<p><a href="https://example.com/">a</a></p>`},

	// What must not come through.
	{"a script", `a<script>alert(1)</script>b`, `<p>ab</p>`},
	{"a link that runs", `<a href="javascript:alert(1)">a</a><a href=" JaVaScRiPt:alert(1)">b</a>` +
		`<a href="data:text/html,x">c</a><a href="vbscript:x">d</a><a href="java&#10;script:alert(1)">e</a>`, `<p>abcde</p>`},
	{"a path, which leads somewhere else everywhere", `<a href="/settings">a</a><a href="//example.com">b</a>`, `<p>ab</p>`},
	{"what an element runs", `<p onclick="x()" onmouseover=x()>a</p><img src=x onerror=alert(1)><svg onload=alert(1)><text>s</text></svg>`,
		`<p>a</p>`},
	{"what a page embeds", `<iframe src="https://example.com">f</iframe><object data="x">o</object>` +
		`<form action="https://example.com"><input name="a"><button>Send</button></form>`, `<p>Send</p>`},
	{"a style that fetches", `<p style="background:url(https://example.com/pixel)">a</p><style>p{color:red}</style>`, `<p>a</p>`},
	{"text that looks like markup", `&lt;script&gt;alert(1)&lt;/script&gt; &amp;amp;`,
		`<p>&lt;script&gt;alert(1)&lt;/script&gt; &amp;amp;</p>`},
	{"characters that are none", "a\x00b\u200Bc\uFEFFd\x07", `<p>abcd</p>`},
	{"bytes that are no characters", "a\xffb", "<p>a\uFFFDb</p>"},

	// Lines, which stand under each other without a space, and what sets them off.
	{"lines and an empty one", `<div>a</div><div><b>b</b></div><div><br></div><div>c</div>`,
		`<p>a<br><strong>b</strong></p><p>c</p>`},
	{"more than one empty line", `<div>a</div><div><br></div><div><br></div><div>b</div>`, `<p>a</p><p><br></p><p>b</p>`},
	{"text beside a line", `a<div>b</div>c<br><div>d</div>`, `<p>a<br>b<br>c<br>d</p>`},
	{"an empty line before what is no line", `<div>a</div><br><ul><li>b</li></ul><br><p>c</p>`,
		`<p>a</p><ul><li>b</li></ul><p>c</p>`},
	{"a line under a paragraph", `<p>a</p><div>b</div><div>c</div><p>d</p>`, `<p>a</p><p>b<br>c</p><p>d</p>`},
	{"lines aligned otherwise", `<div align="center">a</div><div align="center">b</div><div>c</div>`,
		`<p class="align-center">a<br>b</p><p>c</p>`},
	{"lines in a cell and an entry", `<table><tr><td><div>a</div><div>b</div></td><td>c</td></tr></table>` +
		`<ul><li><div>d</div><div>e</div></li></ul>`,
		`<table><tbody><tr><td>a<br>b</td><td>c</td></tr></tbody></table><ul><li>d<br>e</li></ul>`},
	{"paragraphs without a space between them", `<p style="margin:0">a</p><p style="margin: 0cm 0cm 0.0001pt 0cm">b</p>` +
		`<p style="margin-top:0px;margin-bottom:0px">c</p><p style="margin:0 0 12px">d</p><p style="margin-top:0">e</p>`,
		`<p>a<br>b<br>c</p><p>d</p><p>e</p>`},

	// What mail programs write.
	{"Outlook's address under a mail", `<p class="MsoNormal">Jo Doe<o:p></o:p></p><p class="MsoNormal">Example Ltd<o:p></o:p></p>` +
		`<p class="MsoNormal"><o:p>&nbsp;</o:p></p><p class="MsoNormal">1 Main Street<o:p></o:p></p>`,
		`<p>Jo Doe<br>Example Ltd</p><p>1 Main Street</p>`},
	{"Outlook's", `<html xmlns:o="urn:schemas-microsoft-com:office:office"><head><meta charset="utf-8"><title>T</title>` +
		`<style><!-- p.MsoNormal {margin:0cm;} --></style><!--[if gte mso 9]><xml>x</xml><![endif]--></head>` +
		`<body lang="DE"><div class="WordSection1"><p class="MsoNormal"><span style="font-size:11.0pt;color:#1F497D">` +
		"Guten\nTag,<o:p></o:p></span></p><p class=\"MsoNormal\"><o:p>&nbsp;</o:p></p>" +
		`<p class="MsoNormal"><b>der Drucker</b> steht.<o:p></o:p></p></div></body></html>`,
		`<p>Guten Tag,</p><p><strong>der Drucker</strong> steht.</p>`},
	{"Gmail's", `<div dir="ltr">Hi,<div><br></div><div>it <b>works</b>.</div></div><br><div class="gmail_quote">` +
		`<div dir="ltr" class="gmail_attr">On Mon, Jo wrote:<br></div><blockquote class="gmail_quote" ` +
		`style="margin:0px 0px 0px 0.8ex;border-left:1px solid rgb(204,204,204)"><div>Does it?</div></blockquote></div>`,
		`<p>Hi,</p><p>it <strong>works</strong>.</p><p>On Mon, Jo wrote:</p><blockquote><p>Does it?</p></blockquote>`},
	{"Google Docs'", `<meta charset="utf-8"><b style="font-weight:normal;" id="docs-internal-guid-1"><p dir="ltr">` +
		`<span style="font-weight:700;">bold</span><span style="font-weight:400;"> not</span></p></b>`,
		`<p><strong>bold</strong> not</p>`},
}

// TestATextIsKeptAsWhatItSays reads every one of written, and what is kept once
// more: a text saved again without a change has to be the text that was there.
func TestATextIsKeptAsWhatItSays(t *testing.T) {
	for _, tc := range written {
		t.Run(tc.name, func(t *testing.T) {
			kept := read(t, tc.markup).Markup()
			if kept != tc.kept {
				t.Fatalf("read %q\nkept %q\nwant %q", tc.markup, kept, tc.kept)
			}

			if again := read(t, kept).Markup(); again != kept {
				t.Errorf("saved again without a change it becomes\n%q\nand was\n%q", again, kept)
			}
		})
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
		{"a rule", `a<hr>b`, "a\n\n----------\n\nb"},
		{"a table", `<table><tr><th>a</th><th>b</th></tr><tr><td>c<br>d</td><td></td></tr></table>`, "a | b\nc d |"},
		{"a link", `<p>See <a href="https://example.com/a">the <b>guide</b></a>.</p>`, "See the guide <https://example.com/a>."},
		{"a link that says where it leads", `<a href="https://www.example.com/">example.com</a> <a href="mailto:a@example.com">a@example.com</a>`,
			"example.com a@example.com"},
		{"two links beside each other", `<a href="https://example.com/1">a</a><a href="https://example.com/2">b</a>`,
			"a <https://example.com/1>b <https://example.com/2>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if text := read(t, tc.markup).Text(); text != tc.text {
				t.Errorf("read %q\nsays %q\nwant %q", tc.markup, text, tc.text)
			}
		})
	}
}

// TestATextWithoutFormattingIsPlain holds which texts need no markup beside them.
func TestATextWithoutFormattingIsPlain(t *testing.T) {
	for _, plain := range []string{``, `a`, `<p>a</p><p><br></p><p>b<br>c</p>`, `<div>a</div>`, `<span style="color:#010203">a</span>`} {
		if !read(t, plain).Plain() {
			t.Errorf("%q is held to be formatted", plain)
		}
	}

	for _, formatted := range []string{
		`<b>a</b>`, `<h2>a</h2>`, `<ul><li>a</li></ul>`, `<p align="center">a</p>`, `a<hr>`, `<pre>a</pre>`,
		`<a href="https://example.com/">a</a>`, `<blockquote>a</blockquote>`, `<font color="#b42318">a</font>`,
	} {
		if read(t, formatted).Plain() {
			t.Errorf("%q is held to be plain", formatted)
		}
	}
}

// TestATextOfNothingIsEmpty holds what nobody wrote anything into.
func TestATextOfNothingIsEmpty(t *testing.T) {
	for _, nothing := range []string{``, ` `, `<p></p>`, `<p><br></p>`, `<div><b>&nbsp;</b></div>`, `<ul><li></li></ul>`, `<script>a</script>`} {
		if document := read(t, nothing); !document.Empty() || document.Markup() != "" || document.Text() != "" {
			t.Errorf("%q is kept as %q", nothing, document.Markup())
		}
	}

	if read(t, `<hr>`).Empty() {
		t.Error("a rule is held to be nothing")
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
	}
}

// TestTextsAreJoinedOneAfterAnother holds a text put together of several to say
// each of them, and none of them to be changed by it.
func TestTextsAreJoinedOneAfterAnother(t *testing.T) {
	first, second := FromText("You are covering."), read(t, `<ul><li>a</li></ul>`)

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
		{"escaped in a link", `<a href="https://desk.example.com/?q=%3CQBD_TICKET_Address%3E&x=%3CQBD_NO_Such%3E">a</a>`,
			`<p><a href="https://desk.example.com/?q=a%20b%26c%2Fd%40example.com&amp;x=%3CQBD_NO_Such%3E">a</a></p>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := read(t, tc.markup)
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

// TestAMailSaysEveryLookOnItsElement holds a mail to what a mail program can
// show: no class it has no stylesheet for, no mark element Outlook does not
// know, and nothing fetched from anywhere.
func TestAMailSaysEveryLookOnItsElement(t *testing.T) {
	page := read(t, `<h1>a</h1><p align="center"><span class="tone-red">b</span><mark>c</mark></p>`+
		`<table><tr><th>d</th><td align="right">e</td></tr></table><ul><li>f</li></ul><blockquote>g</blockquote>`+
		`<pre>h</pre><hr><p><code>i</code> <a href="https://example.com/">j</a></p>`).Mail()

	for _, want := range []string{
		`<!DOCTYPE html>`, `charset=utf-8`,
		`<p style="margin:0 0 12px;text-align:center"><span style="color:#b42318">b</span>` +
			`<span style="background-color:#fdf0a8;color:#1d2939">c</span></p>`,
		`<td style="padding:4px 8px;border:1px solid #d0d5dd;text-align:left;vertical-align:top;text-align:right">e</td>`,
		`<a href="https://example.com/">j</a>`, `<li>f</li>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the mail does not say %q:\n%s", want, page)
		}
	}

	for _, element := range regexp.MustCompile(`<(h1|p|table|th|td|ul|blockquote|pre|hr|code)\b[^>]*>`).FindAllString(page, -1) {
		if !strings.Contains(element, ` style="`) {
			t.Errorf("%s says nothing about how it looks", element)
		}
	}

	for _, never := range []string{"class=", "<mark", "url(", "<script", "<link", "<img"} {
		if strings.Contains(page, never) {
			t.Errorf("the mail carries %q:\n%s", never, page)
		}
	}
}

// TestATextNestedTooDeeplyIsReadFlatter reads a correspondence quoted more often
// than it is shown, whose words are all kept, and refuses markup nobody wrote.
func TestATextNestedTooDeeplyIsReadFlatter(t *testing.T) {
	const turns = 40

	document := read(t, strings.Repeat(`<blockquote><p>said</p>`, turns)+strings.Repeat(`</blockquote>`, turns))

	if said := strings.Count(document.Text(), "said"); said != turns {
		t.Errorf("%d of %d turns are kept", said, turns)
	}

	if deep := strings.Count(document.Markup(), "<blockquote>"); deep != maxDepth {
		t.Errorf("the quotes are kept %d deep, want %d", deep, maxDepth)
	}

	if again := read(t, document.Markup()).Markup(); again != document.Markup() {
		t.Error("saved again without a change it is another text")
	}

	if _, err := Parse(strings.Repeat(`<div>`, 5000)); err == nil {
		t.Error("markup five thousand elements deep was read")
	}
}

// TestALongTextIsReadAsFastAsItIsLong reads three hundred kilobytes of what a mail
// is made of. Each takes a few hundredths of a second, and took over twenty
// while a run was put together as a string, copied whole for every piece added
// to it - which is what somebody writing a mail could have held the server with.
func TestALongTextIsReadAsFastAsItIsLong(t *testing.T) {
	const patience = 5 * time.Second

	for _, piece := range []string{
		`a<br>`, `a<b></b>`, `a <i> </i>`, `<p>a</p>`, `<li>a`, `<span style="color:red;;;">a</span>`,
		`<table><tr><td>a<td>b</table>`,
	} {
		started := time.Now()

		document := read(t, strings.Repeat(piece, 300_000/len(piece)))
		_, _ = document.Markup(), document.Text()

		if took := time.Since(started); took > patience {
			t.Errorf("three hundred kilobytes of %s took %v", piece, took)
		}
	}
}

// FuzzWhatIsKeptIsKept reads whatever comes and holds what is kept to be nothing
// but this package's own markup, the same when it is read again, and to be
// written in every way there is, its words filled with nothing included.
func FuzzWhatIsKeptIsKept(f *testing.F) {
	for _, tc := range written {
		f.Add(tc.markup)
	}

	tags := regexp.MustCompile(`<[^>]*>`)
	known := regexp.MustCompile(`^(?:</?(?:p|h[1-6]|pre|ul|ol|li|blockquote|table|tbody|tr|td|th|a|strong|em|u|s|sub|sup|code|span|mark)>` +
		`|<(?:br|hr)>|<(?:p|h[1-6]|td|th)(?: class="align-(?:center|right|justify)")?(?: colspan="\d+")?(?: rowspan="\d+")?>` +
		`|<(?:span|mark) class="tone-[a-z]+">|<a href="(?:https?://|mailto:|tel:)[^"<>]+">)$`)

	f.Fuzz(func(t *testing.T, markup string) {
		document, err := Parse(markup)
		if err != nil {
			return
		}

		kept := document.Markup()

		for _, tag := range tags.FindAllString(kept, -1) {
			if !known.MatchString(tag) {
				t.Fatalf("%q is kept with %q", markup, tag)
			}
		}

		again, err := Parse(kept)
		if err != nil {
			t.Fatalf("%q is kept as %q, which cannot be read: %v", markup, kept, err)
		}

		if twice := again.Markup(); twice != kept {
			t.Fatalf("%q is kept as\n%q and then as\n%q", markup, kept, twice)
		}

		if strings.ContainsAny(document.Text(), "\x00\u200B") {
			t.Fatalf("%q says %q", markup, document.Text())
		}

		for _, said := range []string{"", "\n", "a\nb"} {
			filled := document.Fill(func(string) string { return said })
			if _, err := Parse(filled.Markup() + filled.Mail() + filled.Text()); err != nil {
				t.Fatalf("%q filled with %q cannot be read: %v", markup, said, err)
			}
		}
	})
}
