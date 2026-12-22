package richtext

import (
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxDepth is how many lists, quotes and tables deep a text may go. A
// correspondence quotes itself once a turn, and past this a quote is read as
// part of the one around it rather than as one more bar down the side.
const maxDepth = 16

// maxAddress bounds how long a link's address may be.
const maxAddress = 2000

// unread are the elements whose content is no part of a text: what a page runs,
// what it is drawn with, what it asks for, and what it embeds.
var unread = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Head: true, atom.Title: true, atom.Meta: true, atom.Link: true,
	atom.Base: true, atom.Template: true, atom.Noscript: true, atom.Iframe: true, atom.Frame: true,
	atom.Frameset: true, atom.Noframes: true, atom.Object: true, atom.Embed: true, atom.Applet: true,
	atom.Svg: true, atom.Math: true, atom.Canvas: true, atom.Audio: true, atom.Video: true, atom.Map: true,
	atom.Select: true, atom.Datalist: true, atom.Textarea: true, atom.Input: true, atom.Progress: true,
	atom.Meter: true, atom.Img: true,
}

// separate are the elements that stand on lines of their own without being
// anything a text keeps: what they hold is paragraphs of what is around them.
var separate = map[atom.Atom]bool{
	atom.Html: true, atom.Body: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Header: true,
	atom.Footer: true, atom.Main: true, atom.Nav: true, atom.Aside: true, atom.Address: true, atom.Center: true,
	atom.Figure: true, atom.Figcaption: true, atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Fieldset: true,
	atom.Legend: true, atom.Form: true, atom.Details: true, atom.Summary: true, atom.Hgroup: true, atom.Li: true,
	atom.Table: true, atom.Thead: true, atom.Tbody: true, atom.Tfoot: true, atom.Tr: true, atom.Td: true,
	atom.Th: true, atom.Caption: true,
}

// holding are the elements read into a block that holds others.
var holding = map[atom.Atom]bool{atom.Ul: true, atom.Ol: true, atom.Blockquote: true, atom.Table: true}

// reader walks markup and writes down what it says.
type reader struct {
	// into is the block that what is read is added to, and open its paragraph
	// text goes on in - none until there is text for one.
	into *block
	open *block

	// next is what the next paragraph is - a heading while one is being read -,
	// align how it is aligned, and spaced whether it stands apart from what is
	// above it, as in a p, or is one more line under it, as everywhere else.
	next   kind
	align  string
	spaced bool
	depth  int
}

// node reads one node under the marks around it.
func (r *reader) node(node *html.Node, under marks) {
	if node.Type == html.TextNode {
		r.text(node.Data, under)

		return
	}

	if node.Type != html.ElementNode || node.Namespace != "" || unread[node.DataAtom] {
		return
	}

	under = under.in(node)

	if r.depth >= maxDepth && holding[node.DataAtom] {
		r.lines(node, r.next, false, under)

		return
	}

	switch node.DataAtom {
	case atom.Br:
		r.breakLine(under)
	case atom.Hr:
		r.finish()
		r.add(&block{kind: rule})
	case atom.P, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		r.lines(node, kind(node.Data), !unspaced(node), under)
	case atom.Ul, atom.Ol:
		r.list(node, under)
	case atom.Blockquote:
		r.keep(r.within(&block{kind: quote}, node, under))
	case atom.Pre:
		r.finish()
		r.listing(node)
	case atom.Table:
		r.table(node, under)
	default:
		if separate[node.DataAtom] {
			r.lines(node, r.next, false, under)

			return
		}

		r.children(node, under)
	}
}

func (r *reader) children(node *html.Node, under marks) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		r.node(child, under)
	}
}

// lines reads an element that stands on lines of its own, its paragraphs being
// of the kind given and spaced or not.
func (r *reader) lines(node *html.Node, as kind, spaced bool, under marks) {
	r.finish()

	next, align, around := r.next, r.align, r.spaced
	r.next, r.align, r.spaced = as, alignOf(node, align), spaced

	r.children(node, under)
	r.finish()

	r.next, r.align, r.spaced = next, align, around
}

