package pdf

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// cell is a cell of plain words.
func cell(text string) Cell { return Cell{Blocks: []Block{say(text)}} }

// rows are cells of plain words, a row to a line, divided by strokes.
func rows(said ...string) [][]Cell {
	var made [][]Cell

	for _, row := range said {
		var cells []Cell
		for each := range strings.SplitSeq(row, "|") {
			cells = append(cells, cell(each))
		}

		made = append(made, cells)
	}

	return made
}

// ruled is a table as they are shown: with lines around its cells.
func ruled(made [][]Cell) Table {
	return Table{Rows: made, Lines: "#d0d5dd", Room: Room{Top: 3, Right: 6, Bottom: 3, Left: 6}}
}

// standing says where each of the words of a page begins, from where the page does.
func standing(page pdftest.Page) map[string]string {
	at := map[string]string{}
	for _, each := range page.Words {
		at[each.Text] = fmt.Sprintf("%.1f,%.1f", each.X-side, each.Y-headTop-textSize*lineUp)
	}

	return at
}

func TestATablesColumnsAreAsWideAsTheirWords(t *testing.T) {
	file, _ := written(t, Options{}, ruled(rows("a|bbbb|c", "aaaa|b|cc")))
	onThePage(t, file)

	first, second := wideOf(t, "aaaa")+12, wideOf(t, "bbbb")+12
	at := standing(file.Pages[0])

	for text, want := range map[string]string{
		"a":    "6.0,3.0",
		"bbbb": fmt.Sprintf("%.1f,3.0", first+6),
		"c":    fmt.Sprintf("%.1f,3.0", first+second+6),
		"aaaa": "6.0,23.0",
		"b":    fmt.Sprintf("%.1f,23.0", first+6),
		"cc":   fmt.Sprintf("%.1f,23.0", first+second+6),
	} {
		if at[text] != want {
			t.Errorf("%q stands at %s, not %s", text, at[text], want)
		}
	}
}

func TestATableTooWideForThePageFoldsItsLongColumnsAlone(t *testing.T) {
	long := strings.Repeat("The cable in the small room is loose again. ", 10)

	file, _ := written(t, Options{}, ruled(rows("in order|"+long+"|a little more", "x|"+long+"|"+long)))
	onThePage(t, file)

	text := file.Text()
	if !strings.Contains(text, "in order") || strings.Contains(text, "in\n") {
		t.Errorf("a short column was folded for a long one:\n%s", text)
	}

	page := file.Pages[0]
	reach := 0.0

	for _, each := range page.Grounds {
		reach = max(reach, each.X+each.Wide)
	}

	if !near(reach, page.Wide-side+hair) {
		t.Errorf("the table reaches to %v of %v", reach, page.Wide-side)
	}

	// The two long ones are as wide as each other.
	first := wideOf(t, "in order") + 12
	each := (page.Wide - 2*side - first) / 2

	for _, one := range page.Words {
		if at := one.X - side; !near(at, 6) && !near(at, first+6) && !near(at, first+each+6) {
			t.Errorf("%q stands at %v, in none of the columns", one.Text, at)
		}
	}
}

func TestATableOfEndlessWordsStaysOnThePage(t *testing.T) {
	endless := strings.Repeat("endless", 40)

	beside, _ := written(t, Options{}, ruled(rows(endless+"|short")))
	if !strings.Contains(beside.Text(), "short") {
		t.Errorf("a short word is divided beside an endless one: %q", beside.Text())
	}

	for _, said := range [][]string{
		{endless + "|short", "a|b"},
		{endless + "|" + endless + "|" + endless},
		{strings.TrimSuffix(strings.Repeat(endless+"|", 12), "|")},
		{strings.TrimSuffix(strings.Repeat("word|", 60), "|")},
	} {
		file, _ := written(t, Options{}, ruled(rows(said...)))

		page := file.Pages[0]
		for _, each := range page.Grounds {
			if each.X+each.Wide > page.Wide-side+hair+0.05 {
				t.Errorf("a table of %d columns reaches to %v of %v", strings.Count(said[0], "|")+1, each.X+each.Wide, page.Wide-side)

				break
			}
		}
	}
}

func TestColumnsByTheirSharesStandWhereTheyStand(t *testing.T) {
	made := func(first string) map[string]string {
		file, _ := written(t, Options{}, Table{Shares: []float64{1, 2, 1}, Rows: rows(first + "|two|three")})
		onThePage(t, file)

		if len(file.Pages[0].Grounds) != 1 {
			t.Errorf("a table without lines draws %d", len(file.Pages[0].Grounds)-1)
		}

		return standing(file.Pages[0])
	}

	wide := PaperCalled("A4").Wide - 2*side

	for _, first := range []string{"x", "a longer one"} {
		at := made(first)
		if at[first] != "0.0,0.0" || at["two"] != fmt.Sprintf("%.1f,0.0", wide/4) || at["three"] != fmt.Sprintf("%.1f,0.0", wide*3/4) {
			t.Errorf("beside %q the others stand at %v", first, at)
		}
	}
}

