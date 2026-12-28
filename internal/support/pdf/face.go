package pdf

import (
	"fmt"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
)

// The bits that make up which face words are set in, which is its place among
// the faces as well.
const (
	boldFace = 1 << iota
	italicFace
	fixedFace
)

// face is one of the fonts a document is set in.
type face struct {
	// name is what a file calls it by.
	name string
	file []byte
	font *sfnt.Font

	// units are how many of the units its letters are measured in make an em, and
	// up and down how many ems they reach over and under their line.
	units, up, down float64
}

// faces are the fonts, read once. They are compiled in, so one that cannot be
// read is a broken build, and no document is written with it.
var faces = sync.OnceValues(func() ([]face, error) {
	files := [][]byte{
		0:                                 goregular.TTF,
		boldFace:                          gobold.TTF,
		italicFace:                        goitalic.TTF,
		boldFace | italicFace:             gobolditalic.TTF,
		fixedFace:                         gomono.TTF,
		fixedFace | boldFace:              gomonobold.TTF,
		fixedFace | italicFace:            gomonoitalic.TTF,
		fixedFace | boldFace | italicFace: gomonobolditalic.TTF,
	}

	read := make([]face, 0, len(files))

	for _, file := range files {
		one, err := faceOf(file)
		if err != nil {
			return nil, fmt.Errorf("a font of the documents could not be read: %w", err)
		}

		read = append(read, one)
	}

	return read, nil
})

func faceOf(file []byte) (face, error) {
	read, err := sfnt.Parse(file)
	if err != nil {
		return face{}, err
	}

	var buffer sfnt.Buffer

	name, err := read.Name(&buffer, sfnt.NameIDPostScript)
	if err != nil {
		return face{}, err
	}

	// Asked for at as many points an em as the font has units, a measure is
	// answered in those units.
	size := fixed.Int26_6(read.UnitsPerEm())

	reach, err := read.Metrics(&buffer, size, font.HintingNone)
	if err != nil {
		return face{}, err
	}

	units := float64(size)

	return face{
		name: name, file: file, font: read, units: units,
		up: float64(reach.Ascent) / units, down: float64(reach.Descent) / units,
	}, nil
}

// letter is one sign as a face draws it: the outline it is, how many ems wide it
// stands, and, for an empty box, the sign that is missing.
type letter struct {
	id   uint16
	wide float64
	lost rune
}

// hand is a face as one document uses it: the signs it has looked up, and every
// outline the file has to carry with the sign it says.
type hand struct {
	face

	found  map[rune][]letter
	used   map[uint16]rune
	buffer sfnt.Buffer
}

func newHand(one face) *hand {
	return &hand{face: one, found: map[rune][]letter{}, used: map[uint16]rune{}}
}

// letters are the signs of a text as the face draws them. An accent written as a
// sign of its own, as a Mac writes the names of its files, is drawn with its
// letter.
func (h *hand) letters(text string) []letter {
	set := make([]letter, 0, len(text))

	for _, sign := range norm.NFC.String(text) {
		drawn, known := h.found[sign]
		if !known {
			drawn = h.find(sign)
			h.found[sign] = drawn
		}

		set = append(set, drawn...)
	}

	return set
}

// find is a sign as the face draws it: as itself, as the plainer signs that say
// the same - a digit for one in a circle, a space for a narrow one -, or as an empty
// box.
func (h *hand) find(sign rune) []letter {
	if unseen(sign) {
		return nil
	}

	if one, has := h.letter(sign); has {
		return []letter{one}
	}

	if plain := []rune(norm.NFKC.String(string(sign))); len(plain) > 0 {
		var set []letter

		for _, each := range plain {
			if one, has := h.letter(each); has {
				set = append(set, one)
			}
		}

		if len(set) == len(plain) {
			return set
		}
	}

	box := h.drawn(0)
	box.lost = sign

	return []letter{box}
}

// letter is the outline a face has for a sign, where it has one.
func (h *hand) letter(sign rune) (letter, bool) {
	id, err := h.font.GlyphIndex(&h.buffer, sign)
	if err != nil || id == 0 {
		return letter{}, false
	}

	if _, known := h.used[uint16(id)]; !known {
		h.used[uint16(id)] = sign
	}

	return h.drawn(id), true
}

func (h *hand) drawn(id sfnt.GlyphIndex) letter {
	wide, err := h.font.GlyphAdvance(&h.buffer, id, fixed.Int26_6(h.units), font.HintingNone)
	if err != nil {
		return letter{}
	}

	return letter{id: uint16(id), wide: float64(wide) / h.units}
}

// unseen says whether a sign is there to be obeyed rather than seen: where a word
// may be divided, which way it runs, which of its pictures an emoji is.
func unseen(sign rune) bool {
	return unicode.Is(unicode.Cf, sign) || unicode.IsControl(sign) || unicode.Is(unicode.Variation_Selector, sign)
}
