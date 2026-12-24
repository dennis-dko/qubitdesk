package richtext

import (
	"bytes"
	"net/url"
	"slices"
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

// maxAddress bounds how long a link's address may be as it is kept.
const maxAddress = 2000

// marksRoom is how long the marks of any text may be written, however short it
// is, and marksRatio how much longer they may be for each character it was read
// from. No text somebody wrote comes near either.
const (
	marksRoom  = 100_000
	marksRatio = 8
)

// reader walks the parts of a text and writes down what they say.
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

	// room is how much longer the marks may still make what is written.
	room int
}

// part reads one part of a text.
func (r *reader) part(one *part) {
	switch one.element {
	case 0:
		r.text(one.text, *one.under)
	case atom.Br:
		r.breakLine(*one.under)
	case atom.Img, atom.Image:
		r.picture(one)
	case atom.Hr:
		r.finish()
		r.add(&block{kind: rule})
	case atom.P, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		r.lines(one, kind(one.element.String()), !unspaced(one))
	case atom.Figcaption:
		r.lines(one, caption, true)
	case atom.Pre, atom.Listing, atom.Xmp, atom.Plaintext:
		r.finish()
		r.listing(one)
	case atom.Ul, atom.Ol, atom.Blockquote, atom.Table:
		switch {
		case r.depth >= maxDepth:
			r.lines(one, r.next, false)
		case one.element == atom.Blockquote:
			r.keep(r.within(&block{kind: quote}, one))
		case one.element == atom.Table:
			r.table(one)
		default:
			r.list(one)
		}
	default:
		r.lines(one, r.next, false)
	}
}

func (r *reader) parts(of *part) {
	for _, each := range of.parts {
		r.part(each)
	}
}

// lines reads an element that stands on lines of its own, its paragraphs being
// of the kind given and spaced or not.
func (r *reader) lines(one *part, as kind, spaced bool) {
	r.finish()

	next, align, around := r.next, r.align, r.spaced
	r.next, r.align, r.spaced = as, alignOf(one, align), spaced

	r.parts(one)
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
	r.open.say(shown.String(), r.afford(under))
}

// breakLine ends a line of the open paragraph.
func (r *reader) breakLine(under marks) {
	r.start()
	r.open.cut(' ')
	r.open.say("\n", r.afford(under))
}

// picture adds a picture to the open paragraph - or, where the text cannot hold it,
// the words that stand for it, so that whoever reads the text learns of it.
func (r *reader) picture(one *part) {
	shown := pictureOf(one)
	if shown.id == "" {
		r.text(shown.words(), *one.under)

		return
	}

	r.start()
	r.open.goOn([]run{{text: []byte(string(pictureSign)), marks: r.afford(*one.under), picture: shown}})
}

