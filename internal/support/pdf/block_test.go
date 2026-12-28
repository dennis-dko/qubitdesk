package pdf

import (
	"slices"
	"strings"
	"testing"
)

func TestABoxHasItsGroundAndItsBarAroundItsWords(t *testing.T) {
	file, _ := written(t, Options{}, Box{
		Blocks: []Block{say("one\ntwo")}, Ground: "#f2f4f7", Bar: "#d0d5dd", Room: Room{Top: 6, Right: 9, Bottom: 7, Left: 10},
	}, say("under it"))
	onThePage(t, file)

	page := file.Pages[0]
	ground, bar := page.Grounds[0], page.Grounds[1]

	if !near(ground.X, side) || !near(ground.Y, headTop) || !near(ground.Wide, page.Wide-2*side) || !near(ground.High, 6+2*textSize*leading+7) || ground.Color != "#f2f4f7" {
		t.Errorf("the ground is %+v", ground)
	}

	if !near(bar.X, side) || !near(bar.Wide, barWide) || !near(bar.High, ground.High) || bar.Color != "#d0d5dd" {
		t.Errorf("the bar is %+v", bar)
	}

	if one := page.Words[0]; !near(one.X, side+10) || !near(one.Y, headTop+6+textSize*lineUp) {
		t.Errorf("its words begin at %v, %v", one.X, one.Y)
	}

	if after := page.Words[2]; !near(after.Y, headTop+ground.High+textSize*lineUp) {
		t.Errorf("what follows stands at %v", after.Y)
	}
}

func TestABoxGoesOnWithItsGroundOnTheNextPage(t *testing.T) {
	file, _ := written(t, Options{}, Box{
		Blocks: []Block{say(strings.TrimSpace(strings.Repeat("line\n", 60)))}, Ground: "#f2f4f7", Room: Room{Top: 6, Bottom: 6, Left: 9},
	})
	onThePage(t, file)

	if len(file.Pages) != 2 {
		t.Fatalf("sixty lines take %d pages", len(file.Pages))
	}

	for i, many := range []int{48, 12} {
		page := file.Pages[i]
		if len(page.Words) != many || !near(page.Grounds[0].Y, headTop) || !near(page.Grounds[0].High, float64(many)*textSize*leading+12) {
			t.Errorf("page %d has %d lines on %+v", i+1, len(page.Words), page.Grounds[0])
		}
	}
}

func TestALineAcrossIsAsWideAsThePage(t *testing.T) {
	file, _ := written(t, Options{}, say("one"), Rule{Color: "#d0d5dd", Over: 8, Under: 10}, say("two"))

	page := file.Pages[0]
	if one := page.Grounds[0]; !near(one.X, side) || !near(one.Wide, page.Wide-2*side) || one.High != hair || one.Color != "#d0d5dd" ||
		!near(one.Y, headTop+textSize*leading+8+hair/2) {
		t.Errorf("it is %+v", one)
	}

	if apart := page.Words[1].Y - page.Words[0].Y; !near(apart, textSize*leading+8+hair+10) {
		t.Errorf("the words around it stand %v apart", apart)
	}
}

func TestAHeadingStandsOnThePageOfWhatFollows(t *testing.T) {
	heading, listed := say("Heading"), List{Entries: []Entry{{Mark: "1.", Blocks: []Block{say("Heading")}}}}

	for _, each := range []struct {
		name    string
		heading Block
		before  int
		// page is the one the heading stands on.
		page   int
		follow Block
	}{
		{"where there is room for both", heading, 40, 0, say("first\nsecond")},
		{"where there is room for the first line", heading, 47, 0, say("first\nsecond")},
		{"where there is none", heading, 48, 1, say("first\nsecond")},
		{"where there is none for a box", heading, 47, 1, Box{Blocks: []Block{say("first")}, Room: Room{Top: 20}}},
		{"where it is an entry of a list", listed, 48, 1, say("first\nsecond")},
	} {
		file, _ := written(t, Options{}, Box{Blocks: []Block{
			say(strings.TrimSpace(strings.Repeat("line\n", each.before))), Together{Blocks: []Block{each.heading, Rule{Color: "#d0d5dd"}}}, each.follow,
		}})
		onThePage(t, file)

		for i, page := range file.Pages {
			if says := strings.Contains(page.Text(), "Heading"); says != (i == each.page) {
				t.Errorf("%s: the heading stands on page %d: %v", each.name, i+1, says)
			}

			if strings.HasSuffix(page.Text(), "Heading") {
				t.Errorf("%s: page %d ends under the heading", each.name, i+1)
			}
		}
	}
}