// text adds text to the open paragraph, its spaces and line ends as a browser
// shows them: any run of them as one space, and none at the start of a line.
func (r *reader) text(text string, under marks) {
	var shown strings.Builder

	last := r.open.last()

	for _, c := range withoutControls(text) {
		if c == ' ' || c == '\t' || c == '\n' {
			if last == ' ' || last == '\n' {
				continue
			}

			c = ' '
		}

		shown.WriteRune(c)

		last = c
	}

	if shown.Len() == 0 {
		return
	}

	r.start()
	r.open.say(shown.String(), under)
}

// breakLine ends a line of the open paragraph.
func (r *reader) breakLine(under marks) {
	r.start()
	r.open.cut(' ')
	r.open.say("\n", under)
}

// start opens the next paragraph where none is.
func (r *reader) start() {
	if r.open == nil {
		r.open = &block{kind: r.next, align: r.align, line: r.next == paragraph && !r.spaced}
	}
}

// finish closes the open paragraph. The line break an editor keeps at the end of
// one to hold its cursor is not said, and a paragraph with nothing else in it is
// an empty line.
func (r *reader) finish() {
	if r.open == nil {
		return
	}

	done := r.open
	r.open = nil

	done.cut(' ')
	done.cut('\n')
	done.cut(' ')

	said := false
	for _, each := range done.runs {
		said = said || len(bytes.TrimSpace(each.text)) > 0
	}

	if !said {
		done = &block{kind: paragraph, line: done.line}
	}

	r.add(done)
}

// add puts a block under those read before it. Lines standing under each other
// are one paragraph, and the empty line that sets two apart is the space there
// is between two paragraphs anyway: kept, it would be twice the space.
func (r *reader) add(made *block) {
	if at := len(r.into.blocks) - 1; at >= 0 && r.into.blocks[at].line && (!made.line || !made.blank()) {
		above := r.into.blocks[at]

		switch {
		case above.blank():
			r.into.blocks = r.into.blocks[:at]
		case made.line && made.align == above.align:
			above.say("\n", above.runs[len(above.runs)-1].marks)

			for _, each := range made.runs {
				above.say(string(each.text), each.marks)
			}

			return
		}
	}

	r.into.blocks = append(r.into.blocks, made)
}

// unspaced says whether a paragraph stands under the one above it without a
// space: Outlook's do, by a stylesheet naming their class, and others' by their
// style.
func unspaced(node *html.Node) bool {
	for class := range strings.FieldsSeq(attribute(node, "class")) {
		if strings.HasPrefix(class, "Mso") {
			return true
		}
	}

	above, below := false, false

	for declaration := range strings.SplitSeq(attribute(node, "style"), ";") {
		property, value, _ := strings.Cut(declaration, ":")

		sides := strings.Fields(value)
		if len(sides) == 0 {
			continue
		}

		switch strings.ToLower(strings.TrimSpace(property)) {
		case "margin":
			above, below = narrow(sides[0]), narrow(sides[0])
			if len(sides) > 2 {
				below = narrow(sides[2])
			}
		case "margin-top":
			above = narrow(sides[0])
		case "margin-bottom":
			below = narrow(sides[0])
		}
	}

	return above && below
}

// narrow says whether a length of a stylesheet is no space anybody sees: nothing,
// or the ten-thousandth of a point Word writes for it.
func narrow(length string) bool {
	number := strings.TrimRightFunc(length, func(c rune) bool { return unicode.IsLetter(c) || c == '%' })
	many, err := strconv.ParseFloat(number, 64)

	return err == nil && many < 0.1
}

// within reads what node holds into a block of its own.
func (r *reader) within(into *block, node *html.Node, under marks) *block {
	r.apart(into, func() {
		r.align = alignOf(node, "")
		r.children(node, under)
	})

	return into
}

