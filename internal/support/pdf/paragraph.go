package pdf

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Align is which side the lines of a paragraph stand at, the left one where
// nothing is said.
type Align uint8

// The other ways lines can stand: in the middle, at the right, and at both sides,
// the words set apart for it.
const (
	Center Align = iota + 1
	Right
	Justified
)

// Side is the side a picture stands at with the words going on beside it, and none
// for one that stands among them.
type Side uint8

// The two sides words can go on beside a picture from.
const (
	AtLeft Side = iota + 1
	AtRight
)

// Paragraph is words in as many lines as they take, and an empty line where there
// are none.
type Paragraph struct {
	Words []Words
	Align Align

	// Over and Under are the room it wants over it and under it. Between two
	// blocks the larger of the two is left.
	Over, Under float64
}

// Words are words under one look. A line break in them ends the line.
type Words struct {
	Text string
	Look Look

	// Picture stands there in the place of a text: Width points wide, or as wide as
	// it is where that is nought.
	Picture *Picture
	Width   float64
	Beside  Side
}

// Look is how words look.
type Look struct {
	// Size is how large the letters are in points, Size of a document's own where it
	// is nought.
	Size float64

	Bold, Italic, Fixed, Underline, Strike bool

	// Raised and Lowered stand over the line and under it, smaller.
	Raised, Lowered bool

	// Color is the letters' and Ground what is behind them.
	Color, Ground Color

	// Link is the address the words lead to.
	Link string
}

const (
	// textSize is how large letters are where nothing is said, in points, and
	// leading how many times that a line is high.
	textSize = 10
	leading  = 1.4

	// scriptSize is how much smaller letters over or under the line are, and raise
	// and sink how far they stand from it, both of the size around them.
	scriptSize = 0.72
	raise      = 0.36
	sink       = 0.16
)

// hands are the faces as one document uses them.
type hands []*hand

// atom is the least a line is made of: a word, or as much of one as a line may end
// behind; the spaces behind it; a picture; or a line break.
type atom struct {
	look *Look
	set  []letter
	wide float64

	space, end bool
	// last says that a line may end behind a word though there is no space, as
	// behind the hyphen in E-Mail.
	last bool

	picture *Words
	high    float64
}

// beside says whether an atom is a picture the words go on beside.
func (a atom) beside() bool {
	return a.picture != nil && a.picture.Beside != 0
}

// size is how large the letters of a look are.
func (l *Look) size() float64 {
	size := l.Size
	if size == 0 {
		size = textSize
	}

	if l.Raised || l.Lowered {
		size *= scriptSize
	}

	return size
}

// face is which of the faces a look is set in.
func (l *Look) face() int {
	face := 0

	if l.Bold {
		face |= boldFace
	}

	if l.Italic {
		face |= italicFace
	}

	if l.Fixed {
		face |= fixedFace
	}

	return face
}

// atoms takes words apart. A picture is as large as it is asked to be, and no
// larger than there is room for.
func (h *hands) atoms(words []Words, wide, high float64) []atom {
	var out []atom

	for i := range words {
		said := &words[i]

		if said.Picture != nil {
			width, height := said.Picture.within(said.Width, wide, high)
			out = append(out, atom{look: &said.Look, picture: said, wide: width, high: height})

			continue
		}

		for i, text := range strings.Split(said.Text, "\n") {
			if i > 0 {
				out = append(out, atom{look: &said.Look, end: true})
			}

			out = h.divide(out, text, &said.Look)
		}
	}

	return out
}

// divide adds the words of a text and the spaces between them.
func (h *hands) divide(out []atom, text string, look *Look) []atom {
	hand, size := (*h)[look.face()], look.size()

	add := func(part string, space, last bool) {
		made := atom{look: look, set: hand.letters(part), space: space, last: last}
		for _, each := range made.set {
			made.wide += each.wide * size
		}

		out = append(out, made)
	}

	for text != "" {
		if spaces := len(text) - len(strings.TrimLeft(text, " \t")); spaces > 0 {
			add(strings.ReplaceAll(text[:spaces], "\t", "    "), true, false)
			text = text[spaces:]

			continue
		}

		word := text
		if at := strings.IndexAny(text, " \t"); at >= 0 {
			word = text[:at]
		}

		text = text[len(word):]

		for word != "" {
			at := dividable(word)
			add(word[:at], false, at < len(word))
			word = word[at:]
		}
	}

	return out
}

