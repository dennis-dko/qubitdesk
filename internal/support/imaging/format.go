package imaging

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"slices"

	"golang.org/x/image/bmp"
	"golang.org/x/image/webp"
)

// format is how one kind of picture is read: how large it is, out of the first of
// its bytes, and what it shows.
type format struct {
	size   func(io.Reader) (image.Config, error)
	points func(io.Reader) (image.Image, error)
}

// formats are the kinds of picture there are, by the types TypeOf knows.
//
// Each is read by its own reader rather than by the image package's Decode, which
// reads whatever any part of the binary has taught it: a logo is one of two of
// these because it is read as one of two, and not because nobody has imported a
// third yet.
var formats = map[string]format{
	"image/bmp":  {bmp.DecodeConfig, bmp.Decode},
	"image/gif":  {gif.DecodeConfig, gif.Decode},
	"image/jpeg": {jpeg.DecodeConfig, jpeg.Decode},
	"image/png":  {png.DecodeConfig, png.Decode},
	"image/webp": {webp.DecodeConfig, webp.Decode},
}

// sizeOf reads how many pixels a picture of one of these kinds has either way.
//
// The header alone is read, which takes no measurable time on a file of any size.
func sizeOf(content []byte, kinds ...string) (image.Point, error) {
	kind := TypeOf(content)
	if !slices.Contains(kinds, kind) {
		return image.Point{}, fmt.Errorf("the picture is none of %v", kinds)
	}

	config, err := formats[kind].size(bytes.NewReader(content))
	if err != nil {
		return image.Point{}, fmt.Errorf("the picture could not be read: %w", err)
	}

	if config.Width <= 0 || config.Height <= 0 {
		return image.Point{}, fmt.Errorf("the picture has no size")
	}

	return image.Pt(config.Width, config.Height), nil
}

// pointsOf reads what a picture of one of these kinds shows, and refuses one of
// more than so many pixels before it does.
//
// Bounded on width times height rather than on either side, because it is the
// product that is allocated: a 40000 by 400 strip costs the same as a square of the
// same area.
func pointsOf(content []byte, most int, kinds ...string) (image.Image, error) {
	size, err := sizeOf(content, kinds...)
	if err != nil {
		return nil, err
	}

	if size.X*size.Y > most {
		return nil, fmt.Errorf("the picture is too large at %dx%d pixels; at most %d "+
			"megapixels are read", size.X, size.Y, most>>20)
	}

	shown, err := formats[TypeOf(content)].points(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("the picture could not be read: %w", err)
	}

	return shown, nil
}