// TestWhatIsKeptTogetherStandsOnOnePage puts three lines where a page has room for them
// and what follows, for them alone, for two of them, and for one.
func TestWhatIsKeptTogetherStandsOnOnePage(t *testing.T) {
	kept := []Block{say("kept"), say("kept"), say("kept")}

	for name, together := range map[string]Block{
		"paragraphs": Together{Blocks: kept},
		"a box":      Together{Blocks: []Block{Box{Ground: "#f2f4f7", Blocks: kept}}},
		"a table":    Together{Blocks: []Block{Table{Rows: [][]Cell{{{Blocks: kept[:1]}}, {{Blocks: kept[:1]}}, {{Blocks: kept[:1]}}}}}},
		"a list":     Together{Blocks: []Block{List{Entries: []Entry{{Blocks: kept[:1]}, {Blocks: kept[1:]}}}}},
	} {
		for before, page := range map[int]int{44: 0, 46: 1, 47: 1, 48: 1} {
			file, _ := written(t, Options{}, Box{Blocks: []Block{
				say(strings.TrimSpace(strings.Repeat("line\n", before))), together, say("after"),
			}})
			onThePage(t, file)

			for i, on := range file.Pages {
				want := 0
				if i == page {
					want = 3
				}

				if got := strings.Count(on.Text(), "kept"); got != want || strings.Contains(on.Text(), "after") != (i == page) {
					t.Errorf("%s under %d lines: page %d says %q", name, before, i+1, on.Text())
				}
			}
		}
	}
}

func TestWhatIsKeptTogetherIsDividedWhereNoPageHoldsIt(t *testing.T) {
	long := say(strings.TrimSpace(strings.Repeat("line\n", 200)))

	for name, together := range map[string]Block{
		"a paragraph": long,
		"a box":       Box{Blocks: []Block{long}},
	} {
		file, _ := written(t, Options{}, say("before"), Together{Blocks: []Block{together}})

		if got := strings.Count(file.Text(), "line"); got != 200 {
			t.Errorf("%s: %d of 200 lines stand on %d pages", name, got, len(file.Pages))
		}

		if file.Pages[0].Text() != "before" || len(file.Pages) != 6 {
			t.Errorf("%s: the first of %d pages says %q", name, len(file.Pages), file.Pages[0].Text())
		}
	}
}

func TestTheEntriesOfAListStandBehindTheirMarks(t *testing.T) {
	file, _ := written(t, Options{}, List{Entries: []Entry{
		{Mark: "•", Blocks: []Block{say("one"), say("more of it")}},
		{Mark: "•", Blocks: []Block{say("two"), List{Entries: []Entry{{Mark: "◦", Blocks: []Block{say("within")}}}}}},
		{Mark: "•"},
	}}, List{Entries: []Entry{
		{Mark: "9.", Blocks: []Block{say("nine")}},
		{Mark: "10000.", Blocks: []Block{say("many")}},
	}}, say("after"))
	onThePage(t, file)

	want := []string{"• one", "more of it", "• two", "◦ within", "•", "9. nine", "10000. many", "after"}
	if got := lines(t, file); !slices.Equal(got, want) {
		t.Errorf("they say %q", got)
	}

	page := file.Pages[0]
	at := map[string]float64{}
	ends := map[string]float64{}

	for _, each := range page.Words {
		at[each.Text], ends[each.Text] = each.X-side, each.X-side+each.Wide
	}

	far := wideOf(t, "10000.") + marked
	for text, x := range map[string]float64{
		"one": indent, "more of it": indent, "two": indent, "within": 2 * indent, "nine": far, "many": far, "10000.": 0, "after": 0,
	} {
		if !near(at[text], x) {
			t.Errorf("%q stands %v in, not %v", text, at[text], x)
		}
	}

	// A mark stands beside what it marks, however wide it is.
	if !near(ends["•"], indent-marked) || !near(ends["◦"], 2*indent-marked) || !near(ends["9."], far-marked) {
		t.Errorf("the marks end at %v", ends)
	}
}

func TestAnEntryStandsOnThePageOfItsMark(t *testing.T) {
	// One of large letters, for which there may be no room where there is for its mark.
	large := Paragraph{Words: []Words{{Text: "large", Look: Look{Size: 30}}}}

	for before := 44; before < 50; before++ {
		file, _ := written(t, Options{}, Box{Blocks: []Block{
			say(strings.TrimSpace(strings.Repeat("line\n", before))), List{Entries: []Entry{{Mark: "•", Blocks: []Block{large}}}},
		}})
		onThePage(t, file)

		for i, page := range file.Pages {
			if marks, says := strings.Count(page.Text(), "•"), strings.Count(page.Text(), "large"); marks != says {
				t.Errorf("under %d lines: page %d has %d marks and %d entries", before, i+1, marks, says)
			}
		}
	}
}
