package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
	"github.com/dennis-dko/qubitdesk/internal/support/pdf"
)

// PrintService writes what is printed, as PDF files: a ticket with everything written in
// it, or one of its articles. A print says what its reader is shown on the screen, in
// the language and the zone they read it in, and reaches as far as they do, because it
// is asked of the services the screen asks.
type PrintService struct {
	tickets TicketService
	refs    MacroReferences

	config   ConfigReader
	branding func(ctx context.Context) (model.Branding, error)
	zone     func(ctx context.Context) string
	now      func() time.Time

	// reading is held by whoever reads a picture, so that one is read at a time. The
	// largest that is printed takes more than two hundred megabytes while it is read,
	// and how many people print at once is theirs to say.
	reading chan struct{}
}

// NewPrintService reads a ticket through tickets, so that one the caller may not read is
// not found, and what it names through refs. config says what a ticket's number stands
// behind, the paper and how many pages there may be, branding answers for the logo over
// every page and zone for the installation's zone.
func NewPrintService(
	tickets TicketService,
	refs MacroReferences,
	config ConfigReader,
	branding func(ctx context.Context) (model.Branding, error),
	zone func(ctx context.Context) string,
) *PrintService {
	return &PrintService{
		tickets: tickets, refs: refs, config: config, branding: branding, zone: zone, now: time.Now,
		reading: make(chan struct{}, 1),
	}
}

// WithClock reads the time from now instead of the wall.
func (s *PrintService) WithClock(now func() time.Time) *PrintService {
	s.now = now

	return s
}

// How a print looks, in points.
const (
	titleSize   = 16
	headingSize = 12
	factSize    = 9
	// boxRoom is what is free at either side of the words in a box.
	boxRoom = 10

	greyInk    = pdf.Color("#475467")
	paleGround = pdf.Color("#f2f4f7")
)

// sheet is a print as it is written: a document, and the words and the zone of whoever
// reads it.
type sheet struct {
	*pdf.Document

	language string
	say      i18n.Translator
	zone     *time.Location
	now      time.Time

	// narrow is paper too narrow for two columns of facts beside one another.
	narrow bool
}

// begin is a sheet with the logo at the left over every page and head at its right, and
// says what it is about and who printed it when.
//
// language is the one the page is read in, which nobody but the page knows while the
// account has chosen none. Where it is no language there are words in, the account's own
// is taken.
func (s *PrintService) begin(ctx context.Context, caller *Principal, language, head, title string) (*sheet, error) {
	if !model.IsSupportedLanguage(language) {
		language = cmp.Or(languageOf(caller), model.DefaultLanguage)
	}

	size, err := s.config.String(ctx, model.ConfigPDFPageSize)
	if err != nil {
		return nil, err
	}

	most, err := s.config.Number(ctx, model.ConfigPDFMaxPages)
	if err != nil {
		return nil, err
	}

	logo, err := s.logo(ctx)
	if err != nil {
		return nil, err
	}

	paper := pdf.PaperCalled(size)
	out := &sheet{
		language: language, say: i18n.For(language), zone: zoneOf(caller, s.zone(ctx)), now: s.now(),
		narrow: paper.Wide < pdf.PaperCalled("A4").Wide,
	}

	out.Document, err = pdf.New(pdf.Options{
		Title: head + " – " + title, Language: language, Created: out.now, Paper: paper, Logo: logo, Head: head,
		MaxPages: most, CutShort: out.say.Text("print.cutShort", "Nothing is printed past page {0}.", out.say.Count(uint(most))),
		Foot: func(page, pages int) string {
			return out.say.Text("pager.page", "Page {0} of {1}", out.say.Count(uint(page)), out.say.Count(uint(pages)))
		},
	})
	if err != nil {
		return nil, err
	}

	printed := out.say.Text("print.at", "Printed on {0}", out.moment(out.now))
	if caller != nil && caller.User != nil {
		printed = out.say.Text("print.by", "Printed by {0} on {1}", caller.User.Name, out.moment(out.now))
	}

	out.Add(
		pdf.Paragraph{Words: []pdf.Words{{Text: title, Look: pdf.Look{Size: titleSize, Bold: true}}}},
		pdf.Paragraph{Words: []pdf.Words{{Text: printed, Look: pdf.Look{Size: factSize, Color: greyInk}}}, Over: 2, Under: 10},
	)

	return out, nil
}

