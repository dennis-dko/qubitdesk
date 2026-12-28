package imaging

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
)

var (
	red   = color.RGBA{R: 220, G: 30, B: 30, A: 255}
	green = color.RGBA{R: 20, G: 150, B: 60, A: 255}
	blue  = color.RGBA{R: 30, G: 60, B: 200, A: 255}
	white = color.RGBA{R: 255, G: 255, B: 255, A: 255}
)

// quarters is a picture of four colours, from its upper left one on as it is read.
func quarters(wide, high int, colors ...color.RGBA) *image.RGBA {
	made := image.NewRGBA(image.Rect(0, 0, wide, high))

	for i, each := range colors {
		at := image.Pt(i%2*wide/2, i/2*high/2)
		draw.Draw(made, image.Rectangle{Min: at, Max: at.Add(image.Pt(wide/2, high/2))}, image.NewUniform(each), image.Point{}, draw.Src)
	}

	return made
}

// showsQuarters fails where a picture is not of these four colours, as nearly as a
// photograph keeps them.
func showsQuarters(t *testing.T, what string, got image.Image, colors ...color.RGBA) {
	t.Helper()

	size := got.Bounds().Size()

	for i, want := range colors {
		at := image.Pt(size.X/4+i%2*size.X/2, size.Y/4+i/2*size.Y/2)

		one := color.RGBAModel.Convert(got.At(at.X, at.Y)).(color.RGBA)
		for _, apart := range []int{int(one.R) - int(want.R), int(one.G) - int(want.G), int(one.B) - int(want.B)} {
			if apart > 24 || apart < -24 {
				t.Errorf("%s: at %v it is %v, not %v", what, at, one, want)

				break
			}
		}
	}
}

// packed is a picture in the kind a writer writes.
func packed(t *testing.T, write func(*bytes.Buffer) error) []byte {
	t.Helper()

	var out bytes.Buffer
	if err := write(&out); err != nil {
		t.Fatal(err)
	}

	return out.Bytes()
}

func asJPEG(t *testing.T, shown image.Image) []byte {
	t.Helper()

	return packed(t, func(out *bytes.Buffer) error { return jpeg.Encode(out, shown, &jpeg.Options{Quality: 95}) })
}

func fromBase64(t *testing.T, text string) []byte {
	t.Helper()

	content, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}

	return content
}

func TestEveryKindOfPictureABrowserShowsIsPrinted(t *testing.T) {
	shown := quarters(120, 80, red, white, white, white)

	// Its own two colours, because the writer of a GIF would take the nearest of a
	// palette of its own.
	inTwo := image.NewPaletted(shown.Bounds(), color.Palette{white, red})
	draw.Draw(inTwo, inTwo.Bounds(), shown, image.Point{}, draw.Src)

	for name, each := range map[string]struct {
		content    []byte
		photograph bool
	}{
		"a PNG":  {packed(t, func(out *bytes.Buffer) error { return png.Encode(out, shown) }), false},
		"a JPEG": {asJPEG(t, shown), true},
		"a GIF":  {packed(t, func(out *bytes.Buffer) error { return gif.Encode(out, inTwo, nil) }), false},
		"a BMP":  {packed(t, func(out *bytes.Buffer) error { return bmp.Encode(out, shown) }), false},
		// Nothing here writes a WebP, so these were written elsewhere: the same picture,
		// kept to the point and kept as photographs are.
		"a WebP": {fromBase64(t, "UklGRjQAAABXRUJQVlA4TCcAAAAvd8ATAA/wj/93///jf/7jAYratoHKoPzRXhuCviL6PwH6iX9IdhUA"), false},
		"a WebP of a photograph": {fromBase64(t, "UklGRrQAAABXRUJQVlA4IKgAAAAQCACdASp4AFAAPm02l0ikIyIhJagAgA2JZQDUTQA/"+
			"IDTAfkB+M1CAV3/ugACTc3VoH71HoK5eEJ3jAlZr6xc/Id19o6sfaOngAP7vKUZAdxGxrADl5mbu9X++wPUHB/u2Mlzrw6pS"+
			"3PZt6FRHMov8i5Tm5wpTlPldW/K8wZ4kTKoYPwxd//9q63XabdfMWNDRBGRhexmAKD3BCo4I2LCivFQAAAAAAAA="), true},
	} {
		got, err := ForPrint(each.content, 0)
		if err != nil {
			t.Errorf("%s is not printed: %v", name, err)

			continue
		}

		if got.Size != image.Pt(120, 80) || got.Shown.Bounds().Size() != got.Size || got.Photograph != each.photograph {
			t.Errorf("%s: it is %v, shown %v, a photograph %v", name, got.Size, got.Shown.Bounds(), got.Photograph)
		}

		showsQuarters(t, name, got.Shown, red, white, white, white)
	}

	for name, content := range map[string]string{
		"nothing": "", "a page": "<html>", "a drawing": `<svg xmlns="http://www.w3.org/2000/svg"/>`, "half a picture": "\x89PNG\r\n\x1a\n",
	} {
		if _, err := ForPrint([]byte(content), 0); err == nil {
			t.Errorf("%s is printed", name)
		}
	}
}

