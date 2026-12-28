package pdf

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// lines are what a file's only page says, line for line.
func lines(t *testing.T, file pdftest.File) []string {
	t.Helper()

	if len(file.Pages) != 1 {
		t.Fatalf("it has %d pages", len(file.Pages))
	}

	return strings.Split(file.Text(), "\n")
}

// inARoom is a block with no more room than that.
func inARoom(wide float64, blocks ...Block) Block {
	return Box{Blocks: blocks, Room: Room{Right: PaperCalled("A4").Wide - 2*side - wide}}
}

func TestWordsGoOnUnderOneAnotherWhereALineEnds(t *testing.T) {
	text := strings.Repeat("The cable in the small room is loose again. ", 40)

	file, _ := written(t, Options{}, say(text))
	onThePage(t, file)

	said := lines(t, file)
	if len(said) < 10 {
		t.Fatalf("a long text takes %d lines", len(said))
	}

	for i, line := range said {
		if strings.HasPrefix(line, " ") || strings.HasSuffix(line, " ") {
			t.Errorf("line %d begins or ends with a space: %q", i+1, line)
		}
	}

	if got := strings.Join(said, " "); got != strings.TrimSpace(text) {
		t.Errorf("it says %q", got)
	}

	// Every line but the last is as full as it can be: the next word had no room.
	words := file.Pages[0].Words
	for i := range len(words) - 1 {
		next, _, _ := strings.Cut(words[i+1].Text, " ")
		if room := file.Pages[0].Wide - side - words[i].X - words[i].Wide; room > wideOf(t, " "+next) {
			t.Errorf("line %d has %v left, enough for %q", i+1, room, next)
		}
	}
}

// wideOf is how wide words stand in the size of a document's own.
func wideOf(t *testing.T, text string) float64 {
	t.Helper()

	made, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}

	_, wide := say(text).measure(made.hands)

	return wide
}

func TestWhereALineMayEnd(t *testing.T) {
	for _, each := range []struct {
		name, text string
		// fits is what there is just room for on a line.
		fits string
		want []string
	}{
		{"at a space", "one two three", "one two", []string{"one two", "three"}},
		{"behind a hyphen", "an E-Mail came", "an E-", []string{"an E-", "Mail", "came"}},
		{"behind a stroke", "read and/or write", "read and/", []string{"read and/", "or write"}},
		{"behind a dash between words", "loose–again", "loose–", []string{"loose–", "again"}},
		{"not between a minus and its number", "at -5 on", "at -", []string{"at", "-5", "on"}},
		{"not within a number", "at 2026-12-28 again", "at 2026-12-2", []string{"at", "2026-12-28", "again"}},
		{"not at the space that holds words together", "far 10\u00a0km", "far 10\u00a0", []string{"far", "10\u00a0km"}},
		{"in a word longer than a line", "aaaaaaaaaa", "aaaa", []string{"aaaa", "aaaa", "aa"}},
		{"in such a word, but not before it", "b aaaaaaaaaa", "aaaa", []string{"b", "aaaa", "aaaa", "aa"}},
		{"nor behind the spaces before it", " aaaaaaaaaa", " aaaa", []string{" aaaa", "aaaa", "aa"}},
		{"behind more spaces than a line holds", strings.Repeat(" ", 60) + "aa", "aaaa", []string{"aa"}},
		{"with what follows on its last line", "aaaaaaaaaa b", "aaaa", []string{"aaaa", "aaaa", "aa b"}},
		{"where it is said", "one\ntwo three", "one two three", []string{"one", "two three"}},
		{"where it is said twice", "one\n\ntwo", "one two", []string{"one", "two"}},
	} {
		file, _ := written(t, Options{}, inARoom(wideOf(t, each.fits)+0.1, say(each.text)))

		if got := lines(t, file); !slices.Equal(got, each.want) {
			t.Errorf("%s: %q, not %q", each.name, got, each.want)
		}
	}
}

func TestALineMayEndAtAPicture(t *testing.T) {
	// There is room for the words on either side of it with half of the picture.
	room := wideOf(t, "so loose") + 15

	file, made := written(t, Options{}, inARoom(room, Paragraph{Words: []Words{{Text: "so loose"}, {Picture: aPicture(t, 40, 40)}, {Text: "again"}}}))
	onThePage(t, file)

	if got := lines(t, file); !slices.Equal(got, []string{"so loose", "again"}) {
		t.Errorf("around the picture it says %q", got)
	}

	words, picture := file.Pages[0].Words, file.Pages[0].Pictures[0]
	if !near(picture.X, side) || words[0].Y > picture.Y || !near(words[1].X, side) || words[1].Y < picture.Y+picture.High {
		t.Errorf("the words stand at %+v, the picture at %+v", words, picture)
	}

	least, _ := Paragraph{Words: []Words{{Text: "loose"}, {Picture: aPicture(t, 20, 20)}, {Text: "again"}}}.measure(made.hands)
	if want := max(wideOf(t, "loose"), wideOf(t, "again")); !near(least, want) {
		t.Errorf("they can do with %v, not %v", least, want)
	}
}