// apart has read add to into, and goes on afterwards where it left off.
func (r *reader) apart(into *block, read func()) {
	r.finish()

	outer := *r
	r.into, r.next, r.align, r.spaced, r.depth = into, paragraph, "", false, outer.depth+1

	read()
	r.finish()

	*r = outer

	into.trim()
}

// keep adds a block that holds something.
func (r *reader) keep(made *block) {
	if len(made.blocks) > 0 {
		r.add(made)
	}
}

// list reads a list. One standing directly in another, as a browser's editor
// writes an entry moved in, belongs to the entry above it.
func (r *reader) list(node *html.Node, under marks) {
	made := &block{kind: kind(node.Data)}

	r.apart(made, func() {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			entry := &block{kind: item}

			switch at := len(made.blocks) - 1; {
			case child.DataAtom == atom.Li:
				r.within(entry, child, under.in(child))
			case at >= 0 && (child.DataAtom == atom.Ul || child.DataAtom == atom.Ol):
				entry = made.blocks[at]
				made.blocks = made.blocks[:at]

				fallthrough
			default:
				r.apart(entry, func() { r.node(child, under) })
			}

			if len(entry.blocks) > 0 {
				made.blocks = append(made.blocks, entry)
			}
		}
	})

	r.keep(made)
}

// listing reads preformatted text: its lines as they stand, and no marks.
func (r *reader) listing(node *html.Node) {
	var said strings.Builder

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		switch {
		case node.Type == html.TextNode:
			said.WriteString(node.Data)
		case node.DataAtom == atom.Br:
			said.WriteString("\n")
		case !unread[node.DataAtom]:
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
	}

	walk(node)

	text := strings.TrimRight(withoutControls(strings.ReplaceAll(said.String(), "\r\n", "\n")), " \t\n")
	if strings.TrimSpace(text) == "" {
		return
	}

	r.add(&block{kind: listing, runs: []run{{text: []byte(text)}}})
}

// table reads a table - or, where one only lays a page out, as most in a mail
// do, what it holds.
func (r *reader) table(node *html.Node, under marks) {
	rows, tabular := rowsOf(node)
	if !tabular {
		r.lines(node, r.next, false, under)

		return
	}

	made := &block{kind: table}
	said := false

	r.apart(made, func() {
		for _, cells := range rows {
			line := &block{kind: row}

			for _, held := range cells {
				one := r.within(&block{
					kind:    kind(held.Data),
					columns: covered(held, "colspan"), rows: covered(held, "rowspan"),
				}, held, under.in(held))

				said = said || len(one.blocks) > 0
				line.blocks = append(line.blocks, one)
			}

			if len(cells) > 0 {
				made.blocks = append(made.blocks, line)
			}
		}
	})

	if said {
		r.add(made)
	}
}

// rowsOf are the cells of a table row by row, and whether they are a table's: a
// row of two cells at the least, no table inside, and nothing saying that it is
// there to lay a page out.
func rowsOf(node *html.Node) (rows [][]*html.Node, tabular bool) {
	switch strings.ToLower(attribute(node, "role")) {
	case "presentation", "none":
		return nil, false
	}

	nested, wide := false, false

	var walk func(*html.Node)

	walk = func(node *html.Node) {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			switch child.DataAtom {
			case atom.Table:
				nested = true
			case atom.Tr:
				rows = append(rows, nil)
			case atom.Td, atom.Th:
				if len(rows) > 0 {
					rows[len(rows)-1] = append(rows[len(rows)-1], child)
					wide = wide || len(rows[len(rows)-1]) > 1
				}
			}

			walk(child)
		}
	}

	walk(node)

	return rows, wide && !nested
}

// covered is how many columns or rows a cell says it covers, or none where it is
// one, or more than a table somebody reads has.
func covered(node *html.Node, name string) int {
	many, err := strconv.Atoi(strings.TrimSpace(attribute(node, name)))
	if err != nil || many < 2 || many > 50 {
		return 0
	}

	return many
}

