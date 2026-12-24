package richtext

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Markup is the text as the page keeps and shows it: nothing but the elements
// and class names this package writes, whatever it was read from.
func (d Document) Markup() string {
	return d.written(false)
}

// Mail is the text as a page of its own for a mail program, which knows neither
// the page's stylesheet nor its themes: every look is said on the element it is
// the look of.
func (d Document) Mail() string {
	return fmt.Sprintf(mailPage, d.written(true))
}

func (d Document) written(mail bool) string {
	out := &writer{mail: mail}

	for _, each := range d.blocks {
		out.block(each)
	}

	return out.String()
}

// writer writes blocks as markup, for the page or for a mail.
type writer struct {
	strings.Builder

	mail bool
}

func (w *writer) block(b *block) {
	switch b.kind {
	case rule:
		w.WriteString(w.opening("hr", "", ""))
	case listing:
		w.WriteString(w.opening("pre", "", ""))
		// The first line break of a pre is no part of what it says to a browser.
		if b.runs[0].text[0] == '\n' {
			w.WriteString("\n")
		}

		w.WriteString(inText.Replace(string(b.runs[0].text)))
		w.WriteString("</pre>")
	case item, cell, headCell:
		w.held(b)
	case table:
		w.WriteString(w.opening("table", "", "") + "<tbody>")
		w.blocks(b.blocks)
		w.WriteString("</tbody></table>")
	case caption:
		opening, closing := w.opening(string(caption), b.align, ""), string(caption)

		// Many a mail program knows no such element, and would run the words into the
		// next ones.
		if w.mail {
			opening, closing = "<p"+strings.TrimPrefix(opening, "<"+closing), "p"
		}

		w.WriteString(opening)
		w.runs(b.runs)
		w.WriteString("</" + closing + ">")
	case bullets, numbers, quote, row:
		w.WriteString(w.opening(string(b.kind), "", ""))
		w.blocks(b.blocks)
		w.WriteString("</" + string(b.kind) + ">")
	default:
		w.WriteString(w.opening(string(b.kind), b.align, ""))
		w.runs(b.runs)
		w.WriteString("</" + string(b.kind) + ">")
	}
}

func (w *writer) blocks(blocks []*block) {
	for _, each := range blocks {
		w.block(each)
	}
}

// held writes a list's entry or a table's cell. The paragraph that is all it
// says - but for the lists under it - is written into it rather than as a
// paragraph of its own, as an editor writes one line.
func (w *writer) held(b *block) {
	inside := len(b.blocks) > 0 && b.blocks[0].kind == paragraph
	for i, each := range b.blocks {
		inside = inside && (i == 0 || each.kind == bullets || each.kind == numbers)
	}

	align, more := "", ""
	if inside && b.kind != item {
		align = b.blocks[0].align
	}

	if inside && b.kind == item && b.blocks[0].align != "" {
		inside = false
	}

	if b.columns > 0 {
		more += ` colspan="` + strconv.Itoa(b.columns) + `"`
	}

	if b.rows > 0 {
		more += ` rowspan="` + strconv.Itoa(b.rows) + `"`
	}

	w.WriteString(w.opening(string(b.kind), align, more))

	rest := b.blocks

	if inside {
		w.runs(rest[0].runs)

		rest = rest[1:]
	}

	w.blocks(rest)
	w.WriteString("</" + string(b.kind) + ">")
}

// runs writes what a paragraph says, its marks opened and closed only where they
// change; an empty one as the line it is.
func (w *writer) runs(runs []run) {
	if len(runs) == 0 {
		w.WriteString("<br>")

		return
	}

	var open []tag

	for _, said := range runs {
		wanted := w.tags(said.marks)

		same := 0
		for same < len(open) && same < len(wanted) && open[same] == wanted[same] {
			same++
		}

		w.close(open[same:])

		for _, each := range wanted[same:] {
			w.WriteString(each.opening)
		}

		open = wanted

		if said.picture.id != "" {
			w.picture(said.picture)
		} else {
			w.WriteString(strings.ReplaceAll(inText.Replace(string(said.text)), "\n", "<br>"))
		}
	}

	// A line break at the end is written twice: one alone is the end of the
	// paragraph to a browser, and to Parse.
	if last := runs[len(runs)-1].text; last[len(last)-1] == '\n' {
		w.WriteString("<br>")
	}

	w.close(open)
}