// dividable is how much of a word stands before the first place a line may end
// within it: behind a hyphen or a stroke with a letter at either side, which
// leaves a minus with its number.
func dividable(word string) int {
	for at, sign := range word {
		if at == 0 || !strings.ContainsRune("-–—/", sign) {
			continue
		}

		before, _ := utf8.DecodeLastRuneInString(word[:at])
		next := at + utf8.RuneLen(sign)
		after, _ := utf8.DecodeRuneInString(word[next:])

		if (unicode.IsLetter(before) || unicode.IsDigit(before)) && unicode.IsLetter(after) {
			return next
		}
	}

	return len(word)
}

func (p Paragraph) measure(with *hands) (least, most float64) {
	line, word := 0.0, 0.0

	for _, each := range with.atoms(p.Words, unbounded, unbounded) {
		if each.end {
			line, word = 0, 0

			continue
		}

		if each.picture != nil {
			word = 0
		}

		line += each.wide
		word += each.wide

		if each.space {
			word = 0

			continue
		}

		least, most = max(least, word), max(most, line)

		if each.last || each.picture != nil {
			word = 0
		}
	}

	return least, most
}

// unbounded is more room than there is anywhere, for asking how wide something
// would like to be.
const unbounded = 1e9

func (p Paragraph) set(in *flow) {
	in.begin(p.Over)

	rest := in.atoms(p.Words, in.wide, in.tall)
	if len(rest) == 0 {
		rest = []atom{{look: &Look{}}}
	}

	for len(rest) > 0 && !in.full() {
		if rest[0].beside() {
			in.stand(rest[0])
			rest = rest[1:]

			continue
		}

		left, room := in.room()

		// A picture that does not fit beside another stands under it.
		if rest[0].picture != nil && rest[0].wide > room+slack {
			in.clear()

			left, room = in.room()
		}

		said, more, ended := fitting(rest, room)
		in.line(said, p.Align, left, room, ended || len(more) == 0)

		for _, each := range said {
			if each.beside() {
				in.stand(each)
			}
		}

		// A line break at the end of everything has an empty line under it.
		if ended && len(more) == 0 {
			more = []atom{{look: rest[0].look}}
		}

		rest = more
	}

	in.gap = p.Under
}

// slack is how much too long a line may be, in points: as much as adding up its
// letters is ever out.
const slack = 0.01

// fitting divides atoms into those a line of that room holds and the rest, and says
// whether a line break ends the line. Words are divided between them where they
// may be, and anywhere within one that is longer than a line.
func fitting(atoms []atom, room float64) (said, rest []atom, ended bool) {
	wide := 0.0
	// good is how many of them there are up to the last place the line may end at,
	// and seen whether there is something to see before it.
	good, seen := 0, false

	for i := range atoms {
		each := &atoms[i]

		switch {
		case each.end:
			return atoms[:i], atoms[i+1:], true
		case each.beside():
			continue
		case each.space:
			wide += each.wide

			if seen {
				good = i + 1
			}

			continue
		case each.picture != nil && seen:
			good = i
		}

		if wide+each.wide > room+slack {
			if good == 0 && each.picture == nil {
				return within(atoms, i, room-wide)
			}

			at := max(good, 1)

			return atoms[:at], atoms[at:], false
		}

		wide += each.wide
		seen = true

		if each.last || each.picture != nil {
			good = i + 1
		}
	}

	return atoms, nil, false
}

// within ends a line in the middle of a word, which is one longer than a line: as
// much of it as fits into room, and at the least one letter.
func within(atoms []atom, at int, room float64) (said, rest []atom, ended bool) {
	word := atoms[at]
	size := word.look.size()

	many, wide := 0, 0.0
	for many < len(word.set) && wide+word.set[many].wide*size <= room+slack {
		wide += word.set[many].wide * size
		many++
	}

	if many == 0 && at > 0 {
		return atoms[:at], atoms[at:], false
	}

	if many == 0 && len(word.set) > 0 {
		many, wide = 1, word.set[0].wide*size
	}

	if many == len(word.set) {
		return atoms[:at+1], atoms[at+1:], false
	}

	first := word
	first.set, first.wide, first.last = word.set[:many], wide, false
	said = append(slices.Clone(atoms[:at]), first)

	// What is left of the word takes its place among the atoms, which is why the
	// line has a copy of the ones before it.
	atoms[at].set, atoms[at].wide = word.set[many:], word.wide-wide

	return said, atoms[at:], false
}
