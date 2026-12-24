package richtext

import (
	"cmp"
	"fmt"
	"iter"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// swatch is a colour a text can be given: the name it is kept under, and the
// value a mail program is told, which knows no themes.
type swatch struct {
	name  string
	value string
}

// tones are the colours a word can have. Each is read on white as easily as a
// small print has to be, four and a half to one, and the page's themes have one
// of their own under the same name.
var tones = []swatch{
	{"red", "#b42318"}, {"orange", "#b54708"}, {"green", "#067647"},
	{"blue", "#175cd3"}, {"violet", "#6941c6"}, {"grey", "#475467"},
}

// highlights are the colours there can be behind a word, the first where a mark
// names none.
var highlights = []swatch{
	{"yellow", "#fdf0a8"}, {"green", "#c8f0d5"}, {"blue", "#cfe2ff"}, {"red", "#fbd8d3"},
}

// tonePrefix is what the class naming a tone or a highlight starts with.
const tonePrefix = "tone-"

// look is what an element changes about the marks around it: what it adds, a
// colour none where it names none, and what its style takes away.
type look struct {
	marks

	light, upright bool
}

// lookOf is the look of the element a tag opens.
func lookOf(tag html.Token) look {
	var made look

	switch tag.DataAtom {
	case atom.B, atom.Strong:
		made.strong = true
	case atom.I, atom.Em, atom.Cite, atom.Dfn, atom.Var:
		made.emphasis = true
	case atom.U, atom.Ins:
		made.underline = true
	case atom.S, atom.Strike, atom.Del:
		made.strike = true
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		made.code = true
	case atom.Sub, atom.Sup:
		made.script = tag.Data
	case atom.Mark:
		made.highlight = named(attribute(tag.Attr, "class"), highlights, highlights[0].name)
	case atom.Span:
		made.tone = named(attribute(tag.Attr, "class"), tones, "")
	case atom.Font:
		made.tone = nameOf(tones, attribute(tag.Attr, "color"), "")
	case atom.A:
		made.link = addressOf(attribute(tag.Attr, "href"))
	}

	made = made.styled(attribute(tag.Attr, "style"))

	// A heading is heavy by itself, a table's as well, and a browser says so on
	// one it copies.
	if headings[tag.DataAtom] || tag.DataAtom == atom.Th {
		made.strong, made.light = false, false
	}

	return made
}

// styled is a look with what a style says, which is how one browser's editor
// writes what another's writes as an element.
func (l look) styled(style string) look {
	for property, value := range declarations(style) {
		switch property {
		case "font-weight":
			weight, err := strconv.Atoi(value)
			if err == nil || value == "bold" || value == "normal" {
				l.strong = value == "bold" || weight >= 600
				l.light = !l.strong
			}
		case "font-style":
			if value == "italic" || value == "normal" {
				l.emphasis = value == "italic"
				l.upright = !l.emphasis
			}
		case "text-decoration", "text-decoration-line":
			l.underline = l.underline || strings.Contains(value, "underline")
			l.strike = l.strike || strings.Contains(value, "line-through")
		case "color":
			l.tone = nameOf(tones, value, l.tone)
		case "background-color":
			l.highlight = nameOf(highlights, value, l.highlight)
		}
	}

	return l
}

// with are the marks of what an element of a look holds, and the same ones where
// it changes nothing about them.
func (m *marks) with(look look) *marks {
	made := *m

	made.strong = look.strong || m.strong && !look.light
	made.emphasis = look.emphasis || m.emphasis && !look.upright
	made.strike = look.strike || m.strike
	made.code = look.code || m.code
	made.link = cmp.Or(look.link, m.link)
	made.script = cmp.Or(look.script, m.script)
	made.tone = cmp.Or(look.tone, m.tone)
	made.highlight = cmp.Or(look.highlight, m.highlight)

	// A link is underlined anyway, and a mail program says so on many of them.
	made.underline = (look.underline || m.underline) && made.link == ""

	if made == *m {
		return m
	}

	return &made
}

// declarations are what a style says, each property by its value, both in small
// letters.
func declarations(style string) iter.Seq2[string, string] {
	return func(yield func(property, value string) bool) {
		for declaration := range strings.SplitSeq(style, ";") {
			property, value, _ := strings.Cut(strings.ToLower(declaration), ":")

			if !yield(strings.TrimSpace(property), strings.TrimSpace(value)) {
				return
			}
		}
	}
}

// hidden says whether a page shows nothing of the element a tag opens, as of the
// line many a newsletter carries for the list of mails alone.
func hidden(tag html.Token) bool {
	for _, each := range tag.Attr {
		if each.Key == "hidden" {
			return true
		}
	}

	for property, value := range declarations(attribute(tag.Attr, "style")) {
		if property == "display" && strings.HasPrefix(value, "none") {
			return true
		}
	}

	return false
}

// named is the colour a class names, or otherwise where it names none of
// swatches.
func named(classes string, swatches []swatch, otherwise string) string {
	for class := range strings.FieldsSeq(classes) {
		for _, each := range swatches {
			if class == tonePrefix+each.name {
				return each.name
			}
		}
	}

	return otherwise
}

// nameOf is the name of the colour with a value, or otherwise where it is none of
// swatches. A colour somebody else chose is not kept: it was chosen for their
// page, and on a dark one it may not be readable.
func nameOf(swatches []swatch, value, otherwise string) string {
	value = strings.ToLower(strings.TrimSpace(value))

	var red, green, blue uint8
	if _, err := fmt.Sscanf(strings.ReplaceAll(value, " ", ""), "rgb(%d,%d,%d)", &red, &green, &blue); err == nil {
		value = fmt.Sprintf("#%02x%02x%02x", red, green, blue)
	}

	for _, each := range swatches {
		if value == each.value {
			return each.name
		}
	}

	return otherwise
}

// valueOf is what a mail program is told for a colour.
func valueOf(swatches []swatch, name string) string {
	for _, each := range swatches {
		if each.name == name {
			return each.value
		}
	}

	return ""
}

// mailLook is what each element looks like in a mail, said on the element
// itself: many a mail program drops a stylesheet, and none knows the page's.
var mailLook = map[string]string{
	"p":          "margin:0 0 12px",
	"h1":         "margin:0 0 12px;font-size:22px;line-height:1.3",
	"h2":         "margin:0 0 12px;font-size:18px;line-height:1.3",
	"h3":         "margin:0 0 12px;font-size:16px;line-height:1.3",
	"h4":         "margin:0 0 12px;font-size:14px;line-height:1.3",
	"h5":         "margin:0 0 12px;font-size:13px;line-height:1.3",
	"h6":         "margin:0 0 12px;font-size:12px;line-height:1.3;color:#475467",
	"figcaption": "margin:0 0 12px;font-size:12px;color:#475467",
	"img":        "max-width:100%;height:auto;border:0",
	"img left":   ";float:left;margin:0 12px 8px 0",
	"img right":  ";float:right;margin:0 0 8px 12px",
	"ul":         "margin:0 0 12px;padding-left:24px",
	"ol":         "margin:0 0 12px;padding-left:24px",
	"blockquote": "margin:0 0 12px;padding-left:12px;border-left:3px solid #d0d5dd;color:#475467",
	"pre":        "margin:0 0 12px;padding:8px 12px;background-color:#f2f4f7;font-family:Consolas,Menlo,monospace;white-space:pre-wrap",
	"code":       "padding:1px 4px;background-color:#f2f4f7;font-family:Consolas,Menlo,monospace",
	"table":      "margin:0 0 12px;border-collapse:collapse",
	"th":         "padding:4px 8px;border:1px solid #d0d5dd;text-align:left;vertical-align:top",
	"td":         "padding:4px 8px;border:1px solid #d0d5dd;text-align:left;vertical-align:top",
	"hr":         "margin:12px 0;border:0;border-top:1px solid #d0d5dd",
}

// mailPage is what a mail's formatted text stands in. The colours are said
// because a mail program with a dark theme otherwise puts its own light letters
// on whatever background it took from here.
const mailPage = `<!DOCTYPE html>
<html><head><meta http-equiv="Content-Type" content="text/html; charset=utf-8"></head>
<body style="font-family:'Segoe UI',Helvetica,Arial,sans-serif;font-size:14px;line-height:1.5;color:#1d2939;background-color:#ffffff">
%s
</body></html>
`
