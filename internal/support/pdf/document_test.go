package pdf

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// written writes a document of these blocks and reads it back.
func written(t *testing.T, options Options, blocks ...Block) (pdftest.File, *Document) {
	t.Helper()

	if options.MaxPages == 0 {
		options.MaxPages = 50
	}

	made, err := New(options)
	if err != nil {
		t.Fatal(err)
	}

	for _, each := range blocks {
		made.Add(each)
	}

	content, err := made.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	return pdftest.Read(t, content), made
}

// say is a paragraph of plain words.
func say(text string) Paragraph {
	return Paragraph{Words: []Words{{Text: text}}}
}

// near says whether two lengths are the same but for the rounding of a file.
func near(one, other float64) bool {
	return one-other < 0.02 && other-one < 0.02
}

func TestADocumentReadsBackAsItWasWritten(t *testing.T) {
	made := time.Date(2026, 12, 28, 9, 30, 5, 0, time.FixedZone("", 3600))

	file, _ := written(t, Options{
		Title: "Größe – Ω", Language: "de", Created: made, Head: "Ticket#12",
		Foot: func(page, pages int) string { return fmt.Sprintf("Seite %d von %d", page, pages) },
	}, say("Das Kabel ist lose."), say("Es wackelt."))

	if file.Title != "Größe – Ω" || file.Language != "de" || !file.Created.Equal(made) {
		t.Errorf("it says it is %q in %q of %v", file.Title, file.Language, file.Created)
	}

	if len(file.Pages) != 1 || !near(file.Pages[0].Wide, 595.28) || !near(file.Pages[0].High, 841.89) {
		t.Fatalf("one sheet of A4 was asked for: %+v", file.Pages)
	}

	if got, want := file.Text(), "Das Kabel ist lose.\nEs wackelt.\nTicket#12\nSeite 1 von 1"; got != want {
		t.Errorf("it says\n%s\nand was to say\n%s", got, want)
	}
}

func TestEveryPageHasItsHeadAndItsFoot(t *testing.T) {
	logo := aPicture(t, 80, 20)

	file, _ := written(t, Options{
		Logo: logo, Head: "Ticket#12", Foot: func(page, pages int) string { return fmt.Sprintf("%d/%d", page, pages) },
	}, say(strings.Repeat("line\n", 120)))

	if len(file.Pages) != 3 {
		t.Fatalf("a hundred and twenty lines take three pages, not %d", len(file.Pages))
	}

	for i, page := range file.Pages {
		if len(page.Pictures) != 1 || !near(page.Pictures[0].X, side) {
			t.Errorf("page %d has its logo at %+v", i+1, page.Pictures)
		}

		head, foot := page.Words[len(page.Words)-2], page.Words[len(page.Words)-1]
		if head.Text != "Ticket#12" || !near(head.X+head.Wide, page.Wide-side) || head.Y > headTop {
			t.Errorf("page %d has %+v over it", i+1, head)
		}

		if want := fmt.Sprintf("%d/3", i+1); foot.Text != want || !near(foot.X+foot.Wide, page.Wide-side) || foot.Y < page.High-edge-footHigh {
			t.Errorf("page %d has %+v under it, not %s", i+1, foot, want)
		}
	}
}

func TestALogoKeepsItsShapeAndItsPlace(t *testing.T) {
	for _, each := range []struct{ wide, high, shownWide, shownHigh float64 }{
		{40, 20, 30, 15},
		{400, 20, 170, 8.5},
		{40, 400, 3.4, 34},
	} {
		file, _ := written(t, Options{Logo: aPicture(t, int(each.wide), int(each.high))}, say("x"))

		got := file.Pages[0].Pictures[0]
		if !near(got.Wide, each.shownWide) || !near(got.High, each.shownHigh) {
			t.Errorf("a logo of %v by %v points stands %v by %v", each.wide, each.high, got.Wide, got.High)
		}

		if middle := got.Y + got.High/2; !near(middle, edge+band/2.0) {
			t.Errorf("a logo of %v by %v points has its middle at %v", each.wide, each.high, middle)
		}
	}
}

func TestAPaperIsKnownByItsName(t *testing.T) {
	if got := Papers(); !slices.Equal(got, []string{"A3", "A4", "A5", "Legal", "Letter"}) {
		t.Errorf("the papers are %v", got)
	}

	if PaperCalled("Letter") != (Paper{Wide: 612, High: 792}) || PaperCalled("B7") != PaperCalled("A4") {
		t.Error("a paper is not the one it is called")
	}

	for _, name := range Papers() {
		file, _ := written(t, Options{Paper: PaperCalled(name)}, say(strings.Repeat("word ", 1500)))

		want := PaperCalled(name)
		for _, page := range file.Pages {
			if !near(page.Wide, want.Wide) || !near(page.High, want.High) {
				t.Errorf("%s is %v by %v", name, page.Wide, page.High)
			}
		}

		onThePage(t, file)
	}
}

