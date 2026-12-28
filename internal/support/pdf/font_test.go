package pdf

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// alphabet is more than a hundred letters.
const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZäöüßÄÖÜàâçéèêëîïôùûñ" +
	"абвгдежзийклмнопрстуфхцчшщъыьэюяαβγδεζηθικλμνξοπρστυφχψω"

func TestSignsAreReadAsTheyWereWritten(t *testing.T) {
	for _, each := range []struct{ name, text, want string }{
		{"Latin", "Größe ß – „so“ … € ½ m² 5 µF", ""},
		{"of the east", "Dvořák Łódź Erdős Žižka", ""},
		{"Greek", "Ωμέγα", ""},
		{"Cyrillic", "Привет", ""},
		{"an accent written by itself", "Pru\u0308fbericht", "Prüfbericht"},
		{"a digit in a circle", "①", "1"},
		{"letters written as one", "ﬀ", "ff"},
		{"a narrow space", "10\u202f000\u2009km", "10 000 km"},
		{"a tab", "one\ttwo", "one    two"},
		{"more letters than a table of them holds at once", alphabet, ""},
		{"an emoji", "👍 gut", ""},
		{"a sign no font of these has", "漢字 und ✓", ""},
	} {
		if each.want == "" {
			each.want = each.text
		}

		// The longest of them goes on under itself, and none has a line break.
		file, _ := written(t, Options{}, say(each.text))
		if got := strings.ReplaceAll(file.Text(), "\n", ""); got != each.want {
			t.Errorf("%s: %q reads %q, not %q", each.name, each.text, got, each.want)
		}
	}
}

func TestASignNoFontHasIsAnEmptyBox(t *testing.T) {
	file, _ := written(t, Options{}, say("a👍👍b"))

	words := file.Pages[0].Words
	if len(words) != 3 || words[1].Text != "👍👍" {
		t.Fatalf("it is drawn as %+v", words)
	}

	if box := wideOf(t, "漢"); box == 0 || !near(words[1].Wide, 2*box) || !near(words[2].X, words[1].X+words[1].Wide) {
		t.Errorf("two boxes are %v wide, one %v", words[1].Wide, box)
	}
}

func TestWhatIsThereToBeObeyedIsNotDrawn(t *testing.T) {
	// Where a word may be divided, a direction, a joined emoji's joint, the choice of
	// one of its pictures, and what a machine left behind.
	const text = "Ka\u00adbel \u202eabc\u202c 👩\u200d💻\ufe0f a\x07b\x00c"

	file, _ := written(t, Options{}, say(text))
	if got, want := file.Text(), "Kabel abc 👩💻 abc"; got != want {
		t.Errorf("it reads %q, not %q", got, want)
	}
}

func TestAFileCarriesTheLettersItUsesAndNoOthers(t *testing.T) {
	made, err := New(Options{MaxPages: 1})
	if err != nil {
		t.Fatal(err)
	}

	made.Add(say("Prüfbericht für den Beamer"), Paragraph{Words: []Words{{Text: "fett", Look: Look{Bold: true}}}})

	for i, file := range map[int][]byte{0: goregular.TTF, boldFace: gobold.TTF} {
		hand := (*made.hands)[i]

		small, err := subset(file, hand.used)
		if err != nil {
			t.Fatal(err)
		}

		before, after := parts(t, file), parts(t, small)
		for id := range len(after) - 1 {
			drawn := len(after[id]) > 0

			_, used := hand.used[uint16(id)]
			if (used || id == 0) && !bytes.Equal(trimmed(after[id]), trimmed(before[id])) {
				t.Errorf("letter %d of %s is not drawn as in its font", id, hand.name)
			}

			if drawn && !used && id != 0 && !partOfAUsedOne(before, hand.used, id) {
				t.Errorf("letter %d of %s is there and used by nothing", id, hand.name)
			}
		}

		if len(small) > len(file)/3 {
			t.Errorf("%s takes %d of its %d bytes", hand.name, len(small), len(file))
		}

		if sum := sumOf(small); sum != 0xB1B0AFBA {
			t.Errorf("%s adds up to %x", hand.name, sum)
		}
	}
}

// parts are the outlines of a font file, by the numbers of its letters.
func parts(t *testing.T, file []byte) [][]byte {
	t.Helper()

	tables, err := tablesOf(file)
	if err != nil {
		t.Fatal(err)
	}

	var made [][]byte

	short := binary.BigEndian.Uint16(tables["head"][50:]) == 0
	place := func(id int) uint32 {
		if short {
			return 2 * uint32(binary.BigEndian.Uint16(tables["loca"][2*id:]))
		}

		return binary.BigEndian.Uint32(tables["loca"][4*id:])
	}

	for id := range int(binary.BigEndian.Uint16(tables["maxp"][4:])) {
		made = append(made, tables["glyf"][place(id):place(id+1)])
	}

	return made
}

// trimmed is an outline without what fills it up to whole words.
func trimmed(outline []byte) []byte { return bytes.TrimRight(outline, "\x00") }

func partOfAUsedOne(outlines [][]byte, used map[uint16]rune, id int) bool {
	for each := range used {
		if slices.Contains(partsOf(outlines[each]), id) {
			return true
		}
	}

	return false
}