// in are the marks for what node holds: those around it and its own.
func (m marks) in(node *html.Node) marks {
	switch node.DataAtom {
	case atom.B, atom.Strong:
		m.strong = true
	case atom.I, atom.Em, atom.Cite, atom.Dfn, atom.Var:
		m.emphasis = true
	case atom.U, atom.Ins:
		m.underline = true
	case atom.S, atom.Strike, atom.Del:
		m.strike = true
	case atom.Code, atom.Kbd, atom.Samp, atom.Tt:
		m.code = true
	case atom.Sub, atom.Sup:
		m.script = node.Data
	case atom.Mark:
		m.highlight = named(node, highlights, highlights[0].name)
	case atom.Span:
		m.tone = named(node, tones, m.tone)
	case atom.Font:
		m.tone = nameOf(tones, attribute(node, "color"), m.tone)
	case atom.A:
		if address := addressOf(attribute(node, "href")); address != "" {
			m.link = address
		}
	}

	return m.styled(attribute(node, "style"))
}

// styled are the marks a style adds or takes away, which is how one browser's
// editor writes what another's writes as an element.
func (m marks) styled(style string) marks {
	for declaration := range strings.SplitSeq(style, ";") {
		property, value, _ := strings.Cut(declaration, ":")
		value = strings.ToLower(strings.TrimSpace(value))

		switch strings.ToLower(strings.TrimSpace(property)) {
		case "font-weight":
			weight, err := strconv.Atoi(value)
			if err == nil || value == "bold" || value == "normal" {
				m.strong = value == "bold" || weight >= 600
			}
		case "font-style":
			if value == "italic" || value == "normal" {
				m.emphasis = value == "italic"
			}
		case "text-decoration", "text-decoration-line":
			// A mail program underlines a link by its style, and a link is
			// underlined anyway.
			m.underline = m.underline || m.link == "" && strings.Contains(value, "underline")
			m.strike = m.strike || strings.Contains(value, "line-through")
		case "color":
			m.tone = nameOf(tones, value, m.tone)
		case "background-color":
			m.highlight = nameOf(highlights, value, m.highlight)
		}
	}

	return m
}

// alignments are how a paragraph can be aligned but to the left, which is said
// by saying nothing.
var alignments = []string{"center", "right", "justify"}

// alignOf is how what node holds is aligned: as it says, or as what is around it.
func alignOf(node *html.Node, around string) string {
	said := attribute(node, "align")
	if node.DataAtom == atom.Center {
		said = "center"
	}

	for class := range strings.FieldsSeq(attribute(node, "class")) {
		if name, ok := strings.CutPrefix(class, "align-"); ok {
			said = name
		}
	}

	for declaration := range strings.SplitSeq(attribute(node, "style"), ";") {
		if property, value, _ := strings.Cut(declaration, ":"); strings.EqualFold(strings.TrimSpace(property), "text-align") {
			said = value
		}
	}

	said = strings.ToLower(strings.TrimSpace(said))

	for _, known := range alignments {
		if said == known {
			return known
		}
	}

	if said == "left" || said == "start" {
		return ""
	}

	return around
}

func attribute(node *html.Node, name string) string {
	for _, each := range node.Attr {
		if each.Namespace == "" && each.Key == name {
			return each.Val
		}
	}

	return ""
}

// addressOf is an address a link may lead to - a page, a mailbox or a telephone,
// whole - or nothing. A script is none of them, and neither is a path, which
// would lead somewhere else in every program that shows the text.
func addressOf(written string) string {
	written = strings.TrimSpace(written)
	if written == "" || len(written) > maxAddress || strings.ContainsFunc(written, unicode.IsControl) {
		return ""
	}

	address, err := url.Parse(written)
	if err != nil {
		return ""
	}

	switch address.Scheme {
	case "http", "https":
		if address.Host == "" {
			return ""
		}
	case "mailto", "tel":
		if address.Opaque == "" {
			return ""
		}
	default:
		return ""
	}

	return address.String()
}