func TestADocumentEndsWithTheLastPageThereMayBe(t *testing.T) {
	options := Options{MaxPages: 2, CutShort: "There was more to say."}
	// How many lines a page of A4 holds.
	const lines = 49

	for _, each := range []struct {
		lines, pages int
		full         bool
	}{{lines, 1, false}, {lines + 1, 2, false}, {2 * lines, 2, false}, {2*lines + 1, 2, true}, {100000, 2, true}} {
		file, made := written(t, options, say(strings.TrimSuffix(strings.Repeat("line\n", each.lines), "\n")))

		if len(file.Pages) != each.pages || made.Full() != each.full {
			t.Errorf("%d lines are %d pages, full %v", each.lines, len(file.Pages), made.Full())
		}

		for i, page := range file.Pages {
			if says := strings.Contains(page.Text(), options.CutShort); says != (each.full && i == 1) {
				t.Errorf("%d lines: page %d says that there was more: %v", each.lines, i+1, says)
			}
		}
	}

	file, made := written(t, Options{MaxPages: 1}, say(strings.Repeat("line\n", lines-1)), say("one too many"))
	if !made.Full() || strings.Contains(file.Text(), "too many") {
		t.Error("a document goes on though its pages are full")
	}

	made.Add(say("and another"))

	if len(made.pages) != 1 {
		t.Error("a full document was given another page")
	}
}

// What the last page says of what is missing stands beside the page's number and never
// over it, however narrow the paper is and however much there is to say.
func TestWhatIsMissingIsSaidClearOfThePagesNumber(t *testing.T) {
	for _, name := range Papers() {
		paper := PaperCalled(name)
		file, _ := written(t, Options{
			Paper: paper, MaxPages: 1, CutShort: strings.Repeat("There was more to say. ", 9),
			Foot: func(int, int) string { return "Page 1,000 of 1,000 of what was printed" },
		}, say(strings.Repeat("line\n", 200)))

		// The sentence is bold and takes several lines, and the number is not.
		ends, begins := 0.0, paper.Wide

		for _, words := range file.Pages[0].Words {
			switch {
			case words.Y < paper.High-edge-footHigh:
			case strings.Contains(words.Font, "Bold"):
				ends = max(ends, words.X+words.Wide)
			default:
				begins = min(begins, words.X)
			}
		}

		if ends < paper.Wide/3 || begins-ends < 5 || begins-ends > paper.Wide/5 {
			t.Errorf("%s: the sentence ends at %v and the number begins at %v", name, ends, begins)
		}
	}
}

func TestADocumentHasOnePageAtTheLeast(t *testing.T) {
	made, err := New(Options{MaxPages: -3})
	if err != nil {
		t.Fatal(err)
	}

	made.Add(say("one"))

	content, err := made.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	if file := pdftest.Read(t, content); len(file.Pages) != 1 || file.Text() != "one" {
		t.Errorf("it says %q on %d pages", file.Text(), len(file.Pages))
	}
}

func TestBetweenTwoBlocksTheLargerOfTheirRoomsIsLeft(t *testing.T) {
	blocks := []Block{
		Paragraph{Words: []Words{{Text: "one"}}, Over: 30, Under: 5},
		Paragraph{Words: []Words{{Text: "two"}}, Over: 20, Under: 9},
		Paragraph{Words: []Words{{Text: "three"}}},
	}

	// Added at once or one after another they stand alike.
	apart, _ := written(t, Options{}, blocks...)
	together, _ := written(t, Options{}, Box{Blocks: blocks})

	for _, file := range []pdftest.File{apart, together} {
		words := file.Pages[0].Words
		if first := words[0].Y; !near(first, headTop+textSize*lineUp) {
			t.Errorf("nothing is left free over the first line of a page, which stands at %v", first)
		}

		if a, b := words[1].Y-words[0].Y, words[2].Y-words[1].Y; !near(a, textSize*leading+20) || !near(b, textSize*leading+9) {
			t.Errorf("the lines stand %v and %v apart", a, b)
		}
	}
}

func TestADocumentIsWrittenTheSameTwice(t *testing.T) {
	write := func(made *Document) []byte {
		content, err := made.Bytes()
		if err != nil {
			t.Fatal(err)
		}

		return content
	}

	_, one := written(t, Options{Head: "head"}, say("Größe Ω ß"), Paragraph{Words: []Words{{Text: "bold", Look: Look{Bold: true}}}})
	_, other := written(t, Options{Head: "head"}, say("Größe Ω ß"), Paragraph{Words: []Words{{Text: "bold", Look: Look{Bold: true}}}})

	first := write(one)
	if !bytes.Equal(first, write(one)) || !bytes.Equal(first, write(other)) {
		t.Error("the same document is another file")
	}
}

// onThePage fails where words or pictures stand where none may, or on one another.
func onThePage(t *testing.T, file pdftest.File) {
	t.Helper()

	type box struct {
		what             string
		x, y, wide, high float64
	}

	for i, page := range file.Pages {
		var all []box

		for _, each := range page.Words {
			// As high as its small letters, which no other line's come near.
			all = append(all, box{each.Text, each.X, each.Y - each.Size*0.55, each.Wide, each.Size * 0.55})
		}

		for _, each := range page.Pictures {
			all = append(all, box{"a picture", each.X, each.Y, each.Wide, each.High})
		}

		for j, one := range all {
			if one.x < side-0.02 || one.x+one.wide > page.Wide-side+0.02 || one.y < edge || one.y+one.high > page.High-edge {
				t.Errorf("page %d: %.40q stands at %v, %v and is %v wide", i+1, one.what, one.x, one.y, one.wide)
			}

			for _, other := range all[:j] {
				if one.x+0.02 < other.x+other.wide && other.x+0.02 < one.x+one.wide &&
					one.y+0.02 < other.y+other.high && other.y+0.02 < one.y+one.high {
					t.Errorf("page %d: %.40q stands on %.40q", i+1, one.what, other.what)
				}
			}
		}
	}
}
