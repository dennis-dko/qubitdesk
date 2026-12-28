package pdf

import (
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// aPicture is a picture as wide and as high as it is asked to be, no two of its
// points alike where it is no larger than a tab's icon.
func aPicture(t *testing.T, wide, high int) *Picture {
	t.Helper()

	made, err := NewPicture(points(wide, high), false, image.Pt(wide, high))
	if err != nil {
		t.Fatal(err)
	}

	return made
}

func points(wide, high int) image.Image {
	drawn := image.NewRGBA(image.Rect(0, 0, wide, high))
	for x := range wide {
		for y := range high {
			drawn.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}

	return drawn
}

func TestAPictureIsInTheFileAsItWas(t *testing.T) {
	file, _ := written(t, Options{}, Paragraph{Words: []Words{{Picture: aPicture(t, 200, 100)}}})

	pictures := file.Pages[0].Pictures
	if len(pictures) != 1 {
		t.Fatalf("there are %d pictures", len(pictures))
	}

	// Three quarters of a point for every pixel, as on a screen.
	if one := pictures[0]; !near(one.Wide, 150) || !near(one.High, 75) || !near(one.X, side) || !near(one.Y, headTop) {
		t.Errorf("it stands %v by %v at %v, %v", one.Wide, one.High, one.X, one.Y)
	}

	same(t, pictures[0], points(200, 100), 0)
}

func TestAPhotographIsPackedAsOne(t *testing.T) {
	flat := image.NewRGBA(image.Rect(0, 0, 64, 48))
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.RGBA{R: 90, G: 140, B: 200, A: 255}), image.Point{}, draw.Src)

	made, err := NewPicture(flat, true, image.Pt(640, 480))
	if err != nil {
		t.Fatal(err)
	}

	file, _ := written(t, Options{}, Paragraph{Words: []Words{{Picture: made, Width: 90}}})

	one := file.Pages[0].Pictures[0]
	if !near(one.Wide, 90) || !near(one.High, 67.5) {
		t.Errorf("it stands %v by %v", one.Wide, one.High)
	}

	same(t, one, flat, 4)
}

func TestAPhotographSavedAsAPictureIsPackedAsAPhotograph(t *testing.T) {
	// No point says anything about the next but that it is about as light, as in a
	// photograph of gravel.
	random := rand.New(rand.NewPCG(1, 2))

	gravel := func(wide, high int) image.Image {
		drawn := image.NewRGBA(image.Rect(0, 0, wide, high))
		for at := range drawn.Pix {
			drawn.Pix[at] = uint8(100 + random.IntN(16))
			if at%4 == 3 {
				drawn.Pix[at] = 0xFF
			}
		}

		return drawn
	}

	for name, each := range map[string]struct {
		shown image.Image
		as    string
	}{
		"gravel":                      {gravel(400, 300), "/DCTDecode"},
		"gravel no larger than a tab": {gravel(120, 90), "/FlateDecode"},
		"a screen of the same size":   {points(400, 300), "/FlateDecode"},
	} {
		made, err := NewPicture(each.shown, false, each.shown.Bounds().Size())
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(made.about, each.as) {
			t.Errorf("%s is packed as %s in %d bytes", name, made.about, len(made.content))
		}
	}
}

// same fails where a picture has other points than another, by more than that.
func same(t *testing.T, got pdftest.Picture, want image.Image, by int) {
	t.Helper()

	if got.Shown.Bounds() != want.Bounds() {
		t.Fatalf("it has %v points, not %v", got.Shown.Bounds(), want.Bounds())
	}

	for x := range want.Bounds().Dx() {
		for y := range want.Bounds().Dy() {
			one, other := color.RGBAModel.Convert(got.Shown.At(x, y)).(color.RGBA), color.RGBAModel.Convert(want.At(x, y)).(color.RGBA)

			for _, apart := range []int{int(one.R) - int(other.R), int(one.G) - int(other.G), int(one.B) - int(other.B)} {
				if apart > by || apart < -by {
					t.Fatalf("its point %d, %d is %v, not %v", x, y, one, other)
				}
			}
		}
	}
}

func TestAPictureIsNoLargerThanItsRoom(t *testing.T) {
	tall := PaperCalled("A4").High - headTop - footOff - footHigh - edge
	wide := PaperCalled("A4").Wide - 2*side

	for _, each := range []struct {
		name                       string
		wide, high                 int
		asked, shownWide, shownTal float64
	}{
		{"as wide as it is", 100, 50, 0, 75, 37.5},
		{"wider than asked", 100, 50, 30, 30, 15},
		{"as wide as asked", 100, 50, 300, 300, 150},
		{"wider than the page", 2000, 100, 0, wide, wide / 20},
		{"higher than the page", 100, 2000, 0, tall / 20, tall},
	} {
		file, _ := written(t, Options{}, Paragraph{Words: []Words{{Picture: aPicture(t, each.wide, each.high), Width: each.asked}}})

		one := file.Pages[0].Pictures[0]
		if len(file.Pages) != 1 || !near(one.Wide, each.shownWide) || !near(one.High, each.shownTal) {
			t.Errorf("%s: it stands %v by %v, not %v by %v", each.name, one.Wide, one.High, each.shownWide, each.shownTal)
		}
	}

	boxed, _ := written(t, Options{}, Box{
		Blocks: []Block{Paragraph{Words: []Words{{Picture: aPicture(t, 100, 2000)}}}}, Room: Room{Top: 20, Bottom: 5},
	})
	if one := boxed.Pages[0].Pictures[0]; len(boxed.Pages) != 1 || !near(one.High, tall-25) {
		t.Errorf("in a box it stands %v high, not %v", one.High, tall-25)
	}
}

func TestAPictureShownTwiceIsThereOnce(t *testing.T) {
	one := aPicture(t, 300, 200)

	_, once := written(t, Options{}, Paragraph{Words: []Words{{Picture: one}}})
	_, twice := written(t, Options{}, Paragraph{Words: []Words{{Picture: one}, {Text: "\n"}, {Picture: one}}})

	if len(once.pictures) != 1 || len(twice.pictures) != 1 {
		t.Errorf("the file holds %d and %d pictures", len(once.pictures), len(twice.pictures))
	}
}

func TestOnlyPointsAPDFKnowsAreTakenOver(t *testing.T) {
	// One with something to see through says a fourth thing of every point, and one
	// of a few colours says which of them it is.
	through := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	few := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})

	for _, each := range []image.Image{through, few} {
		if _, err := NewPicture(each, false, image.Pt(4, 4)); err == nil {
			t.Errorf("%T was taken over as it is", each)
		}
	}

	for _, content := range []string{"", "\x89PNG\r\n\x1a\n", "\x89PNG\r\n\x1a\n\xff\xff\xff\xffIDAT", "\x89PNG\r\n\x1a\n\x00\x00\x00\x02IHDRab\x00\x00\x00\x00"} {
		if _, err := pointsOf([]byte(content)); err == nil {
			t.Errorf("%q holds points", content)
		}
	}
}
