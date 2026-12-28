package pdf

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Paper is how large the sheets are, in points.
type Paper struct {
	Wide, High float64
}

// papers are the sheets a document can be printed on, upright.
var papers = map[string]Paper{
	"A3":     {Wide: 841.89, High: 1190.55},
	"A4":     {Wide: 595.28, High: 841.89},
	"A5":     {Wide: 419.53, High: 595.28},
	"Legal":  {Wide: 612, High: 1008},
	"Letter": {Wide: 612, High: 792},
}

// Papers are the names of the sheets there are.
func Papers() []string {
	return slices.Sorted(maps.Keys(papers))
}

// PaperCalled is the sheet of that name, and A4 where there is none.
func PaperCalled(name string) Paper {
	if one, known := papers[name]; known {
		return one
	}

	return papers["A4"]
}

// Options are what a document is told before it says anything.
type Options struct {
	Paper Paper

	// Title is what a reader's window is called, and Language the one the document
	// is written in, which is how it is read aloud.
	Title, Language string
	Created         time.Time

	// MaxPages is how many pages there may be, which is one at the least. What does
	// not fit on them is left out, and CutShort is what the last of them says then.
	MaxPages int
	CutShort string

	// Logo stands at the left over every page and Head at the right. Foot is what
	// stands under each.
	Logo *Picture
	Head string
	Foot func(page, pages int) string
}

// Document is a document as it is written, page after page.
type Document struct {
	options Options
	paper   Paper

	hands *hands
	// drawn says which of the faces something is written in.
	drawn    [8]bool
	pictures []*Picture

	pages []*page
	// down is how far the last page is filled, gap the room what stands on it last
	// leaves under it, and full whether something was left out.
	down, gap float64
	full      bool
}

// How a page is laid out, in points.
const (
	// side is what is free at either side, and edge over the head and under the
	// foot.
	side = 56.7
	edge = 34

	// logoWide and logoHigh are how large a logo is at the most, and band how much
	// of a page the head takes with one or without.
	logoWide = 170
	logoHigh = 34
	band     = logoHigh

	// The line under the head stands lineOff under it, the first words headOff under
	// that, and the last ones footOff over the foot, which is footHigh.
	lineOff  = 6
	headOff  = 14
	footOff  = 12
	footHigh = 12
	footSize = 8.5

	headTop = edge + band + lineOff + headOff
)

// The colours of what stands over and under a page.
const (
	quiet = Color("#475467")
	pale  = Color("#d0d5dd")
)

// New begins a document with its first page.
func New(options Options) (*Document, error) {
	read, err := faces()
	if err != nil {
		return nil, err
	}

	if options.Paper == (Paper{}) {
		options.Paper = PaperCalled("")
	}

	made := &Document{options: options, paper: options.Paper, hands: &hands{}}
	for _, one := range read {
		*made.hands = append(*made.hands, newHand(one))
	}

	made.pages = []*page{{of: made}}

	return made, nil
}

// wide is how much of a sheet's width words stand on, and tall how much of its
// height.
func (d *Document) wide() float64 { return d.paper.Wide - 2*side }

func (d *Document) tall() float64 {
	return d.paper.High - headTop - footOff - footHigh - edge
}

// Full says whether there was more to say than there are pages for.
func (d *Document) Full() bool { return d.full }

// Add goes on with the document: under what it says already, and on as many more
// pages as it takes.
func (d *Document) Add(blocks ...Block) {
	left := float64(max(d.options.MaxPages, 1) - len(d.pages))

	in := &flow{hands: d.hands, wide: d.wide(), tall: d.tall(), most: d.tall() - d.down + left*d.tall()}
	said := setIn(in, blocks)

	if d.down > 0 {
		d.down += max(d.gap, in.over)
	}

	d.gap = in.gap

	for rest := part(said); rest != nil && !d.full; {
		var fits part

		fits, rest = rest.cut(d.tall()-d.down, d.down == 0)
		if fits != nil {
			fits.draw(d.pages[len(d.pages)-1], side, headTop+d.down)
			d.down += fits.height()
		}

		if rest != nil {
			d.turn()
		}
	}
}

// turn goes on to the next page, where there may be one.
func (d *Document) turn() {
	if len(d.pages) >= d.options.MaxPages {
		d.full = true

		return
	}

	d.pages = append(d.pages, &page{of: d})
	d.down = 0
}

