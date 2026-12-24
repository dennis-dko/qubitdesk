package richtext

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// maxOpen is how many elements may be open at once, which a correspondence of
// sixty turns quoted into each other comes to. One opened beyond them is left
// out, and what it holds is read as part of what is around it.
const maxOpen = 256

// maxFormats is how many of those may be formatting, all of which goes on into
// every paragraph that follows until it is closed.
const maxFormats = 32

// unread are the elements whose content is no part of a text: what a page runs,
// what it is drawn with, what it asks for, and what it embeds.
var unread = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Title: true, atom.Template: true, atom.Noscript: true,
	atom.Iframe: true, atom.Noembed: true, atom.Noframes: true, atom.Object: true, atom.Applet: true,
	atom.Svg: true, atom.Math: true, atom.Canvas: true, atom.Audio: true, atom.Video: true, atom.Map: true,
	atom.Select: true, atom.Datalist: true, atom.Textarea: true, atom.Progress: true, atom.Meter: true,
}

// hollow are the elements that hold nothing, so that nothing closes them. None is
// part of a text: a line break, a rule and a picture somebody is shown, which are,
// are read before anybody asks.
var hollow = map[atom.Atom]bool{
	atom.Area: true, atom.Base: true, atom.Basefont: true, atom.Bgsound: true, atom.Col: true, atom.Embed: true,
	atom.Frame: true, atom.Img: true, atom.Image: true, atom.Input: true, atom.Keygen: true, atom.Link: true,
	atom.Meta: true, atom.Param: true, atom.Source: true, atom.Track: true, atom.Wbr: true,
}

// formats are the elements that go on formatting what follows the element they
// were opened in, until they are closed themselves.
var formats = map[atom.Atom]bool{
	atom.A: true, atom.B: true, atom.Big: true, atom.Code: true, atom.Em: true, atom.Font: true, atom.I: true,
	atom.Nobr: true, atom.S: true, atom.Small: true, atom.Strike: true, atom.Strong: true, atom.Tt: true, atom.U: true,
}

// headings are the elements of a heading, any of which ends any other.
var headings = map[atom.Atom]bool{
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
}

// blocks are the elements that stand on lines of their own, but for the parts of
// a table.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Pre: true, atom.Listing: true, atom.Xmp: true, atom.Plaintext: true, atom.Blockquote: true,
	atom.Ul: true, atom.Ol: true, atom.Menu: true, atom.Dir: true, atom.Li: true,
	atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Div: true, atom.Section: true, atom.Article: true,
	atom.Header: true, atom.Footer: true, atom.Main: true, atom.Nav: true, atom.Aside: true, atom.Address: true,
	atom.Center: true, atom.Figure: true, atom.Figcaption: true, atom.Fieldset: true, atom.Legend: true,
	atom.Form: true, atom.Details: true, atom.Summary: true, atom.Hgroup: true, atom.Dialog: true,
}

// bounds are the elements an end tag does not reach out of: a stray one in a
// table's cell closes nothing the table stands in.
var bounds = map[atom.Atom]bool{atom.Table: true, atom.Td: true, atom.Th: true, atom.Caption: true}

// part is a piece of markup in its place: a stretch of text, a line break, a
// picture, a rule, or an element that stands on lines of its own and what it holds.
// What only formats text is no part: the text says itself what it is under.
type part struct {
	// element is none for text, and attr nothing for it.
	element atom.Atom
	attr    []html.Attribute
	parts   []*part

	text  string
	under *marks

	// around says that a table has another one in it, and implied that nobody
	// wrote the element.
	around, implied bool
}

// tree puts the elements of markup into each other as a browser does, whatever
// was left open or closed in the wrong order.
//
// It is no parser of golang.org/x/net/html, whose tokens it is put together
// from, for one reason: a browser opens formatting that was left open once more
// in every paragraph after it, an element for each, and so does that parser. Two
// hundred left open and five thousand paragraphs, twenty-two kilobytes, are a
// million elements and 155 megabytes - and a mail is written by anybody. Here
// formatting is an entry of the list of what is open, and there are no more
// parts than there are tags and texts.
type tree struct {
	// open is what has not been closed yet, the innermost last, and loose the
	// formatting whose surroundings have been, which goes on with the next text.
	open  []opened
	loose []opened

	// formats counts the formatting in open, in a table's cell that in the cell.
	formats int
}