// logo is the installation's, as the bar draws it, and QubitDesk's mark where it has
// none.
func (s *PrintService) logo(ctx context.Context) (*pdf.Picture, error) {
	branding, err := s.branding(ctx)
	if err != nil {
		return nil, err
	}

	drawn, err := imaging.LogoForPrint(cmp.Or(branding.LogoBanner, branding.LogoDataURI))
	if err != nil {
		return nil, err
	}

	return pdf.NewPicture(drawn.Shown, drawn.Photograph, drawn.Size)
}

// moment is when something was, as the reader's language writes it.
func (s *sheet) moment(at time.Time) string { return s.say.Moment(at.In(s.zone)) }

// age is how long ago something was, in the two largest units that fills, as the page
// says how old a ticket is.
func (s *sheet) age(since time.Time) string {
	minutes := uint(max(0, s.now.Sub(since)) / time.Minute)

	days := s.say.Count(minutes/(24*60)) + " " + s.say.Text("unit.days", "d")
	hours := s.say.Count(minutes/60%24) + " " + s.say.Text("unit.hours", "h")
	rest := s.say.Count(minutes%60) + " " + s.say.Text("unit.minutes", "min")

	switch {
	case minutes >= 24*60:
		return days + " " + hours
	case minutes >= 60:
		return hours + " " + rest
	default:
		return rest
	}
}

// worked is time somebody noted, in hours and minutes - not in days, which would be read
// as working ones - and nothing where none was.
func (s *sheet) worked(minutes int) string {
	var said []string

	if hours := minutes / 60; hours > 0 {
		said = append(said, s.say.Count(uint(hours))+" "+s.say.Text("unit.hours", "h"))
	}

	if rest := minutes % 60; rest > 0 {
		said = append(said, s.say.Count(uint(rest))+" "+s.say.Text("unit.minutes", "min"))
	}

	return strings.Join(said, " ")
}

// printedFact is one thing said of what is printed: what it is called, and what it is.
type printedFact struct{ term, said string }

// facts are set in two columns beside one another, each read down, and those that take
// more room than a column has in lines of their own under both - or all of them in one
// column on narrow paper. One with nothing said is left out. inset is how far in from
// either side of the page they stand, in a box, where they go on standing under the ones
// outside it.
func (s *sheet) facts(inset float64, left, right []printedFact, across ...printedFact) pdf.Table {
	empty := func(one printedFact) bool { return one.said == "" }
	left, right, across = slices.DeleteFunc(left, empty), slices.DeleteFunc(right, empty), slices.DeleteFunc(across, empty)

	// In points on A4, and on A5 for one column, where the longest of the terms, German
	// ones, stay on one line.
	shares := []float64{76 - inset, 146, 95, 165 - inset}

	if s.narrow {
		shares = []float64{95 - inset, 211 - inset}
		left, right, across = nil, nil, slices.Concat(left, right, across)
	}

	table := pdf.Table{Shares: shares, Room: pdf.Room{Top: 1.5, Right: 8, Bottom: 1.5}}

	for i := range max(len(left), len(right)) {
		var row []pdf.Cell

		for _, column := range [][]printedFact{left, right} {
			if i < len(column) {
				row = append(row, factCell(column[i].term, greyInk), factCell(column[i].said, ""))
			} else {
				row = append(row, pdf.Cell{Columns: 2})
			}
		}

		table.Rows = append(table.Rows, row)
	}

	for _, one := range across {
		said := factCell(one.said, "")
		said.Columns = len(shares) - 1

		table.Rows = append(table.Rows, []pdf.Cell{factCell(one.term, greyInk), said})
	}

	return table
}

// factCell is a cell of a table of facts.
func factCell(text string, ink pdf.Color) pdf.Cell {
	return pdf.Cell{Blocks: []pdf.Block{
		pdf.Paragraph{Words: []pdf.Words{{Text: text, Look: pdf.Look{Size: factSize, Color: ink}}}},
	}}
}

// headed is a part of a print under its heading, which stands on the page the part
// begins on.
func headed(heading string, part ...pdf.Block) []pdf.Block {
	return append([]pdf.Block{pdf.Together{Blocks: []pdf.Block{pdf.Paragraph{
		Words: []pdf.Words{{Text: heading, Look: pdf.Look{Size: headingSize, Bold: true}}}, Over: 16, Under: 4,
	}}}}, part...)
}
