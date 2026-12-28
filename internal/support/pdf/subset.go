package pdf

import (
	"encoding/binary"
	"errors"
	"maps"
	"slices"
)

// kept are the tables of a font file a PDF asks for, in the order a font has
// them: the outlines, how wide they stand, and what sharpens them on a screen.
// Everything else says what the PDF says itself - which sign an outline is, what
// the font is called.
var kept = []string{"cvt ", "fpgm", "glyf", "head", "hhea", "hmtx", "loca", "maxp", "prep"}

// errFont is a font file with a table missing or shorter than it says.
var errFont = errors.New("the font's file is broken")

// subset is a font file with the outlines of the used letters alone. The numbers
// of the letters stay what they were, so nothing else about the font changes.
func subset(file []byte, used map[uint16]rune) ([]byte, error) {
	tables, err := tablesOf(file)
	if err != nil {
		return nil, err
	}

	outlines, places, err := outlinesOf(tables, used)
	if err != nil {
		return nil, err
	}

	// The file says how it numbers the places its outlines begin at, two bytes
	// each or four.
	head := slices.Clone(tables["head"])
	binary.BigEndian.PutUint32(head[8:], 0)
	binary.BigEndian.PutUint16(head[50:], 1)

	tables["glyf"], tables["loca"], tables["head"] = outlines, places, head

	return fontFile(tables), nil
}

// tablesOf takes a font file apart into its tables.
func tablesOf(file []byte) (map[string][]byte, error) {
	const header, record = 12, 16

	if len(file) < header {
		return nil, errFont
	}

	tables := map[string][]byte{}

	for i := range int(binary.BigEndian.Uint16(file[4:])) {
		at := header + i*record
		if at+record > len(file) {
			return nil, errFont
		}

		from, long := uint64(binary.BigEndian.Uint32(file[at+8:])), uint64(binary.BigEndian.Uint32(file[at+12:]))
		if from+long > uint64(len(file)) {
			return nil, errFont
		}

		tables[string(file[at:at+4])] = file[from : from+long]
	}

	if len(tables["head"]) < 54 || len(tables["maxp"]) < 6 {
		return nil, errFont
	}

	return tables, nil
}

// outlinesOf are the outlines of the used letters, with those they are put
// together from - an ä is an a and two dots -, and where each begins: an unused
// one where the next one does, which says that there is nothing to it.
func outlinesOf(tables map[string][]byte, used map[uint16]rune) (outlines, places []byte, err error) {
	many := int(binary.BigEndian.Uint16(tables["maxp"][4:]))
	short := binary.BigEndian.Uint16(tables["head"][50:]) == 0

	outline := func(id int) ([]byte, error) {
		from, to := uint64(0), uint64(0)

		switch loca := tables["loca"]; {
		case id >= many:
			return nil, errFont
		case short && len(loca) >= 2*id+4:
			from, to = 2*uint64(binary.BigEndian.Uint16(loca[2*id:])), 2*uint64(binary.BigEndian.Uint16(loca[2*id+2:]))
		case !short && len(loca) >= 4*id+8:
			from, to = uint64(binary.BigEndian.Uint32(loca[4*id:])), uint64(binary.BigEndian.Uint32(loca[4*id+4:]))
		default:
			return nil, errFont
		}

		if from > to || to > uint64(len(tables["glyf"])) {
			return nil, errFont
		}

		return tables["glyf"][from:to], nil
	}

	needed := map[int]bool{0: true}
	for id := range used {
		needed[int(id)] = true
	}

	// What one is put together from is put after it, so the list grows as it is
	// walked.
	for open := slices.Collect(maps.Keys(needed)); len(open) > 0; open = open[1:] {
		drawn, err := outline(open[0])
		if err != nil {
			return nil, nil, err
		}

		for _, id := range partsOf(drawn) {
			if !needed[id] {
				needed[id] = true
				open = append(open, id)
			}
		}
	}

	for id := range many {
		places = binary.BigEndian.AppendUint32(places, uint32(len(outlines)))

		if !needed[id] {
			continue
		}

		drawn, err := outline(id)
		if err != nil {
			return nil, nil, err
		}

		outlines = padded(append(outlines, drawn...))
	}

	return outlines, binary.BigEndian.AppendUint32(places, uint32(len(outlines))), nil
}

// The bits an outline put together from others says about each of them, as far as
// they say how long its line is.
const (
	partWords    = 1 << 0
	partScale    = 1 << 3
	partMore     = 1 << 5
	partTwoScale = 1 << 6
	partMatrix   = 1 << 7
)

// partsOf are the outlines one is put together from; none for one drawn by
// itself, which says how many lines it has rather than fewer than none.
func partsOf(outline []byte) []int {
	if len(outline) < 10 || int16(binary.BigEndian.Uint16(outline)) >= 0 {
		return nil
	}

	var parts []int

	for at := 10; at+4 <= len(outline); {
		says := binary.BigEndian.Uint16(outline[at:])
		parts = append(parts, int(binary.BigEndian.Uint16(outline[at+2:])))

		at += 6
		if says&partWords != 0 {
			at += 2
		}

		switch {
		case says&partScale != 0:
			at += 2
		case says&partTwoScale != 0:
			at += 4
		case says&partMatrix != 0:
			at += 8
		}

		if says&partMore == 0 {
			break
		}
	}

	return parts
}

// fontFile puts the tables a PDF asks for together again as a file.
func fontFile(tables map[string][]byte) []byte {
	var there []string

	for _, name := range kept {
		if len(tables[name]) > 0 {
			there = append(there, name)
		}
	}

	// How the records are searched is written before them: by halves, from the
	// largest power of two among them.
	half, halves := 1, 0
	for half*2 <= len(there) {
		half, halves = half*2, halves+1
	}

	out := []byte{0, 1, 0, 0}
	for _, said := range []int{len(there), half * 16, halves, (len(there) - half) * 16} {
		out = binary.BigEndian.AppendUint16(out, uint16(said))
	}

	from, head := len(out)+16*len(there), 0
	for _, name := range there {
		table := tables[name]
		if name == "head" {
			head = from
		}

		out = append(out, name...)
		out = binary.BigEndian.AppendUint32(out, sumOf(table))
		out = binary.BigEndian.AppendUint32(out, uint32(from))
		out = binary.BigEndian.AppendUint32(out, uint32(len(table)))
		from += (len(table) + 3) / 4 * 4
	}

	for _, name := range there {
		out = padded(append(out, tables[name]...))
	}

	// The sum of the whole file comes to one number in every font.
	binary.BigEndian.PutUint32(out[head+8:], 0xB1B0AFBA-sumOf(out))

	return out
}

// padded is content filled up to whole words of four bytes, which every table
// and every outline begins at.
func padded(content []byte) []byte {
	for len(content)%4 != 0 {
		content = append(content, 0)
	}

	return content
}

// sumOf adds content up as a font file does, by words of four bytes.
func sumOf(content []byte) uint32 {
	var sum uint32

	for len(content) >= 4 {
		sum += binary.BigEndian.Uint32(content)
		content = content[4:]
	}

	if len(content) > 0 {
		sum += binary.BigEndian.Uint32(padded(slices.Clone(content)))
	}

	return sum
}
