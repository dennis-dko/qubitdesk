package richtext

import (
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/support/pdf"
)

const (
	// point is how many points a pixel of the page's text is on paper, whose letters
	// are ten points for the page's fourteen pixels.
	point = 10.0 / 14

	// picturePoint is how many a pixel of a picture is, of which a screen has
	// ninety-six to the inch.
	picturePoint = 72.0 / 96
)

// What a text is printed in, all of it in the pixels its page has, and in the
// colours a mail is told.
const (
	letters     = 14
	captionSize = 12

	// codeSize is how large code is beside the words around it.
	codeSize = 0.93

	betweenBlocks = 10
	withinEntries = 5
	underPicture  = 4
	overHeading   = 16
	aroundRule    = 14

	paleGround = pdf.Color("#f2f4f7")
	paleLine   = pdf.Color("#d0d5dd")
	greyWords  = pdf.Color("#475467")
	linkWords  = pdf.Color("#175cd3")
)

// headingSizes are how large the letters of each heading are.
var headingSizes = map[kind]float64{"h1": 22, "h2": 18, "h3": 16, "h4": 14, "h5": 13, "h6": 12}

// Print is the text as it is printed, which looks as it does on the page.
//
// picture is asked for each of its pictures by its id, and by how many pixels wide it
// stands, nought where it is as wide as it is. It answers none for one that cannot be
// printed, and what that shows is said in words, as it is wherever no picture can be.
func (d Document) Print(picture func(id string, wide int) *pdf.Picture) []pdf.Block {
	out := &printer{picture: picture}

	return out.blocks(d.blocks, pdf.Look{Size: letters * point}, 0, betweenBlocks)
}

// printer writes blocks for paper. under is the look of what they stand in and lists
// how many lists that is, which decides what marks the next one's entries.
type printer struct {
	picture func(id string, wide int) *pdf.Picture
}

// blocks are blocks under one another, so many pixels apart.
func (p *printer) blocks(blocks []*block, under pdf.Look, lists int, apart float64) []pdf.Block {
	out := make([]pdf.Block, 0, len(blocks))

	for i, each := range blocks {
		// What a caption is about stands right over it, and on the same page.
		named := i+1 < len(blocks) && blocks[i+1].kind == caption

		gap := apart
		if named {
			gap = underPicture
		}

		made := p.block(each, under, lists, gap*point)
		if _, heading := headingSizes[each.kind]; heading || named {
			made = pdf.Together{Blocks: []pdf.Block{made}}
		}

		out = append(out, made)
	}

	return out
}

func (p *printer) block(b *block, under pdf.Look, lists int, gap float64) pdf.Block {
	switch b.kind {
	case rule:
		return pdf.Rule{Color: paleLine, Over: aroundRule * point, Under: aroundRule * point}
	case listing:
		under.Fixed, under.Size = true, under.Size*codeSize

		return pdf.Box{
			Blocks: []pdf.Block{pdf.Paragraph{Words: []pdf.Words{{Text: string(b.runs[0].text), Look: under}}}},
			Ground: paleGround, Room: pdf.Room{Top: 9 * point, Right: 13 * point, Bottom: 9 * point, Left: 13 * point}, Under: gap,
		}
	case bullets, numbers:
		return p.list(b, under, lists, gap)
	case quote:
		under.Color = greyWords

		return pdf.Box{
			Blocks: p.blocks(b.blocks, under, lists, betweenBlocks), Bar: paleLine, Room: pdf.Room{Left: 15 * point}, Under: gap,
		}
	case table:
		return p.table(b, under, lists, gap)
	default:
		return p.paragraph(b, under, gap)
	}
}

func (p *printer) list(b *block, under pdf.Look, lists int, gap float64) pdf.Block {
	made := pdf.List{Under: gap}

	for i, each := range b.blocks {
		mark := []string{"•", "◦", "▪"}[min(lists, 2)]
		if b.kind == numbers {
			mark = strconv.Itoa(i+1) + "."
		}

		made.Entries = append(made.Entries, pdf.Entry{Mark: mark, Blocks: p.blocks(each.blocks, under, lists+1, withinEntries)})
	}

	return made
}

func (p *printer) table(b *block, under pdf.Look, lists int, gap float64) pdf.Block {
	made := pdf.Table{
		Lines: paleLine, Room: pdf.Room{Top: 5 * point, Right: 9 * point, Bottom: 5 * point, Left: 9 * point}, Under: gap,
	}

	for _, line := range b.blocks {
		cells := make([]pdf.Cell, 0, len(line.blocks))

		for _, each := range line.blocks {
			look, ground := under, pdf.Color("")
			if each.kind == headCell {
				look.Bold, ground = true, paleGround
			}

			cells = append(cells, pdf.Cell{
				Blocks: p.blocks(each.blocks, look, lists, withinEntries), Ground: ground, Columns: each.columns, Rows: each.rows,
			})
		}

		made.Rows = append(made.Rows, cells)
	}

	return made
}

// paragraph is a paragraph, a heading, or the words under a picture.
func (p *printer) paragraph(b *block, under pdf.Look, gap float64) pdf.Block {
	made := pdf.Paragraph{
		Align: map[string]pdf.Align{"center": pdf.Center, "right": pdf.Right, "justify": pdf.Justified}[b.align], Under: gap,
	}

	if size, heading := headingSizes[b.kind]; heading {
		under.Size, under.Bold, made.Over = size*point, true, overHeading*point
	}

	if b.kind == caption {
		under.Size = captionSize * point
	}

	if b.kind == caption || b.kind == "h6" {
		under.Color = greyWords
	}

	for _, each := range b.runs {
		made.Words = append(made.Words, p.words(each, under))
	}

	return made
}

// words are what a run says under its marks, or the picture it is.
func (p *printer) words(said run, under pdf.Look) pdf.Words {
	if shown := said.picture; shown.id != "" {
		if printed := p.picture(shown.id, shown.width); printed != nil {
			return pdf.Words{
				Picture: printed, Width: float64(shown.width) * picturePoint, Look: pdf.Look{Link: said.marks.link},
				Beside: map[string]pdf.Side{"left": pdf.AtLeft, "right": pdf.AtRight}[shown.beside],
			}
		}

		said.text = []byte(shown.said())
	}

	look, marks := under, said.marks

	look.Bold = look.Bold || marks.strong
	look.Italic, look.Underline, look.Strike = marks.emphasis, marks.underline, marks.strike
	look.Raised, look.Lowered = marks.script == "sup", marks.script == "sub"

	if marks.link != "" {
		look.Link, look.Color, look.Underline = marks.link, linkWords, true
	}

	if marks.tone != "" {
		look.Color = pdf.Color(valueOf(tones, marks.tone))
	}

	if marks.code {
		look.Fixed, look.Size, look.Ground = true, look.Size*codeSize, paleGround
	}

	if marks.highlight != "" {
		look.Ground = pdf.Color(valueOf(highlights, marks.highlight))
	}

	return pdf.Words{Text: string(said.text), Look: look}
}