func TestALetterLargerThanAPageIsDrawnAllTheSame(t *testing.T) {
	file, made := written(t, Options{MaxPages: 5}, Paragraph{Words: []Words{{Text: "x", Look: Look{Size: 2000}}}}, say("after"))

	if len(file.Pages) != 2 || made.Full() || file.Text() != "x\nafter" {
		t.Errorf("%d pages say %q", len(file.Pages), file.Text())
	}
}

func TestAnEmptyLineIsALine(t *testing.T) {
	const line = textSize * leading

	for _, each := range []struct {
		name  string
		block Block
		want  float64
	}{
		{"no words", Paragraph{}, line},
		{"an empty text", say(""), line},
		{"a line break alone", say("\n"), 2 * line},
		{"a line break at the end", say("one\n"), 2 * line},
		{"an empty line between two", say("one\n\ntwo"), 3 * line},
	} {
		file, _ := written(t, Options{}, each.block, say("under it"))

		words := file.Pages[0].Words
		if got := words[len(words)-1].Y - headTop - textSize*lineUp; !near(got, each.want) {
			t.Errorf("%s: what follows stands %v under where it began, not %v", each.name, got, each.want)
		}
	}
}

func TestLinesStandAtTheSideTheyAreAskedTo(t *testing.T) {
	text := strings.Repeat("The cable in the small room is loose again. ", 8) + "End."

	for _, each := range []struct {
		name        string
		align       Align
		left, right bool
	}{
		{"left", 0, true, false},
		{"right", Right, false, true},
		{"middle", Center, false, false},
		{"both", Justified, true, true},
	} {
		file, _ := written(t, Options{}, Paragraph{Align: each.align, Words: []Words{{Text: text}}})
		onThePage(t, file)

		page := file.Pages[0]
		begins, ends := map[float64]float64{}, map[float64]float64{}

		for _, one := range page.Words {
			if strings.TrimSpace(one.Text) == "" {
				continue
			}

			if from, has := begins[one.Y]; !has || one.X < from {
				begins[one.Y] = one.X
			}

			ends[one.Y] = max(ends[one.Y], one.X+one.Wide)
		}

		last := 0.0
		for y := range begins {
			last = max(last, y)
		}

		for y, from := range begins {
			left, right := near(from, side), near(ends[y], page.Wide-side)

			switch {
			case each.align == Justified && y == last:
				// The words of the last line are not set apart.
				right = !right
			case each.align == Center:
				if !near(from-side, page.Wide-side-ends[y]) {
					t.Errorf("a line in the middle has %v left of it and %v right", from-side, page.Wide-side-ends[y])
				}

				continue
			}

			if left != each.left || each.right && !right {
				t.Errorf("%s: the line at %v goes from %v to %v", each.name, y, from, ends[y])
			}
		}
	}
}

func TestALineUnderWordsSetApartGoesOnBetweenThem(t *testing.T) {
	file, _ := written(t, Options{}, Paragraph{Align: Justified, Words: []Words{
		{Text: strings.Repeat("The cable in the small room is loose again. ", 5), Look: Look{Underline: true}},
	}})

	page := file.Pages[0]
	reach := map[float64]float64{}

	for _, each := range page.Grounds {
		from, drawn := reach[each.Y]
		if !drawn {
			from = side
		}

		if each.High < hair*2 && each.Y > headTop && !near(each.X, from) {
			t.Errorf("the line under the words ends at %v and goes on at %v", from, each.X)
		}

		reach[each.Y] = each.X + each.Wide
	}
}

