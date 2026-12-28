package pdf

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// maker makes documents nobody would write, every word in them another one, to
// see that each stands on some page, once, and that they come in order.
type maker struct {
	*rand.Rand

	t *testing.T
	// tables says whether there may be any: a row divided between two pages has the
	// words of its cells on either, so that they come in no order.
	tables bool
	// cell says that what is made is a cell of one already, which holds no other.
	cell bool
	// said is how many words there are already, and pictures how many pictures.
	said, pictures int
}

// enough is how many words are enough of a document: some pages of them.
const enough = 1200

func (m *maker) blocks(deep int) []Block {
	if m.said > enough {
		return nil
	}

	var made []Block
	for range 1 + m.IntN(4) {
		made = append(made, m.block(deep))
	}

	return made
}

func (m *maker) block(deep int) Block {
	over, under := float64(m.IntN(3)*7), float64(m.IntN(3)*7)

	which := m.IntN(12)
	if deep > 3 {
		which = 0
	}

	if which >= 10 && m.tables && !m.cell {
		return m.table(deep)
	}

	switch which {
	case 1:
		return Box{Blocks: m.blocks(deep + 1), Ground: "#f2f4f7", Room: Room{Top: 5, Right: 8, Bottom: 5, Left: 8}, Over: over, Under: under}
	case 2:
		return Rule{Color: "#d0d5dd", Over: over, Under: under}
	case 3:
		return Together{Blocks: m.blocks(deep + 1)}
	case 4, 5:
		made := List{Over: over, Under: under}
		for range 1 + m.IntN(8) {
			made.Entries = append(made.Entries, Entry{Mark: "•", Blocks: m.blocks(deep + 1)})
		}

		return made
	default:
		return Paragraph{Words: m.words(), Align: Align(m.IntN(4)), Over: over, Under: under}
	}
}

func (m *maker) table(deep int) Block {
	made := Table{Lines: "#d0d5dd", Room: Room{Top: 3, Right: 6, Bottom: 3, Left: 6}}
	columns := 1 + m.IntN(4)

	m.cell = true
	defer func() { m.cell = false }()

	for range 1 + m.IntN(12) {
		var row []Cell
		for range columns {
			one := Cell{Blocks: m.blocks(deep + 2)}
			if m.IntN(8) == 0 {
				one.Rows = m.IntN(4)
			}

			if m.IntN(12) == 0 {
				one.Columns = m.IntN(3)
			}

			row = append(row, one)
		}

		made.Rows = append(made.Rows, row)
	}

	return made
}

func (m *maker) words() []Words {
	var made []Words

	for range m.IntN(5) {
		if m.IntN(6) == 0 {
			m.pictures++

			made = append(made, Words{
				Picture: aPicture(m.t, 1+m.IntN(40), 1+m.IntN(40)), Width: float64(m.IntN(700)), Beside: Side(m.IntN(3)),
			})

			continue
		}

		var text strings.Builder

		for range m.IntN(60) {
			m.said++

			fmt.Fprintf(&text, "w%d%s", m.said, []string{" ", " ", " ", " ", "\n", "  "}[m.IntN(6)])
		}

		made = append(made, Words{Text: text.String(), Look: Look{Size: []float64{0, 0, 0, 16, 7}[m.IntN(5)], Bold: m.IntN(4) == 0}})
	}

	return made
}

func TestNothingIsLostWhereAPageEnds(t *testing.T) {
	for seed := range uint64(200) {
		m := &maker{Rand: rand.New(rand.NewPCG(seed, 7)), t: t, tables: seed%2 == 1}

		var blocks []Block
		for range 1 + m.IntN(5) {
			blocks = append(blocks, m.blocks(0)...)
		}

		file, made := written(t, Options{MaxPages: 5000}, blocks...)
		if made.Full() {
			t.Fatalf("document %d takes %d pages", seed, len(file.Pages))
		}

		onThePage(t, file)

		if got, want := m.signs(file.Text()), m.signs(every(m.said)); got != want {
			t.Errorf("document %d of %d words says something else", seed, m.said)
		}

		pictures := 0
		for _, page := range file.Pages {
			pictures += len(page.Pictures)
		}

		if pictures != m.pictures {
			t.Errorf("document %d: %d pictures were shown and %d are there", seed, m.pictures, pictures)
		}

		if t.Failed() {
			return
		}
	}
}

// signs are the signs of a text that are seen and no mark of a list, in the order
// they come in - or in one of their own where there are tables, which tells one lost
// or drawn twice all the same.
func (m *maker) signs(text string) string {
	seen := []rune(strings.Join(strings.FieldsFunc(text, func(sign rune) bool { return strings.ContainsRune(" \n\t•", sign) }), ""))

	if m.tables {
		slices.Sort(seen)
	}

	return string(seen)
}

// every is what a document of so many words says.
func every(many int) string {
	var made strings.Builder
	for i := range many {
		fmt.Fprintf(&made, "w%d ", i+1)
	}

	return made.String()
}
