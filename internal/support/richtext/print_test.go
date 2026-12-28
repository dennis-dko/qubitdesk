package richtext

import (
	"fmt"
	"image"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/pdf"
	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// printed is a text printed and read back. It has a picture for every id that is not
// called missing, two hundred by a hundred pixels, and asked is what it was asked for.
func printed(t *testing.T, markup string) (file pdftest.File, asked []string) {
	t.Helper()

	shown := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for at := 3; at < len(shown.Pix); at += 4 {
		shown.Pix[at] = 0xFF
	}

	made, err := pdf.New(pdf.Options{MaxPages: 20})
	if err != nil {
		t.Fatal(err)
	}

	made.Add(Parse(markup).Print(func(id string, wide int) *pdf.Picture {
		asked = append(asked, fmt.Sprintf("%s %d", id, wide))
		if strings.HasPrefix(id, "missing") {
			return nil
		}

		one, err := pdf.NewPicture(shown, false, shown.Rect.Size())
		if err != nil {
			t.Fatal(err)
		}

		return one
	})...)

	content, err := made.Bytes()
	if err != nil {
		t.Fatal(err)
	}

	return pdftest.Read(t, content), asked
}

func TestATextIsPrintedAsItReads(t *testing.T) {
	for _, each := range []struct{ name, markup, want string }{
		{"paragraphs and lines", "<p>One<br>two</p><p>three</p>", "One\ntwo\nthree"},
		{"a heading", "<h2>One</h2><p>two</p>", "One\ntwo"},
		{"a list", "<ul><li>one</li><li>two<br>more</li></ul>", "• one\n• two\nmore"},
		{"numbers", "<ol><li>one</li><li><p>two</p><p>more</p></li></ol>", "1. one\n2. two\nmore"},
		{"lists in lists", "<ul><li>a<ul><li>b<ul><li>c<ul><li>d</li></ul></li></ul></li></ul></li></ul>", "• a\n◦ b\n▪ c\n▪ d"},
		{"dots in numbers", "<ol><li>a<ul><li>b</li></ul></li></ol>", "1. a\n◦ b"},
		{"a quote", "<blockquote><p>one</p><p>two</p></blockquote>", "one\ntwo"},
		{"a listing", "<pre>if a {\n    b\n}</pre>", "if a {\n    b\n}"},
		{"a table", "<table><tr><th>a</th><th>b</th></tr><tr><td>c</td><td>d</td></tr></table>", "a\tb\nc\td"},
		{"cells over several", "<table><tr><td colspan=2>a</td></tr><tr><td rowspan=2>b</td><td>c</td></tr><tr><td>d</td></tr></table>", "a\nb\tc\nd"},
		{"spaces beside each other", "<p>a&nbsp; b</p>", "a\u00a0 b"},
		{"nothing", "", ""},
	} {
		file, _ := printed(t, each.markup)
		if got := file.Text(); got != each.want {
			t.Errorf("%s: %q, not %q", each.name, got, each.want)
		}
	}
}

func TestAPrintedTextLooksAsItDoesOnThePage(t *testing.T) {
	file, _ := printed(t, `<p>plain <strong>strong </strong><em>em </em><u>under </u><s>struck </s><code>code </code><sup>sup </sup><sub>sub </sub>`+
		`<span class="tone-green">green </span><mark class="tone-blue">marked </mark><a href="https://example.com/x">link </a>`+
		`<a href="https://example.com/y"><span class="tone-red">red</span></a></p>`+
		`<h1>first</h1><h6>sixth</h6><h3>third <code>coded</code></h3><p>a</p><figcaption>caption</figcaption><pre>listed</pre>`+
		`<blockquote><p>quoted <span class="tone-violet">violet</span></p></blockquote><table><tr><th>head</th><td>cell</td></tr></table>`)

	page := file.Pages[0]
	looks := map[string]pdftest.Words{}

	for _, each := range page.Words {
		looks[strings.TrimSpace(each.Text)] = each
	}

	for words, want := range map[string]string{
		"plain":   "GoRegular 10 #000000",
		"strong":  "Go-Bold 10 #000000",
		"em":      "Go-Italic 10 #000000",
		"under":   "GoRegular 10 #000000",
		"struck":  "GoRegular 10 #000000",
		"code":    "GoMono 9.3 #000000",
		"sup":     "GoRegular 7.2 #000000",
		"sub":     "GoRegular 7.2 #000000",
		"green":   "GoRegular 10 #067647",
		"marked":  "GoRegular 10 #000000",
		"link":    "GoRegular 10 #175cd3",
		"red":     "GoRegular 10 #b42318",
		"first":   "Go-Bold 15.71 #000000",
		"sixth":   "Go-Bold 8.57 #475467",
		"third":   "Go-Bold 11.43 #000000",
		"coded":   "GoMono-Bold 10.63 #000000",
		"caption": "GoRegular 8.57 #475467",
		"listed":  "GoMono 9.3 #000000",
		"quoted":  "GoRegular 10 #475467",
		"violet":  "GoRegular 10 #6941c6",
		"head":    "Go-Bold 10 #000000",
		"cell":    "GoRegular 10 #000000",
	} {
		one, there := looks[words]
		_, font, _ := strings.Cut(one.Font, "+")

		if got := fmt.Sprintf("%s %v %s", font, one.Size, one.Color); !there || got != want {
			t.Errorf("%q is printed in %s, not in %s", words, got, want)
		}
	}

	if looks["sup"].Y >= looks["plain"].Y || looks["sub"].Y <= looks["plain"].Y {
		t.Errorf("what is raised stands at %v and what is lowered at %v, on a line at %v", looks["sup"].Y, looks["sub"].Y, looks["plain"].Y)
	}

	// behind says whether words have something of that colour behind them, or under
	// them and through them.
	behind := func(words, color string) bool {
		one := looks[words]

		return slices.ContainsFunc(page.Grounds, func(each pdftest.Ground) bool {
			return each.Color == color && each.X <= one.X+0.02 && each.X+each.Wide >= one.X+one.Wide-3 &&
				each.Y < one.Y+one.Size*0.3 && each.Y+each.High > one.Y-one.Size*0.6
		})
	}

	for words, color := range map[string]string{
		"under": "#000000", "struck": "#000000", "code": "#f2f4f7", "marked": "#cfe2ff", "link": "#175cd3", "red": "#b42318",
		"listed": "#f2f4f7", "head": "#f2f4f7",
	} {
		if !behind(words, color) {
			t.Errorf("%q has nothing of %s with it", words, color)
		}
	}

	for _, words := range []string{"plain", "strong", "em", "sup", "green", "cell"} {
		if behind(words, "#f2f4f7") || behind(words, "#000000") {
			t.Errorf("%q has something behind it", words)
		}
	}

	if len(page.Links) != 2 || page.Links[0].To != "https://example.com/x" || page.Links[1].To != "https://example.com/y" {
		t.Errorf("its links are %+v", page.Links)
	}
}

// pixel is how many points a pixel of the page's text is, said here once more so that
// what is printed is measured against the page.
const pixel = 10.0 / 14

// TestPrintedBlocksStandAsFarApartAsOnThePage measures how much is left free between the
// line that says a and the one that says b, and how far in the second begins.
func TestPrintedBlocksStandAsFarApartAsOnThePage(t *testing.T) {
	for _, each := range []struct {
		name, markup string
		free, in     float64
	}{
		{"paragraphs", "<p>a</p><p>b</p>", 10, 0},
		{"a heading", "<p>a</p><h4>b</h4>", 16, 0},
		{"a caption under what it is about", "<figcaption>a</figcaption><figcaption>b</figcaption>", 4, 0},
		{"entries", "<ul><li>a</li><li>b</li></ul>", 2, 0},
		{"paragraphs of an entry", "<ul><li><p>a</p><p>b</p></li></ul>", 5, 0},
		{"paragraphs of a cell", "<table><tr><td><p>a</p><p>b</p></td><td>c</td></tr></table>", 5, 0},
		{"rows", "<table><tr><td>a</td><td>c</td></tr><tr><td>b</td><td>d</td></tr></table>", 5 + 5, 0},
		{"a table", "<p>a</p><table><tr><td>b</td><td>c</td></tr></table>", 10 + 5, 9},
		{"a rule between them", "<p>a</p><hr><p>b</p>", 14 + 14, 0},
		{"a quote", "<p>a</p><blockquote><p>b</p></blockquote>", 10, 3 + 12},
		{"paragraphs of a quote", "<blockquote><p>a</p><p>b</p></blockquote>", 10, 0},
		{"what follows a quote", "<blockquote><p>a</p></blockquote><p>b</p>", 10, -3 - 12},
	} {
		file, _ := printed(t, each.markup)

		stands := map[string]pdftest.Words{}
		for _, one := range file.Pages[0].Words {
			stands[one.Text] = one
		}

		a, b := stands["a"], stands["b"]
		if a.Size == 0 || a.Size != b.Size {
			t.Fatalf("%s: the lines are of %v and %v", each.name, a.Size, b.Size)
		}

		free, in := (b.Y-a.Y-1.4*a.Size)/pixel, (b.X-a.X)/pixel
		if math.Abs(free-each.free) > 0.8 || math.Abs(in-each.in) > 0.1 {
			t.Errorf("%s: %.1f are free and it stands %.1f in, not %v and %v", each.name, free, in, each.free, each.in)
		}
	}
}

// TestAPrintedTextHasAroundItWhatItHasOnThePage reads what is drawn beside a text's words:
// how far from the line that says a, and how large.
func TestAPrintedTextHasAroundItWhatItHasOnThePage(t *testing.T) {
	for _, each := range []struct {
		name, markup string
		want         []string
	}{
		{"nothing", "<p>a</p>", nil},
		{"a rule", "<p>a</p><hr><p>b</p>", []string{"#d0d5dd 0 19 675x1"}},
		{"the bar of a quote", "<p>a</p><blockquote><p>b</p><p>c</p></blockquote>", []string{"#d0d5dd 0 15 3x49"}},
		{"the ground of a listing", "<p>a</p><pre>b</pre>", []string{"#f2f4f7 0 15 675x36"}},
		{"a line under words", "<p><u>a</u></p>", []string{"#000000 0 2 8x1"}},
		{"a line through words", "<p><s>a</s></p>", []string{"#000000 0 -4 8x1"}},
		{"the lines around a cell", "<p>a</p><table><tr><td>b</td><td>c</td></tr></table>", []string{
			"#d0d5dd 0 15 26x1", "#d0d5dd 0 44 26x1", "#d0d5dd 0 15 1x30", "#d0d5dd 26 15 1x30",
			"#d0d5dd 26 15 26x1", "#d0d5dd 26 44 26x1", "#d0d5dd 26 15 1x30", "#d0d5dd 51 15 1x30",
		}},
	} {
		file, _ := printed(t, each.markup)
		page := file.Pages[0]
		a := page.Words[0]

		var got []string

		for _, one := range page.Grounds {
			// Over the text every page has a line of its own, under its head.
			if one.Y > a.Y-1.4*a.Size {
				got = append(got, fmt.Sprintf("%s %.0f %.0f %.0fx%.0f", one.Color, (one.X-a.X)/pixel, (one.Y-a.Y)/pixel, one.Wide/pixel, one.High/pixel))
			}
		}

		if !slices.Equal(got, each.want) {
			t.Errorf("%s: %q, not %q", each.name, got, each.want)
		}
	}
}

func TestPrintedCellsCoverWhatTheyCoverOnThePage(t *testing.T) {
	file, _ := printed(t, `<table><tr><td colspan=2 class="align-center">a</td></tr><tr><td rowspan=2>b</td><td>c</td></tr><tr><td>d</td></tr></table>`)

	page := file.Pages[0]
	a, b, c, d := page.Words[0], page.Words[1], page.Words[2], page.Words[3]

	if d.X != c.X || d.Y <= c.Y {
		t.Errorf("beside a cell of two rows the second stands at %v, under %v", d.X, c.X)
	}

	left, right := b.X-9*pixel, c.X-9*pixel
	if middle := a.X + a.Wide/2; math.Abs(middle-right) > 1 || right-left < 18*pixel {
		t.Errorf("in the middle of two columns is %v, and the second begins at %v", middle, right)
	}
}

func TestLinesArePrintedAtTheirSide(t *testing.T) {
	file, _ := printed(t, `<p class="align-center">middle</p><h2 class="align-right">right</h2>`+
		`<table><tr><td class="align-right">a</td><td>b</td></tr><tr><td>a wider cell</td><td>c</td></tr></table>`+
		`<p class="align-justify">`+strings.Repeat("The cable in the small room is loose again. ", 5)+`It was fixed in the end.</p>`)

	page := file.Pages[0]
	left := page.Words[len(page.Words)-1].X

	if one := page.Words[0]; one.X-left < 100 || one.X-left-(page.Wide-left-one.X-one.Wide) > 0.02 {
		t.Errorf("what stands in the middle begins at %v", one.X)
	}

	if one := page.Words[1]; page.Wide-left-one.X-one.Wide > 0.02 {
		t.Errorf("what stands at the right ends at %v", one.X+one.Wide)
	}

	if one, wide := page.Words[2], page.Words[4]; one.X+one.Wide-wide.X-wide.Wide > 0.02 || one.X-wide.X < 10 {
		t.Errorf("in a cell what stands at the right goes from %v to %v", one.X, one.X+one.Wide)
	}

	// Words set apart are drawn one by one, and the last line's are not.
	last := page.Words[len(page.Words)-1]
	if len(page.Words) < 20 || !strings.HasSuffix(last.Text, " It was fixed in the end.") {
		t.Errorf("a line between two sides ends with %q, after %d others", last.Text, len(page.Words)-1)
	}
}

// TestPaperHasTheSizesAMailHas holds the sizes a text is printed in to those a mail is
// told, which are the page's.
func TestPaperHasTheSizesAMailHas(t *testing.T) {
	size := regexp.MustCompile(`font-size:(\d+)px`)

	sizes := map[kind]float64{caption: captionSize}
	for heading, one := range headingSizes {
		sizes[heading] = one
	}

	if len(sizes) != 7 {
		t.Errorf("there are sizes for %d kinds of line", len(sizes))
	}

	for each, printed := range sizes {
		said := size.FindStringSubmatch(mailLook[string(each)])
		if said == nil {
			t.Errorf("a mail is told no size for %s", each)

			continue
		}

		if mailed, err := strconv.ParseFloat(said[1], 64); err != nil || mailed != printed {
			t.Errorf("%s is %s px in a mail and %v on paper", each, said[1], printed)
		}
	}

	if !strings.Contains(mailPage, fmt.Sprintf("font-size:%dpx", letters)) {
		t.Errorf("a mail's letters are not %d px", letters)
	}

	for what, color := range map[string]pdf.Color{
		"h6": greyWords, "figcaption": greyWords, "blockquote": paleLine, "td": paleLine, "hr": paleLine, "pre": paleGround, "code": paleGround,
	} {
		if !strings.Contains(mailLook[what], string(color)) {
			t.Errorf("%s is %s on paper and %q in a mail", what, color, mailLook[what])
		}
	}
}

func TestAPictureIsPrintedWhereItStands(t *testing.T) {
	file, asked := printed(t, `<p>before <img src="cid:plain@x"> after</p><p><img src="cid:wide@x" width="400" class="align-right">beside</p>`+
		`<p><a href="https://example.com/x"><img src="cid:leads@x" width="80"></a></p>`+
		`<p>a <img src="cid:missing@x" alt="the plug" width="90"> and <strong><img src="cid:missing2@x"></strong></p>`)

	if want := []string{"plain@x 0", "wide@x 400", "leads@x 80", "missing@x 90", "missing2@x 0"}; !slices.Equal(asked, want) {
		t.Errorf("it asked for %q", asked)
	}

	page := file.Pages[0]
	if len(page.Pictures) != 3 {
		t.Fatalf("%d pictures are there", len(page.Pictures))
	}

	plain, wide, leads := page.Pictures[0], page.Pictures[1], page.Pictures[2]
	left := page.Words[0].X

	for name, each := range map[string]struct{ got, want float64 }{
		"one as wide as it is":        {plain.Wide, 150},
		"one asked to be 400 wide":    {wide.Wide, 300},
		"how high that is":            {wide.High, 150},
		"where one at the right ends": {wide.X + wide.Wide, page.Wide - left},
		"one asked to be 80 wide":     {leads.Wide, 60},
	} {
		if apart := each.got - each.want; apart > 0.02 || apart < -0.02 {
			t.Errorf("%s: %v, not %v", name, each.got, each.want)
		}
	}

	if len(page.Links) != 1 || page.Links[0].X != leads.X || page.Links[0].To != "https://example.com/x" {
		t.Errorf("a picture leads to %+v", page.Links)
	}

	if got, want := file.Text(), "before \t after\nbeside\na [the plug] and [missing2@x]"; got != want {
		t.Errorf("around them it says %q", got)
	}
}

func TestAHeadingIsPrintedOnThePageOfWhatItIsAbout(t *testing.T) {
	// Forty-nine lines fill a page, and under a paragraph some of one is left free.
	lines := func(many int) string { return "<p>" + strings.Repeat("line<br>", many-1) + "line</p>" }

	for _, each := range []struct {
		name, markup string
		pages        []string
		pictures     int
	}{
		{"a heading", lines(47) + "<h4>Heading</h4><p>text</p>", []string{"line", "Heading\ntext"}, 0},
		{"a caption", lines(43) + `<p><img src="cid:a@x"></p><figcaption>the plug</figcaption>`, []string{"line", "the plug"}, 1},
	} {
		file, _ := printed(t, each.markup)

		var got []string
		for _, page := range file.Pages {
			got = append(got, strings.TrimPrefix(page.Text(), strings.Repeat("line\n", strings.Count(page.Text(), "line\n"))))
		}

		if !slices.Equal(got, each.pages) {
			t.Errorf("%s: the pages end with %q", each.name, got)

			continue
		}

		if shown := len(file.Pages[1].Pictures); shown != each.pictures {
			t.Errorf("%s: %d pictures are on its page", each.name, shown)
		}
	}
}