func TestWordsLookAsTheyAreAskedTo(t *testing.T) {
	file, _ := written(t, Options{}, Paragraph{Words: []Words{
		{Text: "plain "},
		{Text: "bold ", Look: Look{Bold: true}},
		{Text: "italic ", Look: Look{Italic: true}},
		{Text: "both ", Look: Look{Bold: true, Italic: true}},
		{Text: "fixed ", Look: Look{Fixed: true}},
		{Text: "large ", Look: Look{Size: 20, Color: "#175cd3"}},
		{Text: "raised ", Look: Look{Raised: true}},
		{Text: "lowered ", Look: Look{Lowered: true}},
		{Text: "marked ", Look: Look{Ground: "#fdf0a8"}},
		{Text: "under ", Look: Look{Underline: true, Color: "#b42318"}},
		{Text: "struck", Look: Look{Strike: true}},
	}})

	page := file.Pages[0]
	line := page.Words[0].Y

	for i, want := range []struct {
		font, color string
		size, under float64
	}{
		{"GoRegular", "#000000", 10, 0},
		{"Go-Bold", "#000000", 10, 0},
		{"Go-Italic", "#000000", 10, 0},
		{"Go-BoldItalic", "#000000", 10, 0},
		{"GoMono", "#000000", 10, 0},
		{"GoRegular", "#175cd3", 20, 0},
		{"GoRegular", "#000000", 7.2, -3.6},
		{"GoRegular", "#000000", 7.2, 1.6},
		{"GoRegular", "#000000", 10, 0},
		{"GoRegular", "#b42318", 10, 0},
		{"GoRegular", "#000000", 10, 0},
	} {
		got := page.Words[i]
		if _, font, _ := strings.Cut(got.Font, "+"); font != want.font || got.Color != want.color ||
			!near(got.Size, want.size) || !near(got.Y-line, want.under) {
			t.Errorf("%q is drawn in %s of %v in %s, %v under the line", got.Text, font, got.Size, got.Color, got.Y-line)
		}
	}

	marked, under, struck := page.Words[8], page.Words[9], page.Words[10]
	if len(page.Grounds) != 4 {
		t.Fatalf("beside the line under the head three things are filled: %+v", page.Grounds)
	}

	for i, each := range []struct {
		words    pdftest.Words
		color    string
		from, to float64
	}{
		{marked, "#fdf0a8", -9.44, 2.11},
		{under, "#b42318", 1.2, 1.76},
		{struck, "#000000", -2.7, -2.14},
	} {
		got := page.Grounds[i]
		if !near(got.X, each.words.X) || !near(got.Wide, each.words.Wide) || got.Color != each.color ||
			!near(got.Y-line, each.from) || !near(got.Y+got.High-line, each.to) {
			t.Errorf("%q has %+v beside it, from %v to %v of its line", each.words.Text, got, got.Y-line, got.Y+got.High-line)
		}
	}
}

func TestALineIsAsHighAsWhatStandsInIt(t *testing.T) {
	file, _ := written(t, Options{},
		Paragraph{Words: []Words{{Text: "small "}, {Text: "large", Look: Look{Size: 20}}}},
		Paragraph{Words: []Words{{Text: "beside "}, {Picture: aPicture(t, 80, 80)}, {Text: " a picture"}}},
		say("after"),
	)

	page := file.Pages[0]
	if first := page.Words[0].Y; !near(first, headTop+20*lineUp) {
		t.Errorf("the first line stands at %v", first)
	}

	picture, beside := page.Pictures[0], page.Words[2]
	if !near(picture.Y, headTop+20*leading) || !near(picture.Y+picture.High, beside.Y) || !near(picture.X, beside.X+beside.Wide) {
		t.Errorf("the picture stands at %v, %v and is %v high, the words at %v", picture.X, picture.Y, picture.High, beside.Y)
	}

	if after := page.Words[4].Y; !near(after, beside.Y+textSize*(leading-lineUp)+textSize*lineUp) {
		t.Errorf("what follows stands at %v", after)
	}

	onThePage(t, file)
}

func TestWordsGoOnBesideAPicture(t *testing.T) {
	text := strings.Repeat("The cable in the small room is loose again. ", 12)
	right := PaperCalled("A4").Wide - side

	for _, each := range []struct {
		name string
		side Side
	}{{"left", AtLeft}, {"right", AtRight}} {
		file, _ := written(t, Options{}, Paragraph{Words: []Words{{Picture: aPicture(t, 200, 100), Beside: each.side}, {Text: text}}})
		onThePage(t, file)

		page := file.Pages[0]
		picture := page.Pictures[0]

		if at := map[Side]float64{AtLeft: side, AtRight: right - 150}[each.side]; !near(picture.X, at) || !near(picture.Y, headTop) {
			t.Errorf("at the %s it stands at %v, %v", each.name, picture.X, picture.Y)
		}

		var beside, under int

		for _, one := range page.Words {
			from, to := side, right

			if one.Y-textSize*lineUp < picture.Y+picture.High+offUnder {
				beside++

				if each.side == AtLeft {
					from += 150 + offSide
				} else {
					to -= 150 + offSide
				}
			} else {
				under++
			}

			if !near(one.X, from) || one.X+one.Wide > to+0.02 {
				t.Errorf("at the %s a line stands from %v to %v, not from %v to %v", each.name, one.X, one.X+one.Wide, from, to)
			}
		}

		// Seventy-five points and what is free under them are the room of six lines.
		if beside != 6 || under == 0 {
			t.Errorf("at the %s %d lines stand beside it and %d under it", each.name, beside, under)
		}
	}
}

