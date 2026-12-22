package richtext

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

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
	{"a table that sets one thing a row apart", `<table border="0" cellpadding="0" cellspacing="0"><tr><td width="48"></td><td><p>a</p></td>` +
		`<td></td></tr><tr><td></td><td>b</td><td>&nbsp;</td></tr></table>`, `<p>a</p><p>b</p>`},
	{"a table of two things a row, set close", `<table cellspacing="0"><tr><td></td><td>a</td><td><p>1</p></td></tr><tr><td>b</td><td></td><td></td></tr></table>`,
		`<table><tbody><tr><td></td><td>a</td><td>1</td></tr><tr><td>b</td><td></td><td></td></tr></tbody></table>`},
	{"a table to be filled in", `<table><tr><td>Name</td><td></td></tr></table><table border="1" cellspacing="0" cellpadding="0"><tr><td>Room</td><td></td></tr></table>`,
		`<table><tbody><tr><td>Name</td><td></td></tr></tbody></table><table><tbody><tr><td>Room</td><td></td></tr></tbody></table>`},
	{"a table said to lay a page out", `<table role="presentation"><tr><td>a</td><td>b</td></tr></table>`, `<p>a<br>b</p>`},

	// Links.
	{"a link", `<a href="https://example.com/a?b=1&amp;c=2" onclick="x()" target="_blank">here</a>`,
		`<p><a href="https://example.com/a?b=1&amp;c=2">here</a></p>`},
	{"a mailbox and a telephone", `<a href="mailto:a@example.com">a</a> <a href="tel:+491234">b</a>`,
		`<p><a href="mailto:a@example.com">a</a> <a href="tel:+491234">b</a></p>`},
	{"an address with spaces round it", `<a href="mailto: a@example.com #">a</a> <a href="https://example.com/?a #">b</a> <a href="tel: #">c</a>`,
		`<p><a href="mailto:a@example.com">a</a> <a href="https://example.com/?a">b</a> c</p>`},
	{"an address too long to be one", `<a href="https://example.com/` + strings.Repeat("a", 2000) + `">a</a>` +
		`<a href="https://example.com/#` + strings.Repeat("^", 900) + `">b</a>`, `<p>ab</p>`},
	{"a link in marks", `<a href="https://example.com/"><b>a</b> b</a>`,
		`<p><a href="https://example.com/"><strong>a</strong> b</a></p>`},
	{"a link underlined, as every one is", `<a href="https://example.com/" style="text-decoration:underline">a</a> ` +
		`<u>b<a href="https://example.com/">c</a>d</u>`,
		`<p><a href="https://example.com/">a</a> <u>b</u><a href="https://example.com/">c</a><u>d</u></p>`},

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

	// What nobody closed, or in the wrong order, as a browser shows it.
	{"formatting left open", `<p><b>a</p><p>b</p><p>c</b>d</p>`,
		`<p><strong>a</strong></p><p><strong>b</strong></p><p><strong>c</strong>d</p>`},
	{"formatting left open in a cell", `<table><tr><td><b>a</td><td>b</td></tr></table>c`,
		`<table><tbody><tr><td><strong>a</strong></td><td>b</td></tr></tbody></table><p>c</p>`},
	{"formatting between a table's cells", `<table><b><tr><td>a</td><td>b</td></tr>c</table>d`,
		`<p><strong>c</strong></p><table><tbody><tr><td>a</td><td>b</td></tr></tbody></table><p><strong>d</strong></p>`},
	{"formatting left open in formatting", `<p><font color="#b42318"><font color="#175cd3">a</p><p>b</font>c`,
		`<p><span class="tone-blue">a</span></p><p><span class="tone-blue">b</span><span class="tone-red">c</span></p>`},
	{"the same formatting left open again and again", `<p><b>a<b>b<b>c<b>d<b>e</p><p>f</b>g</b></b></b>h</b>i`,
		`<p><strong>abcde</strong></p><p><strong>fgh</strong>i</p>`},
	{"the same formatting where it was taken away", `<b><b><b><span style="font-weight:normal">a<b>b</b>c</span></b></b></b>`,
		`<p>a<strong>b</strong>c</p>`},
	{"what stands in the last of the same formatting", `<b>a<b>b<sub>c</b>d</b>e`,
		`<p><strong>ab<sub>c</sub>d</strong>e</p>`},
	{"formatting around a table", `<i>a<table><tr><td>b</td><td>c</td></tr></table>d</i>`,
		`<p><em>a</em></p><table><tbody><tr><td><em>b</em></td><td><em>c</em></td></tr></tbody></table><p><em>d</em></p>`},
	{"what stands in formatting that ends", `<b><span class="tone-red">a<i>b</b>c</span>d</i>`,
		`<p><strong><span class="tone-red">a</span><em><span class="tone-red">b</span></em></strong><em>cd</em></p>`},
	{"a font set for every line", strings.Repeat(`<font size="2">a<br>`, 40) + `<b>b</b>`,
		`<p>` + strings.Repeat(`a<br>`, 40) + `<strong>b</strong></p>`},
	{"the same formatting again inside itself", `<font color="#b42318">a` + strings.Repeat(`<font size="2">`, 6) + `b` +
		strings.Repeat(`</font>`, 6) + `c</font>d`, `<p><span class="tone-red">abc</span>d</p>`},
	{"a link in a link", `<a href="https://example.com/1">a<a href="https://example.com/2">b</a>c</a>`,
		`<p><a href="https://example.com/1">a</a><a href="https://example.com/2">b</a>c</p>`},
	{"a paragraph, and what it says about its text", `<p align="center" style="font-weight:bold">a<p>b`,
		`<p class="align-center"><strong>a</strong></p><p>b</p>`},
	{"paragraphs and entries", `<p>a<p>b<ul><li>c<li>d<ul><li>e</ul></ul>`,
		`<p>a</p><p>b</p><ul><li>c</li><li>d<ul><li>e</li></ul></li></ul>`},
	{"headings", `<h1>a<h2>b</h1>c`, `<h1>a</h1><h2>b</h2><p>c</p>`},
	{"an end of an entry in none", `<ul><li>a<ul></li><li>b</li></ul></li><li>c</li></ul>`,
		`<ul><li>a<ul><li>b</li></ul></li><li>c</li></ul>`},
	{"terms and what they mean", `<dl><dt>a<dd style="font-weight:bold">b<dt>c<dd>d</dl>`,
		`<p>a<br><strong>b<br></strong>c<br>d</p>`},
	{"cells and rows", `<table><tr><td>a<td>b<tr><td>c<td>d</table>e`,
		`<table><tbody><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></tbody></table><p>e</p>`},
	{"cells in no row", `<table><td>a<td>b</table>`, `<table><tbody><tr><td>a</td><td>b</td></tr></tbody></table>`},
	{"cells in no table", `<tr><td>a</td><td>b</td></tr>`, `<p>a<br>b</p>`},
	{"a table straight in another", `<table><tr><td>a<td>b</tr><table><tr><td>c<td>d</table>`,
		`<table><tbody><tr><td>a</td><td>b</td></tr></tbody></table><table><tbody><tr><td>c</td><td>d</td></tr></tbody></table>`},
	{"an end that reaches out of a cell", `<div align="center"><table><tr><td>a</div></td><td>b</td></tr></table>c</div>`,
		`<table><tbody><tr><td>a</td><td>b</td></tr></tbody></table><p class="align-center">c</p>`},
	{"an end nobody started", `a</p>b</div>c</b>d</td>e`, `<p>a<br>bcde</p>`},
	{"a table's title", `a<table><caption>b</caption><tr><td>c</td><td>d</td></tr></table>`,
		`<p>a<br>b</p><table><tbody><tr><td>c</td><td>d</td></tr></tbody></table>`},
	{"what stands loose in a list", `<ul>a<b>b</b><li>c</li>d</ul>`,
		`<ul><li>a<strong>b</strong></li><li>c</li><li>d</li></ul>`},
	{"lines in a listing", "<pre>\n<div>a</div><div>  b</div>c</pre>", "<pre>a\n  b\nc</pre>"},

	// What a page does not show.
	{"what is hidden", `a<span style="display: none !important">b</span><div hidden>c<b>d</b></div>e<p style="DISPLAY:NONE">f</p>g`,
		`<p>aeg</p>`},
	{"what stands for what cannot be embedded", `<p>a<object data="x"><p>b</p>c</object>d</p>`, `<p>ad</p>`},
	{"drawings", `a<svg/>b<svg><title>c</title><path d="M0"/><text>d</text></svg>e`, `<p>abe</p>`},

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
	{"Outlook's text without formatting, every line a listing", `<pre>a<o:p></o:p></pre><pre><span lang="EN-US">  b</span></pre><pre><o:p>&nbsp;</o:p></pre>` +
		`<pre>c</pre><pre>&nbsp;</pre><p>d</p><pre>e</pre><pre><br></pre>`, "<pre>a\n  b\n\nc</pre><p>d</p><pre>e</pre>"},
	{"listings with an empty line between them", `<pre>a</pre><br><pre>b</pre><div><br></div><div>c</div>`, "<pre>a\n\nb</pre><p>c</p>"},
	{"listings with something between them", `<pre>a</pre><p><br></p><pre>b</pre>`, `<pre>a</pre><p><br></p><pre>b</pre>`},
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
			kept := Parse(tc.markup).Markup()
			if kept != tc.kept {
				t.Fatalf("read %q\nkept %q\nwant %q", tc.markup, kept, tc.kept)
			}

			if again := Parse(kept).Markup(); again != kept {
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
		{"a listing that starts further in", "<pre>\n\n  a \nb</pre>", "  a\nb"},
		{"a space at the end of a line", `<p>a&nbsp;<br>b<b>&nbsp;</b></p><ul><li>c&nbsp;</li></ul>`, "a\nb\n\n- c"},
		{"a rule", `a<hr>b`, "a\n\n----------\n\nb"},
		{"a table", `<table><tr><th>a</th><th>b</th></tr><tr><td>c<br>d</td><td></td></tr></table>`, "a | b\nc d |"},
		{"a link", `<p>See <a href="https://example.com/a">the <b>guide</b></a>.</p>`, "See the guide <https://example.com/a>."},
		{"a link that says where it leads", `<a href="https://www.example.com/">example.com</a> <a href="mailto:a@example.com">a@example.com</a>`,
			"example.com a@example.com"},
		{"two links beside each other", `<a href="https://example.com/1">a</a><a href="https://example.com/2">b</a>`,
			"a <https://example.com/1>b <https://example.com/2>"},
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
	} {
		if Parse(formatted).Plain() {
			t.Errorf("%q is held to be plain", formatted)
		}
	}
}