// held is a JPEG a camera held some way took, its note written in one order of bytes.
func held(t *testing.T, taken image.Image, how uint16, order binary.AppendByteOrder, mark string) []byte {
	t.Helper()

	notes := order.AppendUint16([]byte("Exif\x00\x00"+mark), 42)
	// The table of notes stands right behind these eight bytes, and has two of them:
	// how wide the picture is comes first.
	notes = order.AppendUint16(order.AppendUint32(notes, 8), 2)
	for _, each := range []struct{ number, value uint16 }{{0x0100, 9}, {0x0112, how}} {
		notes = order.AppendUint16(order.AppendUint16(notes, each.number), 3)
		notes = order.AppendUint16(order.AppendUint16(order.AppendUint32(notes, 1), each.value), 0)
	}

	part := func(said []byte) []byte {
		return append(binary.BigEndian.AppendUint16([]byte{0xFF, 0xE1}, uint16(len(said)+2)), said...)
	}

	content := asJPEG(t, taken)

	// A program that changed the picture left notes of its own, of the same kind.
	return bytes.Join([][]byte{content[:2], part([]byte("http://ns.example/\x00<notes/>")), part(notes), content[2:]}, nil)
}

func TestWhatACameraHeldOnItsSideTookIsPrintedUpright(t *testing.T) {
	upright := map[string]color.RGBA{"top left": red, "top right": green, "bottom left": blue, "bottom right": white}
	other := map[string]string{"top": "bottom", "bottom": "top", "left": "right", "right": "left"}

	corner := func(one, two string) color.RGBA {
		if one == "left" || one == "right" {
			one, two = two, one
		}

		return upright[one+" "+two]
	}

	// Which side of what was seen the first row and the first column of the file are,
	// as the notes of a camera are laid down.
	for i, side := range [][2]string{
		{"top", "left"}, {"top", "right"}, {"bottom", "right"}, {"bottom", "left"},
		{"left", "top"}, {"right", "top"}, {"right", "bottom"}, {"left", "bottom"},
	} {
		row, column := side[0], side[1]

		wide, high := 120, 80
		if row == "left" || row == "right" {
			wide, high = high, wide
		}

		taken := quarters(wide, high, corner(row, column), corner(row, other[column]), corner(other[row], column), corner(other[row], other[column]))

		for mark, order := range map[string]binary.AppendByteOrder{"II": binary.LittleEndian, "MM": binary.BigEndian} {
			got, err := ForPrint(held(t, taken, uint16(i+1), order, mark), 0)
			if err != nil {
				t.Fatal(err)
			}

			what := fmt.Sprintf("held as %d, noted by %s", i+1, mark)
			if got.Size != image.Pt(120, 80) || got.Shown.Bounds().Size() != got.Size {
				t.Errorf("%s: it is %v and shown %v", what, got.Size, got.Shown.Bounds())
			}

			showsQuarters(t, what, got.Shown, red, green, blue, white)
		}
	}

	// A number that says nothing leaves the picture as it was taken.
	for _, number := range []uint16{0, 9, 60000} {
		got, err := ForPrint(held(t, quarters(120, 80, red, green, blue, white), number, binary.BigEndian, "MM"), 0)
		if err != nil {
			t.Fatal(err)
		}

		showsQuarters(t, fmt.Sprintf("held as %d", number), got.Shown, red, green, blue, white)
	}
}

func TestNotesCutShortLeaveAPictureAsItWasTaken(t *testing.T) {
	whole := held(t, quarters(16, 8, red, green, blue, white), 6, binary.LittleEndian, "II")

	for long := range len(whole) {
		// Whether it can still be read is the reader's to say; what is asked is that
		// nothing reads past the end.
		_ = orientationIn(whole[:long])
		_, _ = ForPrint(whole[:long], 0)
	}

	for from := range 100 {
		for _, with := range []byte{0x00, 0xFF} {
			broken := bytes.Clone(whole)
			for i := from; i < from+4; i++ {
				broken[i] = with
			}

			_, _ = ForPrint(broken, 0)
		}
	}

	if got := orientationIn(whole); got != 6 {
		t.Errorf("whole, they say %d", got)
	}
}