func TestACellOverSeveralHasTheRoomOfAll(t *testing.T) {
	file, _ := written(t, Options{}, ruled([][]Cell{
		{{Blocks: []Block{say("tall")}, Rows: 2, Ground: "#c8f0d5"}, cell("one"), cell("two")},
		{{Blocks: []Block{say("over both of them")}, Columns: 2, Ground: "#f2f4f7"}},
		{cell("a"), cell("b"), {Blocks: []Block{say("beyond")}, Rows: 9}},
	}))
	onThePage(t, file)

	page := file.Pages[0]
	at := standing(page)

	first := wideOf(t, "tall") + 12
	if at["tall"] != "6.0,3.0" || at["over both of them"] != fmt.Sprintf("%.1f,23.0", first+6) || at["a"] != "6.0,43.0" {
		t.Errorf("they stand at %v", at)
	}

	both := wideOf(t, "over both of them") + 12
	for _, each := range page.Grounds {
		if each.Color == "#f2f4f7" && (!near(each.X, side+first) || !near(each.Wide, both) || !near(each.High, 20)) {
			t.Errorf("what is behind the cell over both is %+v", each)
		}

		if each.Color == "#c8f0d5" && (!near(each.X, side) || !near(each.Wide, first) || !near(each.High, 40)) {
			t.Errorf("what is behind the cell over two rows is %+v", each)
		}

		if each.Y+each.High > headTop+60+hair+0.02 {
			t.Errorf("a cell of more rows than there are reaches to %v", each.Y+each.High-headTop)
		}
	}
}

func TestACellEndsWhereAnotherReachesIntoItsRow(t *testing.T) {
	// The second row says that it covers both columns, and the second of them is the
	// first row's yet.
	file, _ := written(t, Options{}, ruled([][]Cell{
		{cell("a"), {Blocks: []Block{say("b\nb\nb\nb")}, Rows: 3}},
		{{Blocks: []Block{say("over both")}, Columns: 2}},
		{cell("c"), cell("d")},
	}))
	onThePage(t, file)

	first, second := wideOf(t, "over both")+12, wideOf(t, "b")+12
	at := standing(file.Pages[0])

	if at["over both"] != "6.0,23.0" || at["d"] != fmt.Sprintf("%.1f,43.0", first+second+6) {
		t.Errorf("they stand at %v", at)
	}
}

func TestATallCellMakesItsLastRowAsHighAsItNeeds(t *testing.T) {
	file, _ := written(t, Options{}, ruled([][]Cell{
		{{Blocks: []Block{say("1\n2\n3\n4")}, Rows: 2}, cell("one")},
		{cell("two")},
		{cell("a"), cell("b")},
	}))
	onThePage(t, file)

	at := standing(file.Pages[0])
	if at["one"] != fmt.Sprintf("%.1f,3.0", wideOf(t, "1")+18) || !strings.HasSuffix(at["two"], ",23.0") || !strings.HasSuffix(at["a"], ",65.0") {
		t.Errorf("the rows stand at %v", at)
	}
}

func TestARowIsDividedOnlyWhereNoPageHoldsIt(t *testing.T) {
	short, long := strings.TrimSpace(strings.Repeat("x\n", 20)), strings.TrimSpace(strings.Repeat("y\n", 70))

	file, _ := written(t, Options{}, ruled(rows("one|"+short, "two|"+short, "three|"+short, "four|"+long)))
	onThePage(t, file)

	var got []string

	for _, page := range file.Pages {
		got = append(got, fmt.Sprintf("%d %d", strings.Count(page.Text(), "x"), strings.Count(page.Text(), "y")))
	}

	// Two rows of twenty lines stand on a page. The third begins the next one, which
	// has room for some of the last, and that is longer than any page.
	if want := []string{"40 0", "20 28", "0 42"}; !slices.Equal(got, want) {
		t.Errorf("the pages hold %q, not %q", got, want)
	}

	for i, name := range []string{"one\t", "three\t", ""} {
		if !strings.HasPrefix(file.Pages[i].Text(), name) {
			t.Errorf("page %d begins with %.20q", i+1, file.Pages[i].Text())
		}
	}
}

func TestACellThatReachesOverAPageGoesOnThere(t *testing.T) {
	made := [][]Cell{{{Blocks: []Block{say(strings.TrimSpace(strings.Repeat("tall\n", 60)))}, Rows: 60}, cell("row 1")}}
	for i := 2; i <= 60; i++ {
		made = append(made, []Cell{cell(fmt.Sprintf("row %d", i))})
	}

	file, _ := written(t, Options{}, ruled(made))
	onThePage(t, file)

	if tall, others := strings.Count(file.Text(), "tall"), strings.Count(file.Text(), "row "); tall != 60 || others != 60 {
		t.Errorf("%d and %d of sixty lines are there", tall, others)
	}

	for i, page := range file.Pages {
		// The lines around the cells are closed at the end of a page and begun again
		// on the next.
		top, bottom := false, 0.0
		for _, each := range page.Grounds {
			top = top || near(each.Y, headTop) && each.Wide > 20
			bottom = max(bottom, each.Y+each.High)
		}

		if !top || bottom > page.High-edge-footHigh-footOff+1 {
			t.Errorf("page %d: the table begins at its top: %v, and ends at %v", i+1, top, bottom)
		}
	}
}

func TestATableOfNothingIsNothing(t *testing.T) {
	for _, each := range []Table{{}, {Rows: [][]Cell{}}, {Rows: [][]Cell{{}, {}}}} {
		file, _ := written(t, Options{}, each, say("after"))

		if got := lines(t, file); !slices.Equal(got, []string{"after"}) {
			t.Errorf("it says %q", got)
		}
	}
}