// picture writes a picture by the id of its file, a mail's as wide as it is asked to
// be and no wider than the mail is shown.
func (w *writer) picture(p picture) {
	w.WriteString(`<img src="cid:` + inAttribute.Replace(strings.ReplaceAll(p.id, "%", "%25")) + `" alt="` + inAttribute.Replace(p.alt) + `"`)

	if p.width > 0 {
		w.WriteString(` width="` + strconv.Itoa(p.width) + `"`)
	}

	switch {
	case w.mail:
		if p.beside != "" {
			w.WriteString(` align="` + p.beside + `"`)
		}

		w.WriteString(` style="` + mailLook["img"] + mailLook["img "+p.beside] + `"`)
	case p.beside != "":
		w.WriteString(` class="align-` + p.beside + `"`)
	}

	w.WriteString(">")
}

func (w *writer) close(open []tag) {
	for i := len(open) - 1; i >= 0; i-- {
		w.WriteString("</" + open[i].element + ">")
	}
}

// tag is an element a run stands in.
type tag struct {
	element string
	opening string
}

// tags are the elements marks are written as, the outermost first and always in
// the same order, so that text is the same markup however it came to its marks.
func (w *writer) tags(under marks) []tag {
	var out []tag

	add := func(is bool, element, more string) {
		if is {
			out = append(out, tag{element: element, opening: w.opening(element, "", more)})
		}
	}

	add(under.link != "", "a", ` href="`+inAttribute.Replace(under.link)+`"`)
	add(under.strong, "strong", "")
	add(under.emphasis, "em", "")
	add(under.underline, "u", "")
	add(under.strike, "s", "")
	add(under.script != "", under.script, "")
	add(under.code, "code", "")

	if w.mail {
		add(under.tone != "", "span", ` style="color:`+valueOf(tones, under.tone)+`"`)
		add(under.highlight != "", "span",
			` style="background-color:`+valueOf(highlights, under.highlight)+`;color:#1d2939"`)

		return out
	}

	add(under.tone != "", "span", ` class="`+tonePrefix+under.tone+`"`)
	add(under.highlight != "", "mark", ` class="`+tonePrefix+under.highlight+`"`)

	return out
}

// opening is an element's opening tag, with its look and more of its attributes.
func (w *writer) opening(element, align, more string) string {
	if !w.mail {
		if align != "" {
			more = ` class="align-` + align + `"` + more
		}

		return "<" + element + more + ">"
	}

	look := mailLook[element]
	if align != "" {
		look = strings.TrimPrefix(look+";text-align:"+align, ";")
	}

	if look != "" {
		more = ` style="` + look + `"` + more
	}

	return "<" + element + more + ">"
}

// inText and inAttribute escape what markup would otherwise read as its own.
var (
	inText      = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	inAttribute = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
)

// escapedTag is a placeholder in a link's address, its brackets escaped as every
// browser escapes them there.
var escapedTag = regexp.MustCompile(`(?i)%3C([A-Z0-9_]+)%3E`)

// filledAddress is a link's address with fill applied to the placeholders in it,
// what they are filled with escaped so that it stays one part of the address.
func filledAddress(address string, fill func(text string) string) string {
	return escapedTag.ReplaceAllStringFunc(address, func(found string) string {
		placeholder := "<" + escapedTag.FindStringSubmatch(found)[1] + ">"

		said := fill(placeholder)
		if said == placeholder {
			return found
		}

		return strings.ReplaceAll(url.QueryEscape(said), "+", "%20")
	})
}