func TestWhatCanBeSeenThroughIsPrintedOnWhite(t *testing.T) {
	shown := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(shown, image.Rect(0, 0, 20, 20), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(shown, image.Rect(20, 0, 40, 20), image.NewUniform(color.NRGBA{A: 128}), image.Point{}, draw.Src)

	got, err := ForPrint(packed(t, func(out *bytes.Buffer) error { return png.Encode(out, shown) }), 0)
	if err != nil {
		t.Fatal(err)
	}

	showsQuarters(t, "a PNG", got.Shown, red, color.RGBA{R: 127, G: 127, B: 127, A: 255}, white, white)
}

func TestAMovingPictureIsPrintedAsItBegins(t *testing.T) {
	palette := color.Palette{color.Transparent, red, blue}

	// Its first moment is a part of it, in the lower right quarter, and the second
	// covers everything.
	first := image.NewPaletted(image.Rect(20, 20, 40, 40), palette)
	draw.Draw(first, first.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)

	second := image.NewPaletted(image.Rect(0, 0, 40, 40), palette)
	draw.Draw(second, second.Bounds(), image.NewUniform(blue), image.Point{}, draw.Src)

	moving := &gif.GIF{
		Image: []*image.Paletted{first, second}, Delay: []int{10, 10}, Config: image.Config{Width: 40, Height: 40, ColorModel: palette},
	}

	got, err := ForPrint(packed(t, func(out *bytes.Buffer) error { return gif.EncodeAll(out, moving) }), 0)
	if err != nil {
		t.Fatal(err)
	}

	if got.Size != image.Pt(40, 40) {
		t.Errorf("it is %v", got.Size)
	}

	showsQuarters(t, "a GIF", got.Shown, white, white, white, red)
}

func TestAPictureIsPrintedWithNoMorePointsThanPaperShows(t *testing.T) {
	for _, each := range []struct {
		size  image.Point
		wide  int
		shown image.Point
	}{
		{image.Pt(3000, 900), 0, image.Pt(2000, 600)},
		{image.Pt(900, 3000), 0, image.Pt(600, 2000)},
		{image.Pt(2000, 2000), 0, image.Pt(2000, 2000)},
		{image.Pt(20, 10), 0, image.Pt(20, 10)},
		{image.Pt(9000, 2), 0, image.Pt(2000, 1)},
		// Three hundred to the inch where it is drawn smaller than it is, and no more
		// than there are where it is drawn larger.
		{image.Pt(3000, 900), 64, image.Pt(200, 60)},
		{image.Pt(900, 3000), 64, image.Pt(200, 666)},
		{image.Pt(300, 90), 640, image.Pt(300, 90)},
		{image.Pt(3000, 900), 6400, image.Pt(2000, 600)},
	} {
		got, err := ForPrint(packed(t, func(out *bytes.Buffer) error {
			return png.Encode(out, quarters(each.size.X, each.size.Y, red, green, blue, white))
		}), each.wide)
		if err != nil {
			t.Fatal(err)
		}

		if got.Size != each.size || got.Shown.Bounds().Size() != each.shown {
			t.Errorf("one of %v drawn %d wide is said to be %v and has %v", each.size, each.wide, got.Size, got.Shown.Bounds().Size())
		}

		if each.shown.Y > 1 {
			showsQuarters(t, fmt.Sprint(each.size), got.Shown, red, green, blue, white)
		}
	}
}

func TestAPictureHeldOnItsSideIsAsWideAsItIsSeen(t *testing.T) {
	taken := quarters(3000, 900, red, green, blue, white)

	got, err := ForPrint(held(t, taken, 6, binary.BigEndian, "MM"), 64)
	if err != nil {
		t.Fatal(err)
	}

	if got.Size != image.Pt(900, 3000) || got.Shown.Bounds().Size() != image.Pt(200, 666) {
		t.Errorf("it is %v and has %v", got.Size, got.Shown.Bounds().Size())
	}
}

func TestAPointStandsForTheMeanOfThoseItIsMadeOf(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))

	// shared is how much of one stretch is in another.
	shared := func(from, to, first, last float64) float64 { return max(0, min(to, last)-max(from, first)) }

	for _, each := range []struct{ many, fewer image.Point }{
		{image.Pt(5, 4), image.Pt(3, 3)},
		{image.Pt(17, 11), image.Pt(4, 5)},
		{image.Pt(6, 6), image.Pt(2, 3)},
		{image.Pt(9, 1), image.Pt(4, 1)},
		{image.Pt(3, 4), image.Pt(3, 4)},
	} {
		shown := image.NewRGBA(image.Rectangle{Max: each.many})
		for at := range shown.Pix {
			shown.Pix[at] = uint8(random.IntN(256))
			if at%4 == 3 {
				shown.Pix[at] = 0xFF
			}
		}

		wide, high := float64(each.many.X)/float64(each.fewer.X), float64(each.many.Y)/float64(each.fewer.Y)
		got := onPaper(shown, each.many, each.fewer)

		for y := range each.fewer.Y {
			for x := range each.fewer.X {
				var mean [3]float64

				for row := range each.many.Y {
					for column := range each.many.X {
						share := shared(float64(column), float64(column+1), float64(x)*wide, float64(x+1)*wide) *
							shared(float64(row), float64(row+1), float64(y)*high, float64(y+1)*high) / (wide * high)
						for i := range mean {
							mean[i] += share * float64(shown.Pix[shown.PixOffset(column, row)+i])
						}
					}
				}

				for i, value := range got.Pix[got.PixOffset(x, y):][:3] {
					if apart := math.Abs(float64(value) - mean[i]); apart > 0.5+1e-9 {
						t.Errorf("of %v as %v, point %d, %d has %d for %v", each.many, each.fewer, x, y, value, mean[i])
					}
				}
			}
		}
	}
}