// opened is an element that has not been closed yet.
type opened struct {
	name    string
	element atom.Atom
	look    look

	// part is the element itself, where it is one, and into where what it holds
	// is put. Between the cells of a table there is no room for anything, and
	// what stands there goes in front of the table, the last in into.
	part    *part
	into    *part
	between bool

	// under are the marks of the text it holds. Nothing in an element that is
	// hidden, or stands in one that is, is part of the text.
	under  *marks
	hidden bool
	unread bool

	// times is how often formatting has been opened again within itself, to be
	// closed as often.
	times int

	// outside is the formatting that goes on after a table's cell and not in it,
	// and formats how many were open around the cell.
	outside []opened
	formats int
}

// treeOf is markup as its parts, all of them in one that is none itself.
func treeOf(markup string) *part {
	root := &part{}
	made := &tree{open: []opened{{part: root, into: root, under: &marks{}}}}
	tokens := html.NewTokenizer(strings.NewReader(markup))

	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return root
		case html.TextToken:
			made.text(string(tokens.Text()))
		case html.StartTagToken, html.SelfClosingTagToken:
			made.start(tokens.Token())
		case html.EndTagToken:
			made.end(tokens.Token())
		}
	}
}

func (t *tree) innermost() *opened {
	return &t.open[len(t.open)-1]
}

// put adds a part to what is open. What stands in a list and in none of its
// entries becomes an entry with what stands there beside it - but for another
// list, which goes on with the entry above.
func (t *tree) put(made *part) {
	in := t.innermost()
	if in.unread {
		return
	}

	into := in.into

	if isList(into.element) && !isList(made.element) && made.element != atom.Li {
		if last := len(into.parts) - 1; last < 0 || !into.parts[last].implied {
			into.parts = append(into.parts, &part{element: atom.Li, implied: true})
		}

		into = into.parts[len(into.parts)-1]
	}

	into.parts = append(into.parts, made)

	if last := len(into.parts) - 1; in.between {
		into.parts[last], into.parts[last-1] = into.parts[last-1], into.parts[last]
	}
}

func (t *tree) text(text string) {
	// The line end after a listing's start is no part of what it says.
	if in := t.innermost(); in.element == atom.Pre && in.part != nil && len(in.part.parts) == 0 {
		text = strings.TrimPrefix(text, "\n")
	}

	t.resume()
	t.put(&part{text: text, under: t.innermost().under})
}

// start reads a start tag. It ends what cannot go on around the element: the
// paragraph before a block, an entry before the next, a cell before the next.
func (t *tree) start(tag html.Token) {
	made := &part{element: tag.DataAtom, attr: tag.Attr}
	each := opened{name: tag.Data, element: tag.DataAtom, look: lookOf(tag), hidden: unread[tag.DataAtom] || hidden(tag)}

	switch element := tag.DataAtom; {
	case element == atom.Br, (element == atom.Img || element == atom.Image) && !each.hidden:
		t.resume()

		made.under = t.innermost().under
		t.put(made)
	case element == atom.Hr:
		t.endBefore(element)
		t.put(made)
	case element == atom.Table:
		t.table(made, each)
	case element == atom.Tr:
		t.row(made, each)
	case element == atom.Td, element == atom.Th:
		t.cell(made, each)
	case element == atom.Caption:
		t.endRow()
		t.block(made, each)
	case element == atom.Thead, element == atom.Tbody, element == atom.Tfoot, element == atom.Colgroup:
		t.endRow()
	case element == atom.Html, element == atom.Head, element == atom.Body, element == atom.Frameset, hollow[element]:
	case formats[element]:
		t.format(each)
	case blocks[element]:
		t.endBefore(element)
		t.block(made, each)
	case tag.Type == html.SelfClosingTagToken && (element == 0 || element == atom.Svg || element == atom.Math):
	default:
		if !each.hidden {
			t.resume()
		}

		t.push(each)
	}
}

// block opens an element that stands on lines of its own.
func (t *tree) block(made *part, each opened) {
	if !each.hidden {
		t.put(made)
		each.part = made
	}

	t.push(each)
}

