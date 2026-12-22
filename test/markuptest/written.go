package markuptest

import "strings"

// Written are texts as somebody hands them over, and how each is kept.
var Written = []struct {
	Name, Markup, Kept string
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
	{"a heading and a table's as a browser copies them", `<h2 style="font-size: 1.5em; font-weight: 700;">a <b>b</b></h2>` +
		`<table><tr><th style="font-weight: bold">c</th><th>d</th></tr></table>`,
		`<h2>a <strong>b</strong></h2><table><tbody><tr><th>c</th><th>d</th></tr></tbody></table>`},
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
	{"an empty quote between two lines", `a <blockquote></blockquote>b`, `<p>a<br>b</p>`},
	{"a space alone in a mark at the end of a line", `<div>a<b> </b></div><div><i>b</i></div>`, `<p>a<br><em>b</em></p>`},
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
		`<p><strong>abcde</strong></p><p><strong>fg</strong>hi</p>`},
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
	{"what is hidden between what stands loose in a list", `<ul>a<li hidden>b</li>c</ul>`, `<ul><li>ac</li></ul>`},
	{"a table set close whose second thing is hidden", `<table cellspacing="0"><tr><td>a</td><td><span hidden>b</span></td></tr></table>`, `<p>a</p>`},
	{"a cell and a row that are hidden", `<table><tr><td>a</td><td style="display:none">b</td><td>c</td></tr><tr hidden><td>d</td><td>e</td></tr></table>` +
		`<table><tr><td>f</td><td hidden>g</td></tr></table>`,
		`<table><tbody><tr><td>a</td><td>c</td></tr></tbody></table><p>f</p>`},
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
