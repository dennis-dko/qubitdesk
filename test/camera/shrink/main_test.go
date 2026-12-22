package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A telephone's picture is made half as wide and half as high, and one already
// no wider than that is left byte for byte as it was, so running the camera's
// last step twice changes nothing the second time.
func TestAPictureIsMadeHalfATelephoneWideOnce(t *testing.T) {
	dir := tempdir.New(t)

	write := func(name string, w, h int) string {
		picture := image.NewRGBA(image.Rect(0, 0, w, h))
		for x := range w {
			picture.Set(x, h/2, color.RGBA{R: 200, A: 255})
		}

		var body bytes.Buffer
		if err := png.Encode(&body, picture); err != nil {
			t.Fatal(err)
		}

		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, body.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}

		return path
	}

	size := func(path string) image.Point {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		config, err := png.DecodeConfig(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		return image.Pt(config.Width, config.Height)
	}

	phone := write("phone.png", 1080, 2340)
	if err := shrink(phone); err != nil {
		t.Fatal(err)
	}

	if got := size(phone); got != image.Pt(540, 1170) {
		t.Errorf("a 1080 by 2340 picture became %v; want 540 by 1170", got)
	}

	small := write("small.png", 540, 1200)
	before, _ := os.ReadFile(small)

	if err := shrink(small); err != nil {
		t.Fatal(err)
	}

	if after, _ := os.ReadFile(small); !bytes.Equal(before, after) {
		t.Error("a picture already 540 wide was written again")
	}
}