// nameOf is what the pages call a picture by.
func (d *Document) nameOf(one *Picture) string {
	at := slices.Index(d.pictures, one)
	if at < 0 {
		at = len(d.pictures)
		d.pictures = append(d.pictures, one)
	}

	return "P" + strconv.Itoa(at)
}

// set sets words that belong to no page's text: over it, or under it.
func (d *Document) set(wide float64, words Paragraph) stack {
	return setIn(&flow{hands: d.hands, wide: wide, tall: d.paper.High, most: d.paper.High}, []Block{words})
}

// around draws what stands over a page and under it, which waits until the
// document is written: a page's foot says how many there are.
func (d *Document) around(on *page, number int) {
	from := float64(side)

	if logo := d.options.Logo; logo != nil {
		wide, high := logo.within(0, logoWide, logoHigh)
		on.picture(logo, from, edge+(band-high)/2, wide, high)
		from += wide + offSide
	}

	if d.options.Head != "" {
		said := d.set(d.paper.Wide-side-from, Paragraph{
			Align: Right, Words: []Words{{Text: d.options.Head, Look: Look{Bold: true}}},
		})
		said.draw(on, from, edge+(band-said.height())/2)
	}

	on.fill(side, edge+band+lineOff, d.wide(), hair, pale)

	foot, look := d.paper.High-edge-footHigh, Look{Size: footSize, Color: quiet}

	if d.options.Foot != nil {
		said := d.options.Foot(number, len(d.pages))
		d.set(d.wide(), Paragraph{Align: Right, Words: []Words{{Text: said, Look: look}}}).draw(on, side, foot)
	}

	if d.full && number == len(d.pages) {
		// Beside the page's number, which takes no more than the last fifth.
		look.Bold = true
		d.set(d.wide()*4/5, Paragraph{Words: []Words{{Text: d.options.CutShort, Look: look}}}).draw(on, side, foot)
	}
}

// Bytes is the document as a file.
func (d *Document) Bytes() ([]byte, error) {
	out := newFile()
	catalog, tree, about, holds := out.reserve(), out.reserve(), out.reserve(), out.reserve()

	sheets := make([]string, 0, len(d.pages))

	for i, each := range d.pages {
		// On a page of its own, so that the document can be written again.
		whole := &page{of: d, links: each.links}
		whole.drawn.Write(each.drawn.Bytes())
		d.around(whole, i+1)

		sheet, err := whole.object(out, tree)
		if err != nil {
			return nil, err
		}

		sheets = append(sheets, refer(sheet))
	}

	if err := d.held(out, holds); err != nil {
		return nil, err
	}

	out.object(tree, fmt.Sprintf("<</Type/Pages/Kids[%s]/Count %d/MediaBox[0 0 %s %s]/Resources %s>>",
		strings.Join(sheets, " "), len(sheets), number(d.paper.Wide), number(d.paper.High), refer(holds)))
	out.object(catalog, fmt.Sprintf("<</Type/Catalog/Pages %s/Lang%s/ViewerPreferences<</DisplayDocTitle true>>>>",
		refer(tree), words(d.options.Language)))
	out.object(about, fmt.Sprintf("<</Title%s/Producer%s/CreationDate(%s)>>",
		words(d.options.Title), words("QubitDesk"), d.options.Created.UTC().Format("D:20060102150405Z")))
	out.end(catalog, about)

	return out.Bytes(), nil
}

// held writes what the pages draw with: the faces something is written in, and
// the pictures.
func (d *Document) held(out *file, holds int) error {
	var fonts, pictures strings.Builder

	for at, drawn := range d.drawn {
		if !drawn {
			continue
		}

		one := out.reserve()
		if err := (*d.hands)[at].object(out, one); err != nil {
			return err
		}

		fmt.Fprintf(&fonts, "/F%d %s", at, refer(one))
	}

	for _, each := range d.pictures {
		one := out.reserve()
		each.object(out, one)
		fmt.Fprintf(&pictures, "/%s %s", d.nameOf(each), refer(one))
	}

	out.object(holds, fmt.Sprintf("<</Font<<%s>>/XObject<<%s>>>>", &fonts, &pictures))

	return nil
}

// refer names an object to another.
func refer(number int) string { return strconv.Itoa(number) + " 0 R" }