func TestPicturesStandBesideOneAnotherWhereThereIsRoom(t *testing.T) {
	place := func(x, y float64) string {
		return fmt.Sprintf("%d,%d", int(math.Round(x-side)), int(math.Round(y-headTop)))
	}

	at := func(files ...Words) []string {
		file, _ := written(t, Options{}, Box{Blocks: []Block{Paragraph{Words: files}, say("words")}})
		onThePage(t, file)

		var stand []string

		for _, each := range file.Pages[0].Pictures {
			stand = append(stand, place(each.X, each.Y))
		}

		words := file.Pages[0].Words[0]

		return append(stand, "words "+place(words.X, words.Y-textSize*lineUp))
	}

	wide := func(points float64, where Side) Words {
		return Words{Picture: aPicture(t, 100, 50), Width: points, Beside: where}
	}

	for _, each := range []struct {
		name  string
		words []Words
		want  []string
	}{
		{"two at the left", []Words{wide(100, AtLeft), wide(100, AtLeft)}, []string{"0,0", "110,0", "words 220,0"}},
		{"one at either side", []Words{wide(100, AtLeft), wide(100, AtRight)}, []string{"0,0", "382,0", "words 110,0"}},
		{"no room beside the first", []Words{wide(300, AtLeft), wide(200, AtRight)}, []string{"0,0", "282,154", "words 0,154"}},
		{"next to no room for words", []Words{wide(430, AtLeft)}, []string{"0,0", "words 0,219"}},
		{"as wide as the page", []Words{wide(481.88, AtRight)}, []string{"0,0", "words 0,245"}},
	} {
		if got := at(each.words...); !slices.Equal(got, each.want) {
			t.Errorf("%s: %v, not %v", each.name, got, each.want)
		}
	}
}

func TestAPictureInALineStandsUnderOneBesideItWithoutRoom(t *testing.T) {
	file, _ := written(t, Options{}, Paragraph{Words: []Words{
		{Picture: aPicture(t, 100, 50), Width: 300, Beside: AtLeft}, {Text: "beside "}, {Picture: aPicture(t, 100, 50), Width: 250},
	}})
	onThePage(t, file)

	first, second := file.Pages[0].Pictures[0], file.Pages[0].Pictures[1]
	if !near(second.X, side) || second.Y < first.Y+first.High {
		t.Errorf("the second stands at %v, %v", second.X, second.Y)
	}
}

func TestWordsAreAsWideAsTheyMeasure(t *testing.T) {
	made, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, each := range []struct {
		text        string
		least, most string
	}{
		{"one three two", "three", "one three two"},
		{"one two  ", "one", "one two"},
		{"an E-Mail", "Mail", "an E-Mail"},
		{"one\nthree two\nx", "three", "three two"},
		{"", "", ""},
	} {
		least, most := say(each.text).measure(made.hands)
		if math.Abs(least-wideOf(t, each.least)) > 0.001 || math.Abs(most-wideOf(t, each.most)) > 0.001 {
			t.Errorf("%q asks for %v to %v", each.text, least, most)
		}
	}
}

func TestALinkLeadsFromEveryLineOfItsWords(t *testing.T) {
	look := Look{Link: `https://example.com/a (b)\ü?x=1 2`}

	file, _ := written(t, Options{}, inARoom(wideOf(t, "see the long"), Paragraph{Words: []Words{
		{Text: "see "}, {Text: "the long words", Look: look}, {Text: " or "}, {Picture: aPicture(t, 40, 40), Look: look},
	}}), Paragraph{Words: []Words{{Picture: aPicture(t, 40, 40), Beside: AtRight, Look: look}, {Text: "beside"}}})

	page := file.Pages[0]
	if len(page.Links) != 4 {
		t.Fatalf("%d places lead somewhere", len(page.Links))
	}

	for _, each := range page.Links {
		if want := `https://example.com/a%20(b)\%C3%BC?x=1%202`; each.To != want {
			t.Errorf("a link leads to %s, not %s", each.To, want)
		}
	}

	first, second := page.Words[1], page.Words[2]
	for i, want := range []struct{ x, y, wide float64 }{
		{first.X, first.Y, first.Wide}, {second.X, second.Y, second.Wide},
	} {
		got := page.Links[i]
		if !near(got.X, want.x) || !near(got.Wide, want.wide) || got.Y > want.y-8 || got.Y+got.High < want.y {
			t.Errorf("link %d is at %+v, its words at %v, %v", i, got, want.x, want.y)
		}
	}

	for i, picture := range page.Pictures {
		got := page.Links[i+2]
		if !near(got.X, picture.X) || !near(got.Y, picture.Y) || !near(got.Wide, picture.Wide) || !near(got.High, picture.High) {
			t.Errorf("a picture at %+v leads somewhere from %+v", picture, got)
		}
	}
}
