package richtext

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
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

// named is the colour a node's class names, or otherwise where it names none of
// swatches.
func named(node *html.Node, swatches []swatch, otherwise string) string {
	for class := range strings.FieldsSeq(attribute(node, "class")) {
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
	"h5":         "margin:0 0 12px;font-size:14px;line-height:1.3",
	"h6":         "margin:0 0 12px;font-size:14px;line-height:1.3",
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
