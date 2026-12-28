package pdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
)

const (
	// pixel is how many points a pixel of a picture is wide: a screen's, of which
	// there are 96 to the inch and 72 points.
	pixel = 72.0 / 96

	// aLittle and mostToThePoint are when a picture is kept to the point: always
	// where that takes no more than so many bytes, and else while it takes no more
	// than so many for each of its points. The pictures of screens that were measured
	// took a tenth to six tenths of a byte, and the photographs a half to one and a
	// half, of which a tenth is left once they are packed as such.
	aLittle        = 64 << 10
	mostToThePoint = 0.75
)

// Picture is a picture as a file holds it.
type Picture struct {
	// wide and high are how large it stands where nothing else is asked, in points.
	wide, high float64

	points image.Point
	// about says how content is packed.
	about   string
	content []byte
}

// NewPicture takes a picture as it is to be printed, which is one without anything
// to see through. One that is a photograph is packed as photographs are, which loses
// what nobody sees; any other - a screen, a drawing - to the point, unless that shows
// it to be one as well: somebody may have saved a photograph as a PNG. size is how
// many pixels the picture had where it came from: what is printed may have fewer.
func NewPicture(shown image.Image, photograph bool, size image.Point) (*Picture, error) {
	made := &Picture{
		wide: pixel * float64(size.X), high: pixel * float64(size.Y), points: shown.Bounds().Size(),
	}

	var packed bytes.Buffer

	if !photograph {
		if err := png.Encode(&packed, shown); err != nil {
			return nil, fmt.Errorf("a picture could not be packed: %w", err)
		}

		content, err := pointsOf(packed.Bytes())
		if err != nil {
			return nil, err
		}

		if long := len(content); long <= aLittle || float64(long) <= mostToThePoint*float64(made.points.X*made.points.Y) {
			made.about = fmt.Sprintf("/Filter/FlateDecode/DecodeParms<</Predictor 15/Colors 3/Columns %d>>", made.points.X)
			made.content = content

			return made, nil
		}

		packed.Reset()
	}

	if err := jpeg.Encode(&packed, shown, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("a photograph could not be packed: %w", err)
	}

	made.about, made.content = "/Filter/DCTDecode", packed.Bytes()

	return made, nil
}

// errPacked is a picture whose points say more than how red, green and blue they are,
// which one does that can be seen through.
var errPacked = errors.New("a picture to be printed can be seen through, or was packed in a way a PDF does not know")

// pointsOf are the packed points in a PNG. A PDF packs points the same way, so
// they are taken over as they are, provided that the PNG says of each how red,
// green and blue it is and no more.
func pointsOf(content []byte) ([]byte, error) {
	const sign, header = 8, 8

	var packed []byte

	for at := sign; at+header <= len(content); {
		long := int(binary.BigEndian.Uint32(content[at:]))
		name, body := string(content[at+4:at+header]), content[at+header:]

		if long < 0 || long > len(body) {
			return nil, errPacked
		}

		switch name {
		case "IHDR":
			if long < 13 || body[8] != 8 || body[9] != 2 || body[12] != 0 {
				return nil, errPacked
			}
		case "IDAT":
			packed = append(packed, body[:long]...)
		}

		at += header + long + 4
	}

	if len(packed) == 0 {
		return nil, errPacked
	}

	return packed, nil
}

// object writes the picture under a number.
func (p *Picture) object(out *file, number int) {
	out.packed(number, fmt.Sprintf("/Type/XObject/Subtype/Image/Width %d/Height %d/ColorSpace/DeviceRGB/BitsPerComponent 8%s",
		p.points.X, p.points.Y, p.about), p.content)
}

// within is how large the picture is drawn where it is asked to be so wide - nought
// for as wide as it is - and there is no more room than that.
func (p *Picture) within(asked, wide, high float64) (width, height float64) {
	if asked <= 0 {
		asked = p.wide
	}

	scale := min(asked, wide) / p.wide
	scale = min(scale, high/p.high)

	return p.wide * scale, p.high * scale
}