// end reads an end tag, which closes the element it names and all that was
// opened in it - and nothing where there is none, or none within reach.
func (t *tree) end(tag html.Token) {
	named := func(each *opened) bool { return each.name == tag.Data }
	at := -1

	switch element := tag.DataAtom; {
	case element == atom.Br:
		t.start(html.Token{Type: html.StartTagToken, Data: tag.Data, DataAtom: element})
	case element == atom.P:
		// A paragraph nobody opened sets off what is around it all the same.
		if at = t.within(named, isBound); at < 0 {
			t.put(&part{element: element})
		}
	case formats[element]:
		t.unformat(tag.Data)
	case element == atom.Thead, element == atom.Tbody, element == atom.Tfoot:
		t.endRow()
	case element == atom.Tr, bounds[element]:
		at = t.within(named, isTable)
	case headings[element]:
		at = t.within(func(each *opened) bool { return headings[each.element] }, isBound)
	case element == atom.Li:
		at = t.within(named, func(each *opened) bool { return isBound(each) || isList(each.element) })
	case blocks[element], unread[element]:
		at = t.within(named, isBound)
	default:
		at = t.within(named, func(each *opened) bool { return isBound(each) || blocks[each.element] })
	}

	if at >= 0 {
		t.close(at)
	}
}

func isBound(each *opened) bool {
	return bounds[each.element]
}

func isTable(each *opened) bool {
	return each.element == atom.Table
}

// isCell says whether an element is a cell of a table, or its title, which
// formatting neither goes on into nor out of.
func isCell(each *opened) bool {
	return isBound(each) && !isTable(each)
}

func isList(element atom.Atom) bool {
	return element == atom.Ul || element == atom.Ol || element == atom.Menu || element == atom.Dir
}

// within is where the innermost open element stands that is one wanted, or -1
// where there is none before one that stops.
func (t *tree) within(wanted, stops func(*opened) bool) int {
	for at := len(t.open) - 1; at > 0; at-- {
		if wanted(&t.open[at]) {
			return at
		}

		if stops(&t.open[at]) {
			break
		}
	}

	return -1
}

// endBefore closes what a block ends by starting.
func (t *tree) endBefore(element atom.Atom) {
	switch element {
	case atom.Li:
		t.endLast(outOfEntry, atom.Li)
	case atom.Dt, atom.Dd:
		t.endLast(outOfEntry, atom.Dt, atom.Dd)
	}

	t.endLast(func(each *opened) bool { return isBound(each) || each.hidden }, atom.P)

	if headings[element] {
		t.endLast(func(each *opened) bool { return isBound(each) || blocks[each.element] },
			atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6)
	}
}

// endLast closes the innermost of the elements given, unless one that stops
// comes first.
func (t *tree) endLast(stops func(*opened) bool, elements ...atom.Atom) {
	if at := t.within(func(each *opened) bool { return slices.Contains(elements, each.element) }, stops); at >= 0 {
		t.close(at)
	}
}

// outOfEntry says whether the entry of a list an element stands in is none the
// next one ends: it stands in something of its own there, such as another list.
func outOfEntry(each *opened) bool {
	switch each.element {
	case atom.P, atom.Div, atom.Address:
		return false
	default:
		return isBound(each) || each.hidden || blocks[each.element]
	}
}

// push opens an element in what is open, unless too much is.
func (t *tree) push(each opened) {
	if len(t.open) >= maxOpen {
		return
	}

	in := t.innermost()
	each.under = in.under.with(each.look)
	each.unread = each.hidden || in.unread

	switch {
	case each.into != nil:
	case each.part != nil:
		each.into = each.part
	default:
		each.into, each.between = in.into, in.between
	}

	switch {
	case formats[each.element]:
		t.formats++
	case isCell(&each):
		each.outside, t.loose = t.loose, nil
		each.formats, t.formats = t.formats, 0
	}

	t.open = append(t.open, each)
}

// close closes the element at a place and all that was opened in it, its
// formatting going on - but not out of a table's cell, and no more than three of
// a kind, however often it was opened.
func (t *tree) close(at int) {
	for i := len(t.open) - 1; i >= at; i-- {
		switch each := &t.open[i]; {
		case formats[each.element]:
			t.formats--
			each.times = 0
			t.loose = slices.Insert(t.loose, 0, *each)
		case isCell(each):
			t.loose, t.formats = each.outside, each.formats
		}
	}

	clear(t.open[at:])
	t.open = t.open[:at]
}

