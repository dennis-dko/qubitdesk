package richtext

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Document is a formatted text taken apart: the blocks it says one after
// another. The empty one says nothing.
type Document struct {
	blocks []*block
}

// Parse reads markup somebody wrote, in a page's editor or in a mail program.
// There is none it cannot read: what is broken is read as a browser shows it,
// and what no text needs is left out.
func Parse(markup string) Document {
	read := &reader{into: &block{}, next: paragraph, room: marksRoom + marksRatio*len(markup)}

	read.parts(treeOf(strings.ToValidUTF8(markup, "\uFFFD")))
	read.finish()
	read.into.trim()

	return Document{blocks: read.into.blocks}
}

// FromText is plain words as a text of their own: a paragraph for each part an
// empty line sets off, its lines as they stand, and none of it read as markup.
func FromText(words string) Document {
	var blocks []*block

	words = strings.TrimSpace(spaced(withoutControls(strings.ReplaceAll(words, "\r\n", "\n"))))
	if words == "" {
		return Document{}
	}

	for part := range strings.SplitSeq(words, "\n\n") {
		made := &block{kind: paragraph}
		if part != "" {
			made.say(part, marks{})
		}

		blocks = append(blocks, made)
	}

	return Document{blocks: blocks}
}

// spaced is plain words with every space in them written so that a page shows
// it: of several beside each other it shows one, and of those a line starts with
// none.
func spaced(words string) string {
	lines := strings.Split(strings.ReplaceAll(words, "\t", "    "), "\n")

	for i, line := range lines {
		line = strings.ReplaceAll(strings.TrimRight(line, " "), "  ", " \u00A0")
		if strings.HasPrefix(line, " ") {
			line = "\u00A0" + line[1:]
		}

		lines[i] = line
	}

	return strings.Join(lines, "\n")
}

// Join is several texts one after another, as one.
func Join(texts ...Document) Document {
	var blocks []*block
	for _, each := range texts {
		blocks = append(blocks, each.blocks...)
	}

	return Document{blocks: blocks}
}

// Empty says whether the text says nothing at all.
func (d Document) Empty() bool {
	return len(d.blocks) == 0
}

// Plain says whether the text's words are all there is to it: paragraphs and
// line breaks, which plain text has as well.
func (d Document) Plain() bool {
	for _, each := range d.blocks {
		if each.kind != paragraph || each.align != "" {
			return false
		}

		for _, said := range each.runs {
			if said.marks != (marks{}) || said.picture.id != "" {
				return false
			}
		}
	}

	return true
}

// Fill is the text with fill applied to every stretch of it, each handed over as
// the reader sees it and written back as text: what fill puts in cannot be
// markup, whatever it says. The addresses its links lead to are filled as well,
// a placeholder in one being escaped by whoever wrote the link.
func (d Document) Fill(fill func(text string) string) Document {
	return Document{blocks: filled(d.blocks, fill)}
}

func filled(blocks []*block, fill func(text string) string) []*block {
	out := make([]*block, 0, len(blocks))

	for _, each := range blocks {
		copied := *each
		copied.blocks = filled(each.blocks, fill)
		copied.runs = make([]run, 0, len(each.runs))

		for _, said := range each.runs {
			if said.picture.id == "" {
				said.text = []byte(withoutControls(fill(string(said.text))))
			}

			said.marks.link = filledAddress(said.marks.link, fill)

			if len(said.text) > 0 {
				copied.runs = append(copied.runs, said)
			}
		}

		// A paragraph filled with nothing is an empty line, a listing none at all.
		if copied.kind == listing && len(copied.runs) == 0 {
			continue
		}

		out = append(out, &copied)
	}

	return out
}

// kind is what a block is, by the element it is written as.
type kind string

const (
	paragraph kind = "p"
	caption   kind = "figcaption"
	listing   kind = "pre"
	rule      kind = "hr"
	bullets   kind = "ul"
	numbers   kind = "ol"
	item      kind = "li"
	quote     kind = "blockquote"
	table     kind = "table"
	row       kind = "tr"
	cell      kind = "td"
	headCell  kind = "th"
)