// TestATextOfNothingIsEmpty holds what nobody wrote anything into.
func TestATextOfNothingIsEmpty(t *testing.T) {
	for _, nothing := range []string{``, ` `, `<p></p>`, `<p><br></p>`, `<div><b>&nbsp;</b></div>`, `<ul><li></li></ul>`, `<script>a</script>`} {
		if document := Parse(nothing); !document.Empty() || document.Markup() != "" || document.Text() != "" {
			t.Errorf("%q is kept as %q", nothing, document.Markup())
		}
	}

	if Parse(`<hr>`).Empty() {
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

// TestAMailSaysEveryLookOnItsElement holds a mail to what a mail program can
// show: no class it has no stylesheet for, no mark element Outlook does not
// know, and nothing fetched from anywhere.
func TestAMailSaysEveryLookOnItsElement(t *testing.T) {
	page := Parse(`<h1>a</h1><p align="center"><span class="tone-red">b</span><mark>c</mark></p>` +
		`<table><tr><th>d</th><td align="right">e</td></tr></table><ul><li>f</li></ul><blockquote>g</blockquote>` +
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
		`<table><tr><td>a<td>b</table>`, `<q></b>`,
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
	for _, tc := range written {
		f.Add(tc.markup)
	}

	tags := regexp.MustCompile(`<[^>]*>`)
	known := regexp.MustCompile(`^(?:</?(?:p|h[1-6]|pre|ul|ol|li|blockquote|table|tbody|tr|td|th|a|strong|em|u|s|sub|sup|code|span|mark)>` +
		`|<(?:br|hr)>|<(?:p|h[1-6]|td|th)(?: class="align-(?:center|right|justify)")?(?: colspan="\d+")?(?: rowspan="\d+")?>` +
		`|<(?:span|mark) class="tone-[a-z]+">|<a href="(?:https?://|mailto:|tel:)[^"<>]+">)$`)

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

		if strings.ContainsAny(document.Text(), "\x00\u200B") {
			t.Fatalf("%q says %q", markup, document.Text())
		}

		for _, said := range []string{"", "\n", "a\nb"} {
			filled := document.Fill(func(string) string { return said })
			_, _, _ = filled.Markup(), filled.Mail(), filled.Text()
		}
	})
}