func TestALetterPutTogetherFromOthersHasThemWithIt(t *testing.T) {
	made, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}

	// None of the Go fonts' own letters are, so one is made of two that are there.
	hand := (*made.hands)[0]
	a, dots := hand.letters("a")[0].id, hand.letters(":")[0].id

	tables, err := tablesOf(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}

	outlines := parts(t, goregular.TTF)
	whole := []byte{0xFF, 0xFF, 0, 0, 0, 0, 0, 0, 0, 0}

	for i, id := range []uint16{a, dots} {
		says := uint16(partWords)
		if i == 0 {
			says |= partMore
		}

		whole = binary.BigEndian.AppendUint16(whole, says)
		whole = binary.BigEndian.AppendUint16(whole, id)
		whole = append(whole, 0, 0, 0, 0)
	}

	const own = 5

	outlines[own] = whole
	tables["glyf"], tables["loca"] = nil, nil

	for _, each := range outlines {
		tables["loca"] = binary.BigEndian.AppendUint32(tables["loca"], uint32(len(tables["glyf"])))
		tables["glyf"] = padded(append(tables["glyf"], each...))
	}

	tables["loca"] = binary.BigEndian.AppendUint32(tables["loca"], uint32(len(tables["glyf"])))
	head := slices.Clone(tables["head"])
	binary.BigEndian.PutUint16(head[50:], 1)
	tables["head"] = head

	small, err := subset(fontFile(tables), map[uint16]rune{own: 'x'})
	if err != nil {
		t.Fatal(err)
	}

	var there []int

	for id, each := range parts(t, small) {
		if len(each) > 0 {
			there = append(there, id)
		}
	}

	if want := []int{0, own, int(dots), int(a)}; !slices.Equal(there, want) {
		t.Errorf("it has the outlines %v, not %v", there, want)
	}
}

func TestTheScalesOfAPartAreReadPast(t *testing.T) {
	part := func(says uint16, id uint16, more int) []byte {
		out := binary.BigEndian.AppendUint16(nil, says)
		out = binary.BigEndian.AppendUint16(out, id)

		return append(out, make([]byte, more)...)
	}

	whole := []byte{0xFF, 0xFF, 0, 0, 0, 0, 0, 0, 0, 0}
	whole = append(whole, part(partMore, 11, 2)...)
	whole = append(whole, part(partMore|partWords|partScale, 12, 6)...)
	whole = append(whole, part(partMore|partTwoScale, 13, 6)...)
	whole = append(whole, part(partMore|partWords|partMatrix, 14, 12)...)
	whole = append(whole, part(0, 15, 2)...)
	whole = append(whole, part(0, 99, 2)...)

	if got := partsOf(whole); !slices.Equal(got, []int{11, 12, 13, 14, 15}) {
		t.Errorf("it is put together from %v", got)
	}
}

func TestABrokenFontIsRefused(t *testing.T) {
	short := slices.Clone(goregular.TTF)
	binary.BigEndian.PutUint32(short[12+12:], 1<<31)

	for name, file := range map[string][]byte{
		"nothing": nil, "a header alone": goregular.TTF[:12], "half a file": goregular.TTF[:len(goregular.TTF)/2], "a table longer than its file": short,
	} {
		if _, err := subset(file, map[uint16]rune{3: ' '}); err == nil {
			t.Errorf("%s was taken for a font", name)
		}
	}

	if _, err := subset(goregular.TTF, map[uint16]rune{60000: 'x'}); err == nil {
		t.Error("a letter the font has not was taken")
	}
}

func TestAnAddressIsWrittenInPlainSigns(t *testing.T) {
	for link, want := range map[string]string{
		"https://example.com/a?b=1&c=(2)": `(https://example.com/a?b=1&c=\(2\))`,
		"https://example.com/ü ö":         "(https://example.com/%C3%BC%20%C3%B6)",
		`a\b`:                             `(a\\b)`,
		"line\nend":                       "(line%0Aend)",
	} {
		if got := address(link); got != want {
			t.Errorf("%q is written %s, not %s", link, got, want)
		}
	}
}

func TestALengthIsWrittenShort(t *testing.T) {
	for length, want := range map[float64]string{
		0: "0", 12: "12", 12.5: "12.5", 12.3456: "12.35", -0.001: "0", -4.2: "-4.2", 1e6: "1000000",
	} {
		if got := number(length); got != want {
			t.Errorf("%v is written %s, not %s", length, got, want)
		}
	}
}

func TestEveryColourIsDrawnAsItIs(t *testing.T) {
	for light := range 256 {
		const digits = "0123456789abcdef"

		shade := "#" + strings.Repeat(string([]byte{digits[light/16], digits[light%16]}), 3)

		file, _ := written(t, Options{}, Paragraph{Words: []Words{{Text: "x", Look: Look{Color: Color(shade)}}}})
		if got := file.Pages[0].Words[0].Color; got != shade {
			t.Errorf("%s is drawn %s", shade, got)
		}
	}

	for _, none := range []Color{"", "#", "red", "#12345", "#1234567", "#zzzzzz"} {
		file, _ := written(t, Options{}, Paragraph{Words: []Words{{Text: "x", Look: Look{Color: none}}}})
		if got := file.Pages[0].Words[0].Color; got != "#000000" {
			t.Errorf("%q is drawn %s", none, got)
		}
	}
}
