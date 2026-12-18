package imaging

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

// gradient is an image that compresses as a photograph does rather than to
// nothing.
func gradient(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: 140, A: 255})
		}
	}

	return img
}

// photograph is a JPEG with notes in it where a camera writes them: an Exif
// segment straight after the start of the image, carrying where it was taken.
func photograph(t *testing.T, width, height int) string {
	t.Helper()

	var body bytes.Buffer

	if err := jpeg.Encode(&body, gradient(width, height), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}

	notes := []byte("Exif\x00\x00GPS 52.5200N 13.4050E")
	segment := append([]byte{0xFF, 0xE1, byte((len(notes) + 2) >> 8), byte(len(notes) + 2)}, notes...)

	raw := body.Bytes()
	withNotes := append(append(append([]byte{}, raw[:2]...), segment...), raw[2:]...)

	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(withNotes)
}

// pngOf is a PNG of the given size as a data URI.
func pngOf(t *testing.T, width, height int) string {
	t.Helper()

	var body bytes.Buffer

	if err := png.Encode(&body, gradient(width, height)); err != nil {
		t.Fatal(err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(body.Bytes())
}

// bytesOf is what a data URI carries.
func bytesOf(t *testing.T, dataURI string) []byte {
	t.Helper()

	_, encoded, _ := strings.Cut(dataURI, ",")

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("not base64: %v", err)
	}

	return raw
}

// A picture kept to choose another part of later is written out again, so that
// nothing of the file but its pixels is kept - not what the camera noted beside
// them, the place among it - and a photograph stays a JPEG, which as a PNG would
// be several times the size.
func TestAPictureIsWrittenOutAgainWithoutItsCamerasNotes(t *testing.T) {
	source := photograph(t, 640, 480)

	if !bytes.Contains(bytesOf(t, source), []byte("GPS")) {
		t.Fatal("the photograph carries no notes for the test to see go")
	}

	kept, err := Recode(source, 1024)
	if err != nil {
		t.Fatalf("recode: %v", err)
	}

	if !strings.HasPrefix(kept, "data:image/jpeg;base64,") {
		t.Errorf("a photograph came back as %.30s, want a JPEG", kept)
	}

	if raw := bytesOf(t, kept); bytes.Contains(raw, []byte("Exif")) || bytes.Contains(raw, []byte("GPS")) {
		t.Error("the camera's notes were kept with the picture")
	}

	if got := decode(t, kept).Bounds().Size(); got != image.Pt(640, 480) {
		t.Errorf("a photograph within the bound came back %v, want it at its own 640x480", got)
	}
}

// A picture larger than the bound is kept at the bound, keeping its shape; a
// smaller one is kept at its own size rather than blown up, and a PNG stays a
// PNG, because a JPEG has nothing to see through.
func TestAPictureIsKeptNoLargerThanTheBound(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		want          image.Point
	}{
		{"a large picture", 2000, 1000, image.Pt(1024, 512)},
		{"a small one", 300, 200, image.Pt(300, 200)},
	} {
		kept, err := Recode(pngOf(t, tc.width, tc.height), 1024)
		if err != nil {
			t.Fatalf("%s: recode: %v", tc.name, err)
		}

		if !strings.HasPrefix(kept, "data:image/png;base64,") {
			t.Errorf("%s came back as %.30s, want a PNG", tc.name, kept)
		}

		if got := decode(t, kept).Bounds().Size(); got != tc.want {
			t.Errorf("%s came back %v, want %v", tc.name, got, tc.want)
		}
	}
}

// What arrives is held to what a logo is: a PNG or a JPEG, and no more pixels
// than the scaler will take - asked of the header, before anything is decoded.
func TestARecodeRefusesWhatAFitRefuses(t *testing.T) {
	huge := "data:image/png;base64," + base64.StdEncoding.EncodeToString(solidPNG(t, 5000, 5000))

	for name, uri := range map[string]string{
		"a drawing":                "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>")),
		"not an image":             "a picture",
		"too many pixels":          huge,
		"bytes that are not a PNG": "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("not a png")),
	} {
		if _, err := Recode(uri, 1024); err == nil {
			t.Errorf("%s was recoded rather than refused", name)
		}
	}
}