// block is one block of a text: a paragraph, a heading, the words under a picture or
// a listing, which hold runs, or a list, a quote or a table, which hold blocks.
type block struct {
	kind   kind
	align  string
	runs   []run
	blocks []*block

	// line says that the paragraph stands under the one before it without a
	// space, as text in a div does. Only reading asks: such lines become one
	// paragraph.
	line bool

	// columns and rows are how many of each a cell covers, where more than one.
	columns, rows int
}

// run is a stretch of text under the same marks, its line breaks as such. It is
// written piece by piece, a piece for every node of the markup, which is why it
// is no string: one put together that way takes as long as its length squared,
// and a mail of a hundred thousand line breaks took minutes.
type run struct {
	text  []byte
	marks marks
	// picture is what the run is in the place of text, which then is the sign that
	// stands for one.
	picture picture
}

// marks are what a stretch of text is under.
type marks struct {
	link      string
	strong    bool
	emphasis  bool
	underline bool
	strike    bool
	code      bool
	// script is "sub" or "sup" for text below or above the line.
	script string
	// tone colours the text and highlight what is behind it, each by the name of
	// one of tones or highlights.
	tone      string
	highlight string
}

// blank says whether the block is an empty paragraph, which is how an empty line
// is written.
func (b *block) blank() bool {
	return b.kind == paragraph && len(b.runs) == 0
}

// trim takes the empty paragraphs off both ends of what the block holds: what an
// editor leaves above and below a text is not part of it.
func (b *block) trim() {
	for len(b.blocks) > 0 && b.blocks[0].blank() {
		b.blocks = b.blocks[1:]
	}

	for len(b.blocks) > 0 && b.blocks[len(b.blocks)-1].blank() {
		b.blocks = b.blocks[:len(b.blocks)-1]
	}

	b.endListing()
}

// endListing takes the empty lines off the end of the listing that is the last
// thing the block holds.
func (b *block) endListing() {
	at := len(b.blocks) - 1
	if at < 0 || b.blocks[at].kind != listing {
		return
	}

	for said := b.blocks[at]; len(said.runs) > 0 && said.last() == '\n'; {
		said.cut('\n')
	}
}

// last is the last character of what the block says, and a line break where it
// says nothing yet: at the start of a line a space shows nothing.
func (b *block) last() rune {
	if b == nil || len(b.runs) == 0 {
		return '\n'
	}

	said, _ := utf8.DecodeLastRune(b.runs[len(b.runs)-1].text)

	return said
}

// say adds text to what the block says, to its last run where the marks are the
// same.
func (b *block) say(text string, under marks) {
	if at := len(b.runs) - 1; at >= 0 && b.runs[at].marks == under && b.runs[at].picture.id == "" {
		b.runs[at].text = append(b.runs[at].text, text...)

		return
	}

	b.runs = append(b.runs, run{text: []byte(text), marks: under})
}

// goOn adds what another block says.
func (b *block) goOn(runs []run) {
	for _, each := range runs {
		if each.picture.id != "" {
			b.runs = append(b.runs, each)
		} else {
			b.say(string(each.text), each.marks)
		}
	}
}

// cut takes the last character off what the block says where it is c.
func (b *block) cut(c rune) {
	if len(b.runs) == 0 || b.last() != c {
		return
	}

	at := len(b.runs) - 1
	b.runs[at].text = b.runs[at].text[:len(b.runs[at].text)-utf8.RuneLen(c)]

	if len(b.runs[at].text) == 0 {
		b.runs = b.runs[:at]
	}
}

// withoutControls drops the characters that are no text: a NUL PostgreSQL
// refuses, the zero-width ones an editor leaves to hold its cursor, and the one
// that stands for a picture here.
func withoutControls(text string) string {
	return strings.Map(func(c rune) rune {
		if c != '\n' && c != '\t' && (unicode.IsControl(c) || c == '\u200B' || c == '\uFEFF' || c == pictureSign) {
			return -1
		}

		return c
	}, text)
}
