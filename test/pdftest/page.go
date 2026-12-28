package pdftest

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

func (r *reader) page(tree dict, to any) (Page, error) {
	one, err := r.dictAt(to)
	if err != nil {
		return Page{}, err
	}

	box, _ := tree["MediaBox"].([]any)
	if len(box) != 4 {
		return Page{}, fmt.Errorf("a page of no size: %v", tree["MediaBox"])
	}

	wide, _ := box[2].(float64)
	high, _ := box[3].(float64)
	made := Page{Wide: wide, High: high}

	holds, err := r.dictAt(tree["Resources"])
	if err != nil {
		return Page{}, err
	}

	_, drawn, err := r.stream(one["Contents"])
	if err != nil {
		return Page{}, err
	}

	d := &drawing{reader: r, page: &made, holds: holds}
	if err := d.all(drawn); err != nil {
		return Page{}, err
	}

	links, _ := one["Annots"].([]any)
	for _, each := range links {
		if err := r.link(&made, each); err != nil {
			return Page{}, err
		}
	}

	return made, nil
}

func (r *reader) link(on *Page, to any) error {
	one, err := r.dictAt(to)
	if err != nil {
		return err
	}

	leads, _ := one["A"].(dict)
	box, _ := one["Rect"].([]any)

	if one["Subtype"] != name("Link") || leads["S"] != name("URI") || len(box) != 4 {
		return fmt.Errorf("%v is no link", one)
	}

	at := numbers(box)
	on.Links = append(on.Links, Link{
		To: asText(leads["URI"]), X: at[0], Y: on.High - at[3], Wide: at[2] - at[0], High: at[3] - at[1],
	})

	return nil
}

// drawing follows what a page is drawn with.
type drawing struct {
	*reader

	page  *Page
	holds dict

	color string
	// font and size are what words are written in, and x and y where the next ones
	// begin, counted from the page's lower edge as a PDF counts.
	font *font
	size float64
	x, y float64

	// said is what the words inside a marked stretch say, whatever they are drawn
	// with.
	said   string
	marked bool

	// box is where the next picture goes, and rect the part that is filled next.
	box, rect []float64
	inside    []string
}

func (d *drawing) all(drawn []byte) error {
	s := &scanner{content: drawn}

	var before []any

	for s.skip(); s.at < len(s.content); s.skip() {
		value, err := s.value()
		if err != nil {
			return err
		}

		what, is := value.(operator)
		if !is {
			before = append(before, value)

			continue
		}

		if err := d.one(string(what), before); err != nil {
			return fmt.Errorf("%v %s: %w", before, what, err)
		}

		before = nil
	}

	if len(d.inside) > 0 {
		return fmt.Errorf("%v is not ended", d.inside)
	}

	return nil
}

// operands are how many values each thing a page is drawn with asks for.
var operands = map[string]int{
	"rg": 3, "re": 4, "f": 0, "q": 0, "Q": 0, "cm": 6, "Do": 1, "BT": 0, "ET": 0, "Tf": 2, "Td": 2, "Tj": 1, "BDC": 2, "EMC": 0,
}

// ends says which of them ends which.
var ends = map[string]string{"Q": "q", "ET": "BT", "EMC": "BDC"}

func (d *drawing) one(what string, with []any) error {
	many, known := operands[what]
	if !known || many != len(with) {
		return errors.New("the application draws with nothing like it")
	}

	if begun, is := ends[what]; is {
		if len(d.inside) == 0 || d.inside[len(d.inside)-1] != begun {
			return fmt.Errorf("it ends what was not begun: %v", d.inside)
		}

		d.inside = d.inside[:len(d.inside)-1]
	}

	at := numbers(with)

	switch what {
	case "rg":
		d.color = fmt.Sprintf("#%02x%02x%02x", light(at[0]), light(at[1]), light(at[2]))
	case "re":
		d.rect = at
	case "f":
		if d.rect == nil {
			return errors.New("nothing to fill")
		}

		d.page.Grounds = append(d.page.Grounds, Ground{
			X: d.rect[0], Y: d.page.High - d.rect[1] - d.rect[3], Wide: d.rect[2], High: d.rect[3], Color: d.color,
		})
		d.rect = nil
	case "q", "BT":
		d.inside = append(d.inside, what)
	case "Q":
		d.box = nil
	case "cm":
		d.box = at
	case "Do":
		return d.picture(with[0])
	case "Tf":
		return d.letters(with[0], at[1])
	case "Td":
		d.x, d.y = at[0], at[1]
	case "BDC":
		about, _ := with[1].(dict)
		d.said, d.marked = signsOf(asText(about["ActualText"])), true
		d.inside = append(d.inside, what)
	case "EMC":
		d.marked = false
	case "Tj":
		return d.words(asText(with[0]))
	}

	return nil
}

func light(share float64) int { return int(math.Round(share * 255)) }

// numbers are values as numbers, nought for one that is none.
func numbers(values []any) []float64 {
	out := make([]float64, len(values))
	for i, each := range values {
		out[i], _ = each.(float64)
	}

	return out
}

// words draws letters, whose numbers are two bytes each.
func (d *drawing) words(codes string) error {
	if !slices.Contains(d.inside, "BT") || d.font == nil {
		return errors.New("words outside of any text")
	}

	var (
		text strings.Builder
		wide float64
	)

	for i := 0; i+1 < len(codes); i += 2 {
		letter := uint16(codes[i])<<8 | uint16(codes[i+1])

		says, known := d.font.says[letter]
		if !known && !d.marked {
			return fmt.Errorf("%s does not say what its letter %d is", d.font.called, letter)
		}

		long, known := d.font.wide[letter]
		if !known {
			return fmt.Errorf("%s does not say how wide its letter %d is", d.font.called, letter)
		}

		text.WriteString(says)
		wide += long * d.size / 1000
	}

	said := text.String()
	if d.marked {
		said = d.said
	}

	d.page.Words = append(d.page.Words, Words{
		Text: said, Font: d.font.called, X: d.x, Y: d.page.High - d.y, Size: d.size, Wide: wide, Color: d.color,
	})
	d.x += wide

	return nil
}

// letters goes on in another font.
func (d *drawing) letters(called any, size float64) error {
	fonts, _ := d.holds["Font"].(dict)

	which, _ := called.(name)
	to, _ := fonts[string(which)].(ref)

	if d.fonts[to] == nil {
		one, err := d.reader.font(to)
		if err != nil {
			return err
		}

		d.fonts[to] = one
	}

	d.font, d.size = d.fonts[to], size

	return nil
}