// afford is under while there is room for it, and no marks afterwards. Every
// paragraph says its marks again, an address of two thousand characters among
// them, and what is written has to stay in proportion to what was read.
func (r *reader) afford(under marks) marks {
	if last := len(r.open.runs) - 1; last >= 0 && r.open.runs[last].marks == under {
		return under
	}

	if r.room > 0 {
		for _, each := range new(writer).tags(under) {
			r.room -= len(each.opening) + len("</"+each.element+">")
		}
	}

	if r.room <= 0 {
		return marks{}
	}

	return under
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
// is between two paragraphs anyway: kept, it would be twice the space. One under
// a listing is the listing's while another listing follows.
func (r *reader) add(made *block) {
	if at := len(r.into.blocks) - 1; at >= 0 && r.into.blocks[at].kind == listing && made.line && made.blank() {
		r.into.blocks[at].say("\n", marks{})

		return
	}

	r.into.endListing()

	if at := len(r.into.blocks) - 1; at >= 0 && r.into.blocks[at].line && (!made.line || !made.blank()) {
		above := r.into.blocks[at]

		switch {
		case above.blank():
			r.into.blocks = r.into.blocks[:at]
		case made.line && made.align == above.align:
			above.say("\n", above.runs[len(above.runs)-1].marks)
			above.goOn(made.runs)

			return
		}
	}

	r.into.blocks = append(r.into.blocks, made)
}

// unspaced says whether a paragraph stands under the one above it without a
// space: Outlook's do, by a stylesheet naming their class, and others' by their
// style.
func unspaced(one *part) bool {
	for class := range strings.FieldsSeq(attribute(one.attr, "class")) {
		if strings.HasPrefix(class, "Mso") {
			return true
		}
	}

	above, below := false, false

	for property, value := range declarations(attribute(one.attr, "style")) {
		sides := strings.Fields(value)
		if len(sides) == 0 {
			continue
		}

		switch property {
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

// within reads what a part holds into a block of its own.
func (r *reader) within(into *block, one *part) *block {
	r.apart(into, func() {
		r.align = alignOf(one, "")
		r.parts(one)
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

	outer.room = r.room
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
func (r *reader) list(one *part) {
	made := &block{kind: kind(one.element.String())}

	r.apart(made, func() {
		for _, each := range one.parts {
			entry := &block{kind: item}

			if at := len(made.blocks) - 1; each.element == atom.Li {
				r.within(entry, each)
			} else {
				if at >= 0 {
					entry, made.blocks = made.blocks[at], made.blocks[:at]
				}

				r.apart(entry, func() { r.part(each) })
			}

			if len(entry.blocks) > 0 {
				made.blocks = append(made.blocks, entry)
			}
		}
	})

	r.keep(made)
}

// listing reads preformatted text: its lines as they stand, and no marks. An
// element that stands on lines of its own is one of them, as in what an editor
// of programs copies. Listings with nothing between them are one: Outlook writes
// a text without formatting as one for every line, the empty ones too.
func (r *reader) listing(one *part) {
	var said strings.Builder

	endLine := func() {
		if said.Len() > 0 && !strings.HasSuffix(said.String(), "\n") {
			said.WriteString("\n")
		}
	}

	var read func(*part)

	read = func(one *part) {
		for _, each := range one.parts {
			switch each.element {
			case 0:
				said.WriteString(each.text)
			case atom.Br:
				said.WriteString("\n")
			case atom.Img, atom.Image:
				said.WriteString(pictureOf(each).words())
			default:
				endLine()
				read(each)
				endLine()
			}
		}
	}

	read(one)

	text := strings.TrimRight(withoutControls(strings.ReplaceAll(said.String(), "\r\n", "\n")), " \t\n")
	if strings.TrimSpace(text) == "" {
		text = ""
	}

	if at := len(r.into.blocks) - 1; at >= 0 && r.into.blocks[at].kind == listing {
		r.into.blocks[at].say("\n"+text, marks{})
	} else if text != "" {
		r.add(&block{kind: listing, runs: []run{{text: []byte(text)}}})
	}
}

// table reads a table - or, where one only lays a page out, as most in a mail
// do, what it holds.
func (r *reader) table(one *part) {
	if !tabular(one) {
		r.lines(one, r.next, false)

		return
	}

	made := &block{kind: table}
	said := false

	r.apart(made, func() {
		for _, line := range one.parts {
			cells := &block{kind: row}

			for _, held := range line.parts {
				made := r.within(&block{
					kind:    kind(held.element.String()),
					columns: covered(held, "colspan"), rows: covered(held, "rowspan"),
				}, held)

				said = said || len(made.blocks) > 0
				cells.blocks = append(cells.blocks, made)
			}

			made.blocks = append(made.blocks, cells)
		}
	})

	if said {
		fitRows(made)
		r.add(made)
	}
}

// fitRows has the cells of a table cover the rows there are: one with no cell of
// its own, because all that stand in it reach in from above, goes, and no cell
// goes on below the last.
func fitRows(one *block) {
	bare := func(line *block) bool { return len(line.blocks) == 0 }

	for y, line := range one.blocks {
		for _, cell := range line.blocks {
			covered := 0

			for _, below := range one.blocks[y:min(y+cell.rows, len(one.blocks))] {
				if !bare(below) {
					covered++
				}
			}

			if covered < 2 {
				covered = 0
			}

			cell.rows = covered
		}
	}

	one.blocks = slices.DeleteFunc(one.blocks, bare)
}

// tabular says whether a table is one: a row of two cells at the least, no table
// inside, and nothing saying that it is there to lay a page out - its role, or
// how close its cells are set, without a border, where no two in a row say
// anything. One that says neither may well wait to be filled in.
func tabular(one *part) bool {
	switch strings.ToLower(attribute(one.attr, "role")) {
	case "presentation", "none":
		return false
	}

	wide := func(line *part) bool { return len(line.parts) > 1 }
	if one.around || !slices.ContainsFunc(one.parts, wide) {
		return false
	}

	border := strings.TrimSpace(attribute(one.attr, "border"))
	if attribute(one.attr, "cellspacing")+attribute(one.attr, "cellpadding") == "" || border != "" && border != "0" {
		return true
	}

	return slices.ContainsFunc(one.parts, func(line *part) bool {
		saying := 0

		for _, cell := range line.parts {
			if says(cell) {
				saying++
			}
		}

		return saying > 1
	})
}

// says tells whether there is a word anywhere in a part.
func says(one *part) bool {
	return strings.TrimSpace(one.text) != "" || slices.ContainsFunc(one.parts, says)
}

// covered is how many columns or rows a cell says it covers, or none where it is
// one, or more than a table somebody reads has.
func covered(cell *part, name string) int {
	many, err := strconv.Atoi(strings.TrimSpace(attribute(cell.attr, name)))
	if err != nil || many < 2 || many > 50 {
		return 0
	}

	return many
}

// alignments are how a paragraph can be aligned but to the left, which is said
// by saying nothing.
var alignments = []string{"center", "right", "justify"}

// alignOf is how what a part holds is aligned: as it says, or as what is around
// it.
func alignOf(one *part, around string) string {
	said := attribute(one.attr, "align")
	if one.element == atom.Center {
		said = "center"
	}

	for class := range strings.FieldsSeq(attribute(one.attr, "class")) {
		if name, ok := strings.CutPrefix(class, "align-"); ok {
			said = name
		}
	}

	for property, value := range declarations(attribute(one.attr, "style")) {
		if property == "text-align" {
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

func attribute(attributes []html.Attribute, name string) string {
	for _, each := range attributes {
		if each.Key == name {
			return each.Val
		}
	}

	return ""
}

// bracketsEscaped writes the angle brackets of an address as a browser does. They
// are those of a placeholder, which filledAddress finds written so alone.
var bracketsEscaped = strings.NewReplacer("<", "%3C", ">", "%3E")

// addressOf is an address a link may lead to - a page, a mailbox or a telephone,
// whole - or nothing. A script is none of them, and neither is a path, which
// would lead somewhere else in every program that shows the text.
func addressOf(written string) string {
	written = bracketsEscaped.Replace(strings.TrimSpace(written))
	if strings.ContainsFunc(written, unicode.IsControl) {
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
		if address.Opaque = strings.TrimSpace(address.Opaque); address.Opaque == "" {
			return ""
		}
	default:
		return ""
	}

	// Written anew an address may end in the space an empty fragment stood
	// behind, and is longer than it was wherever something had to be escaped.
	kept := strings.TrimSpace(address.String())
	if len(kept) > maxAddress {
		return ""
	}

	return kept
}
