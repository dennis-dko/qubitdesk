package pdf

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

// page is one sheet as it is drawn. Everything on it is placed from the sheet's
// upper left corner, as it is read; a PDF counts from the lower one, which is
// turned round here and nowhere else.
type page struct {
	of    *Document
	drawn bytes.Buffer
	links []link
}

// link is a part of a sheet that leads somewhere when it is pressed.
type link struct {
	x, y, wide, high float64
	to               string
}

// object writes the sheet into a file, among the others of a tree, and says under
// which number.
func (p *page) object(out *file, tree int) (int, error) {
	drawn := out.reserve()
	if err := out.stream(drawn, "", p.drawn.Bytes()); err != nil {
		return 0, fmt.Errorf("a page could not be packed: %w", err)
	}

	var links strings.Builder

	for _, each := range p.links {
		one := out.reserve()
		out.object(one, fmt.Sprintf("<</Type/Annot/Subtype/Link/Rect[%s %s %s %s]/Border[0 0 0]/F 4/A<</S/URI/URI%s>>>>",
			number(each.x), number(p.up(each.y+each.high)), number(each.x+each.wide), number(p.up(each.y)), address(each.to)))
		fmt.Fprintf(&links, "%s ", refer(one))
	}

	sheet := out.reserve()
	out.object(sheet, fmt.Sprintf("<</Type/Page/Parent %s/Contents %s/Annots[%s]>>", refer(tree), refer(drawn), &links))

	return sheet, nil
}

// up is how far over the sheet's lower edge something is that is y under its
// upper one.
func (p *page) up(y float64) float64 {
	return p.of.paper.High - y
}

// lead has a part of the sheet lead to an address, where there is one.
func (p *page) lead(x, y, wide, high float64, to string) {
	if to != "" {
		p.links = append(p.links, link{x: x, y: y, wide: wide, high: high, to: to})
	}
}

// fill draws a rectangle, and a line as a thin one.
func (p *page) fill(x, y, wide, high float64, in Color) {
	fmt.Fprintf(&p.drawn, "%s rg %s %s %s %s re f\n",
		in.ink(), number(x), number(p.up(y+high)), number(wide), number(high))
}

// picture draws a picture as large as it is to be.
func (p *page) picture(one *Picture, x, y, wide, high float64) {
	fmt.Fprintf(&p.drawn, "q %s 0 0 %s %s %s cm /%s Do Q\n",
		number(wide), number(high), number(x), number(p.up(y+high)), p.of.nameOf(one))
}

// write draws letters of one face and size, their line y under the sheet's upper
// edge.
func (p *page) write(set []letter, face int, size, x, y float64, in Color) {
	p.of.drawn[face] = true

	fmt.Fprintf(&p.drawn, "BT /F%d %s Tf %s rg %s %s Td\n", face, number(size), in.ink(), number(x), number(p.up(y)))

	for len(set) > 0 {
		// Letters, or the boxes for signs the face has not, whichever comes next.
		same := 1
		for same < len(set) && (set[same].lost == 0) == (set[0].lost == 0) {
			same++
		}

		if set[0].lost == 0 {
			fmt.Fprintf(&p.drawn, "<%s> Tj\n", codes(set[:same]))
		} else {
			// Whoever copies the words out of the file is given the signs themselves.
			said := make([]rune, 0, same)
			for _, box := range set[:same] {
				said = append(said, box.lost)
			}

			fmt.Fprintf(&p.drawn, "/Span<</ActualText%s>>BDC <%s> Tj EMC\n", words(string(said)), codes(set[:same]))
		}

		set = set[same:]
	}

	p.drawn.WriteString("ET\n")
}

// codes are letters by the numbers of their outlines, two bytes each.
func codes(set []letter) string {
	numbers := make([]byte, 0, 2*len(set))
	for _, each := range set {
		numbers = binary.BigEndian.AppendUint16(numbers, each.id)
	}

	return hex.EncodeToString(numbers)
}
