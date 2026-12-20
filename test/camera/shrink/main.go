package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
)

// width is how wide a picture is made: half of a 1080-pixel telephone, whose
// 411 dp the README's pictures show.
const width = 540

func main() {
	for _, name := range os.Args[1:] {
		if err := shrink(name); err != nil {
			fmt.Fprintf(os.Stderr, "shrink: %s: %v\n", name, err)
			os.Exit(1)
		}
	}
}

// shrink writes the picture at name again, width pixels wide in its own
// proportions. One that is no wider is left as it is, so a picture shrunk once
// is not touched by the next run.
func shrink(name string) error {
	body, err := os.ReadFile(name)
	if err != nil {
		return err
	}

	picture, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		return err
	}

	bounds := picture.Bounds()
	if bounds.Dx() <= width {
		return nil
	}

	scaled := image.NewRGBA(image.Rect(0, 0, width, bounds.Dy()*width/bounds.Dx()))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), picture, bounds, draw.Src, nil)

	var out bytes.Buffer

	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, scaled); err != nil {
		return err
	}

	return os.WriteFile(name, out.Bytes(), 0o644)
}
