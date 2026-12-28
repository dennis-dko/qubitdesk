package pdf

import (
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"maps"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// object writes the face under a number: the outlines a document used, how wide
// each stands, and which sign it is, which is what is found in the file and copied
// out of it.
func (h *hand) object(out *file, number int) error {
	outlines, err := subset(h.file, h.used)
	if err != nil {
		return fmt.Errorf("the font %s could not be written: %w", h.name, err)
	}

	about, err := h.about()
	if err != nil {
		return fmt.Errorf("the font %s could not be measured: %w", h.name, err)
	}

	ids := slices.Sorted(maps.Keys(h.used))
	name := tagOf(ids) + "+" + h.name
	letters, described, file, signs := out.reserve(), out.reserve(), out.reserve(), out.reserve()

	out.object(number, fmt.Sprintf(
		"<</Type/Font/Subtype/Type0/BaseFont/%s/Encoding/Identity-H/DescendantFonts[%s]/ToUnicode %s>>",
		name, refer(letters), refer(signs)))
	out.object(letters, fmt.Sprintf("<</Type/Font/Subtype/CIDFontType2/BaseFont/%s"+
		"/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>"+
		"/FontDescriptor %s/CIDToGIDMap/Identity/W[%s]>>", name, refer(described), h.widths(ids)))
	out.object(described, fmt.Sprintf("<</Type/FontDescriptor/FontName/%s%s/FontFile2 %s>>", name, about, refer(file)))

	if err := out.stream(file, fmt.Sprintf("/Length1 %d", len(outlines)), outlines); err != nil {
		return err
	}

	return out.stream(signs, "", h.signs(ids))
}

// about is what a file says about a font beside its name, for a reader that has to
// make do with another.
func (h *hand) about() (string, error) {
	size := fixed.Int26_6(h.units)

	box, err := h.font.Bounds(&h.buffer, size, font.HintingNone)
	if err != nil {
		return "", err
	}

	reach, err := h.font.Metrics(&h.buffer, size, font.HintingNone)
	if err != nil {
		return "", err
	}

	post := h.font.PostTable()
	if post == nil {
		return "", errFont
	}

	says := ownSigns

	if post.IsFixedPitch {
		says |= sameWidth
	}

	if post.ItalicAngle != 0 {
		says |= leaning
	}

	share := func(length fixed.Int26_6) string { return number(float64(length) * 1000 / h.units) }

	// How wide the stems are is said by no font, and 80 is what any upright one is
	// taken for.
	return fmt.Sprintf("/Flags %d/FontBBox[%s %s %s %s]/ItalicAngle %s/Ascent %s/Descent %s/CapHeight %s/StemV 80",
		says, share(box.Min.X), share(-box.Max.Y), share(box.Max.X), share(-box.Min.Y), number(post.ItalicAngle),
		share(reach.Ascent), share(-reach.Descent), share(reach.CapHeight)), nil
}

// What a file says about a font in one number: that its letters are all as wide as
// each other, that they are numbered its own way rather than an alphabet's, and
// that they lean.
const (
	sameWidth = 1 << 0
	ownSigns  = 1 << 2
	leaning   = 1 << 6
)

// widths are how wide the letters stand, the empty box among them, in thousandths
// of an em.
func (h *hand) widths(ids []uint16) string {
	var out strings.Builder

	for _, id := range append([]uint16{0}, ids...) {
		fmt.Fprintf(&out, "%d[%s]", id, number(h.drawn(sfnt.GlyphIndex(id)).wide*1000))
	}

	return out.String()
}

// signs is the table of which sign each letter is, in the words a PDF has for one.
func (h *hand) signs(ids []uint16) []byte {
	var out strings.Builder

	out.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo<</Registry(Adobe)/Ordering(UCS)/Supplement 0>>def\n" +
		"/CMapName/Adobe-Identity-UCS def\n/CMapType 2 def\n" +
		"1 begincodespacerange\n<0000><FFFF>\nendcodespacerange\n")

	// A table may say no more than a hundred at once.
	for some := range slices.Chunk(ids, 100) {
		fmt.Fprintf(&out, "%d beginbfchar\n", len(some))

		for _, id := range some {
			fmt.Fprintf(&out, "<%04X><%s>\n", id, hex.EncodeToString(wide(string(h.used[id]))))
		}

		out.WriteString("endbfchar\n")
	}

	out.WriteString("endcmap\nCMapName currentdict/CMap defineresource pop\nend\nend\n")

	return []byte(out.String())
}

// tagOf is the six letters before the name of a font that is there in part, which
// say of two such parts whether they are the same.
func tagOf(ids []uint16) string {
	numbers := make([]byte, 0, 2*len(ids))
	for _, id := range ids {
		numbers = append(numbers, byte(id>>8), byte(id))
	}

	sum := crc32.ChecksumIEEE(numbers)
	tag := make([]byte, 6)

	for i := range tag {
		tag[i] = 'A' + byte(sum%26)
		sum /= 26
	}

	return string(tag)
}