// resume goes on with the formatting that outlasted what it was opened in.
func (t *tree) resume() {
	for _, each := range t.loose {
		t.push(opened{name: each.name, element: each.element, look: each.look, hidden: each.hidden, times: each.times})
	}

	t.loose = t.loose[:0]
}

// format opens formatting. From the fourth of a kind on, one that changes nothing
// is only counted on the last: a mail program that never closes the font it sets
// for each line has three open, however long the mail.
func (t *tree) format(each opened) {
	// A link ends the one before it.
	if each.element == atom.A {
		t.unformat(each.name)
	}

	t.resume()

	last, alike := -1, 0

	for at := len(t.open) - 1; at > 0 && !isBound(&t.open[at]); at-- {
		if t.open[at].name != each.name {
			continue
		}

		if t.open[at].look != each.look || t.open[at].hidden != each.hidden {
			break
		}

		last, alike = max(last, at), alike+1
	}

	if under := t.innermost().under; alike >= 3 && under.with(each.look) == under {
		t.open[last].times++

		return
	}

	if t.formats < maxFormats {
		t.push(each)
	}
}

// unformat ends the innermost formatting of a name and leaves open what was
// opened in it: in <b>a<i>b</b>c</i> the c keeps its i.
func (t *tree) unformat(name string) {
	for at := len(t.loose) - 1; at >= 0; at-- {
		if t.loose[at].name != name {
			continue
		}

		if t.loose[at].times--; t.loose[at].times < 0 {
			t.loose = slices.Delete(t.loose, at, at+1)
		}

		return
	}

	at := t.within(func(each *opened) bool { return each.name == name }, isBound)
	if at < 0 {
		return
	}

	if t.open[at].times--; t.open[at].times >= 0 {
		return
	}

	// What stands in it in the same line and is no formatting ends with it.
	to := at + 1
	for to < len(t.open) && !blocks[t.open[to].element] && !isBound(&t.open[to]) {
		to++
	}

	inside := slices.DeleteFunc(slices.Clone(t.open[at+1:to]), func(each opened) bool { return !formats[each.element] })
	t.open = slices.Replace(t.open, at, to, inside...)
	t.formats--

	for ; at < len(t.open); at++ {
		t.open[at].under = t.open[at-1].under.with(t.open[at].look)
	}
}

// table opens a table. One straight in another, in none of its cells, ends that.
func (t *tree) table(made *part, each opened) {
	if at := t.within(isBound, isBound); at >= 0 && isTable(&t.open[at]) {
		t.close(at)
	}

	t.endBefore(atom.Table)

	if !each.hidden {
		if at := t.within(isTable, isTable); at >= 0 {
			t.open[at].part.around = true
		}

		t.put(made)
	}

	each.part, each.into, each.between = made, t.innermost().into, true
	t.push(each)
}

// endRow closes what is open in the innermost table, and says whether there is
// one.
func (t *tree) endRow() bool {
	at := t.within(isTable, isTable)
	if at < 0 {
		return false
	}

	t.close(at + 1)

	return true
}

// row opens a row of the innermost table. One in no table sets off what is
// around it all the same.
func (t *tree) row(made *part, each opened) {
	if !t.endRow() {
		t.put(made)

		return
	}

	table := t.innermost()
	if !each.hidden {
		table.part.parts = append(table.part.parts, made)
	}

	each.part, each.into, each.between = made, table.into, true
	t.push(each)
}

// cell opens a cell of the innermost table, in a row of its own where none is
// open.
func (t *tree) cell(made *part, each opened) {
	isRow := func(open *opened) bool { return open.element == atom.Tr }

	if at := t.within(isRow, isTable); at >= 0 {
		t.close(at + 1)
	} else {
		t.row(&part{element: atom.Tr}, opened{name: atom.Tr.String(), element: atom.Tr})
	}

	if row := t.innermost(); isRow(row) {
		if !each.hidden {
			row.part.parts = append(row.part.parts, made)
		}

		each.part = made
		t.push(each)
	}
}