// A logo is printed as it was saved, with no more points than the copy the bar draws,
// and where there is none to print QubitDesk's mark stands there, on white like every
// picture that can be seen through.
func TestALogoIsPrintedAndTheMarkWhereThereIsNone(t *testing.T) {
	made := func(kind string, content []byte) string {
		return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(content)
	}

	wide := packed(t, func(out *bytes.Buffer) error { return png.Encode(out, quarters(2000, 500, red, green, blue, white)) })

	logo, err := LogoForPrint(made("image/png", wide))
	if err != nil {
		t.Fatal(err)
	}

	showsQuarters(t, "a logo", logo.Shown, red, green, blue, white)

	if across := logo.Shown.Bounds().Dx(); across > BannerWidth || across < BannerWidth-4 {
		t.Errorf("a logo 2000 points wide is printed with %d; want no more than the %d of the bar's copy, and no fewer than it takes",
			across, BannerWidth)
	}

	if logo.Photograph || logo.Size != image.Pt(2000, 500) {
		t.Errorf("a PNG is kept as a photograph: %t, and said to be %v", logo.Photograph, logo.Size)
	}

	for what, uri := range map[string]string{
		"none": "", "one that is no picture": made("image/png", []byte("no picture")), "one at an address": "https://example.com/logo.png",
	} {
		mark, err := LogoForPrint(uri)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}

		if size := mark.Shown.Bounds().Size(); size.X != size.Y || size.X < 200 {
			t.Errorf("for %s a picture of %v is printed; want the mark, which is square", what, size)
		}

		if corner := color.RGBAModel.Convert(mark.Shown.At(0, 0)); corner != white {
			t.Errorf("for %s the mark's corner is %v; want the paper's white", what, corner)
		}

		if middle := color.RGBAModel.Convert(mark.Shown.At(mark.Shown.Bounds().Dx()/2, 8)); middle == white {
			t.Errorf("for %s the mark's upper edge is white; want its tile", what)
		}
	}
}

func TestAPictureOfTooManyPointsIsNotPrinted(t *testing.T) {
	// How large a JPEG says it is stands five bytes into its frame, high before wide.
	sized := func(frame byte, between string, wide, high uint16) []byte {
		content := asJPEG(t, quarters(16, 16, red, green, blue, white))

		at := bytes.Index(content, []byte{0xFF, 0xC0})
		binary.BigEndian.PutUint16(content[at+5:], high)
		binary.BigEndian.PutUint16(content[at+7:], wide)
		content[at+1] = frame

		return bytes.Join([][]byte{content[:at], []byte(between), content[at:]}, nil)
	}

	for name, each := range map[string]struct {
		content []byte
		large   bool
	}{
		"a PNG of 64 megapixels":                  {solidPNG(t, 8000, 8000), true},
		"a JPEG of 27":                            {sized(0xC0, "", 6400, 4200), true},
		"a JPEG of 24":                            {sized(0xC0, "", 5712, 4284), false},
		"a layered JPEG of 24":                    {sized(layeredFrame, "", 5712, 4284), true},
		"a layered JPEG of 24, filled up":         {sized(layeredFrame, "\xFF\xFF\xFF", 5712, 4284), true},
		"a layered JPEG of 24, something between": {sized(layeredFrame, "ab\xFF\x00c\xFF\xD3", 5712, 4284), true},
		"a layered JPEG of 14":                    {sized(layeredFrame, "", 4480, 3136), false},
	} {
		_, err := ForPrint(each.content, 0)
		if large := err != nil && strings.Contains(err.Error(), "too large"); large != each.large {
			t.Errorf("%s: refused as too large: %v (%v)", name, large, err)
		}
	}
}
