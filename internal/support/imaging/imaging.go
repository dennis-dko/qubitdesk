package imaging

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"

	// Registered for image.Decode. These two and no others, which is what a logo
	// may be.
	_ "image/jpeg"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
)

// The sizes a logo is kept in.
//
// Each is twice what the screen draws, because a screen at twice the density
// draws twice as many pixels for the same box - and an image at exactly the CSS
// size is soft on every laptop made in the last ten years.
//
// Derived once, when the logo is saved, rather than per request: a wordmark is a
// few thousand pixels across, and scaling it down is not free. What is stored is
// then what is served, which also means a restart has nothing to redo.
const (
	// HeaderWidth and HeaderHeight are the box the bar drew the logo in at 220 by
	// 40, before it took the banner's copy. Nothing on screen draws this one now;
	// it is still made because the branding answer has always carried it.
	HeaderWidth, HeaderHeight = 440, 80

	// BannerWidth and BannerHeight fit the left of the bar, which draws the logo at
	// up to 328 by 96.
	BannerWidth, BannerHeight = 656, 192
)

// Crop is the part of a logo one place uses, as fractions of the whole.
//
// Fractions rather than pixels so it survives everything about the file it came
// from: it is chosen against the image on screen, which is some size the browser
// picked, and applied to the original, which is another. Pixels would have to be
// converted at both ends and would be wrong the moment either changed.
//
// The zero value means the whole image, which is what every logo starts as and
// what the great majority keep.
type Crop struct {
	X, Y, W, H float64
}

// Whole reports whether this crop selects everything, which is the default.
func (c Crop) Whole() bool {
	return c.W <= 0 || c.H <= 0 || (c.X <= 0 && c.Y <= 0 && c.W >= 1 && c.H >= 1)
}

// apply returns the part of the image this crop names.
func (c Crop) apply(source image.Image) image.Image {
	if c.Whole() {
		return source
	}

	bounds := source.Bounds()

	// Clamped rather than trusted: this arrives from a browser, and a rectangle
	// reaching outside the image would be a panic in the scaler rather than a
	// refusal anybody could act on.
	left := bounds.Min.X + int(clamp(c.X)*float64(bounds.Dx()))
	top := bounds.Min.Y + int(clamp(c.Y)*float64(bounds.Dy()))
	width := int(clamp(c.W) * float64(bounds.Dx()))
	height := int(clamp(c.H) * float64(bounds.Dy()))

	wanted := image.Rect(left, top, left+width, top+height).Intersect(bounds)

	// A selection that came out empty - a stray drag, a rounding error on a very
	// small image - is the whole image rather than nothing.
	if wanted.Dx() < 1 || wanted.Dy() < 1 {
		return source
	}

	type subImager interface {
		SubImage(image.Rectangle) image.Image
	}

	if sub, ok := source.(subImager); ok {
		return sub.SubImage(wanted)
	}

	// A decoder that does not offer SubImage: copy the part out instead.
	out := image.NewRGBA(image.Rect(0, 0, wanted.Dx(), wanted.Dy()))
	draw.Draw(out, out.Bounds(), source, wanted.Min, draw.Src)

	return out
}

func clamp(v float64) float64 {
	return min(max(v, 0), 1)
}

// Fit scales an image to fit inside the given box, without cropping, and returns
// it as a PNG data URI.
//
// Nothing is cut: a wordmark keeps its proportions and gains transparent bands
// where the box is a different shape. The alternative is cropping to the box,
// which for a logo means keeping whichever part happens to be in the middle -
// which is why the part is chosen rather than guessed, and passed in.
func Fit(dataURI string, crop Crop, width, height int) (string, error) {
	decoded, _, ok := decodeDataURI(dataURI)
	if !ok {
		return "", fmt.Errorf("the logo is not an inline image")
	}

	converted, err := fitInto(decoded, crop, width, height)
	if err != nil {
		return "", err
	}

	return "data:image/png;base64," +
		base64.StdEncoding.EncodeToString(converted), nil
}

// MaxPixels bounds what a logo may decode to, in pixels.
//
// The size limit on a logo is 256 KB, and until this was added that was the only
// limit: nothing said what those bytes were allowed to become. A PNG of one flat
// colour compresses at about 1250:1, so 8000 by 8000 encodes to 199 KB - inside
// the limit - and decodes to 244 MB. Measured rather than estimated. Saving the
// appearance then decodes the stored logo once per derivative.
//
// Sixteen megapixels is 4096 by 4096, which is four times across what the comment
// at the top of this file already called the sensible ceiling ("a few thousand
// pixels across"), and around sixty times the largest box anything here scales
// into. A logo bigger than that is a mistake or an attack, and in neither case is
// scaling it the right answer.
const MaxPixels = 16 << 20

// PixelsIn is how many pixels a stored logo would decode to.
//
// The fact, not the policy: what counts as too many is decided beside the other
// things decided about a logo - that it is a raster image, and that it is under
// 256 KB - rather than here. What this package will not do either way is scale
// something enormous, which refuseTooManyPixels enforces on the way in.
//
// The header alone is read, so this costs nothing on an ordinary file.
func PixelsIn(dataURI string) (int, error) {
	body, _, ok := decodeDataURI(dataURI)
	if !ok {
		return 0, fmt.Errorf("the logo is not an inline image")
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("the logo could not be read as an image: %w", err)
	}

	if config.Width <= 0 || config.Height <= 0 {
		return 0, fmt.Errorf("the logo has no size")
	}

	return config.Width * config.Height, nil
}

// refuseTooManyPixels reads the header and stops before the pixels.
//
// image.DecodeConfig parses only enough to answer the dimensions, which on the
// file above took no measurable time - so this costs nothing on an ordinary logo
// and is the whole defence on a crafted one. Bounded on width times height rather
// than on either side, because it is the product that is allocated: a 40000 by 400
// strip costs the same as a square of the same area.
func refuseTooManyPixels(body []byte) error {
	config, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("the logo could not be read as an image: %w", err)
	}

	if config.Width <= 0 || config.Height <= 0 {
		return fmt.Errorf("the logo has no size")
	}

	if config.Width*config.Height > MaxPixels {
		return fmt.Errorf("the logo is too large at %dx%d pixels; at most %d "+
			"megapixels are accepted", config.Width, config.Height, MaxPixels>>20)
	}

	return nil
}

// fitInto scales an image to fit inside a box, as a PNG.
//
// The result is the image at its scaled size and nothing more - no transparent
// margin out to the box, because the bar places the logo itself and a margin
// would only fight it for room.
func fitInto(body []byte, crop Crop, boxWidth, boxHeight int) ([]byte, error) {
	scaled, err := scaledInto(body, crop, boxWidth, boxHeight)
	if err != nil {
		return nil, err
	}

	var out bytes.Buffer

	if err := png.Encode(&out, scaled); err != nil {
		return nil, fmt.Errorf("the logo could not be written: %w", err)
	}

	return out.Bytes(), nil
}

// scaledInto is the part of an image a crop names, scaled to fit inside a box,
// for fitInto and Recode alike - so that both decode only past the pixel bound.
func scaledInto(body []byte, crop Crop, boxWidth, boxHeight int) (*image.RGBA, error) {
	if err := refuseTooManyPixels(body); err != nil {
		return nil, err
	}

	decoded, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("the logo could not be read as an image: %w", err)
	}

	source := crop.apply(decoded)
	bounds := source.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, fmt.Errorf("the logo has no size")
	}

	// The largest fit inside the box, keeping the proportions.
	//
	// Never enlarged: a small mark blown up to fill a banner is a blurred small
	// mark, and the box is a ceiling rather than a target.
	scale := min(
		float64(boxWidth)/float64(bounds.Dx()),
		float64(boxHeight)/float64(bounds.Dy()),
	)

	scale = min(scale, 1)

	width := max(1, int(float64(bounds.Dx())*scale))
	height := max(1, int(float64(bounds.Dy())*scale))

	// Transparent, so a logo that is not rectangular keeps its shape against
	// whatever is drawn behind it - the bar is light in one theme and dark in the
	// other, and a white box would be wrong in one of them.
	scaled := image.NewRGBA(image.Rect(0, 0, width, height))

	// CatmullRom because this is almost always a large reduction - a hundred
	// source pixels to one - and the cheap samplers turn thin strokes into gaps at
	// that ratio, which is exactly what a wordmark is made of.
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), source, bounds, draw.Over, nil)

	return scaled, nil
}

// decodeDataURI unpacks an inline image.
//
// Only base64 PNG and JPEG, which is what a logo may be. Anything else is not
// decoded rather than passed through: what comes out of here is drawn as an
// image, and a type somebody else chose is how that stops being one.
func decodeDataURI(uri string) (body []byte, contentType string, ok bool) {
	head, encoded, found := strings.Cut(uri, ",")
	if !found || !strings.HasSuffix(head, ";base64") {
		return nil, "", false
	}

	kind := strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")

	switch kind {
	case "image/png", "image/jpeg":
	default:
		return nil, "", false
	}

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) == 0 {
		return nil, "", false
	}

	return decoded, kind, true
}

// Recode writes a picture out again at no more than side pixels either way, to
// be kept as what another part of it can be chosen from later.
//
// Decoded and written out rather than kept as it arrived, so that nothing of the
// file survives but its pixels: none of what a camera notes beside them, which on
// a telephone includes where the picture was taken. In the format it came in,
// because a photograph written out as a PNG is several times the JPEG it was, and
// a PNG written out as a JPEG loses whatever was see-through.
func Recode(dataURI string, side int) (string, error) {
	body, contentType, ok := decodeDataURI(dataURI)
	if !ok {
		return "", fmt.Errorf("the picture is not an inline image")
	}

	scaled, err := scaledInto(body, Crop{}, side, side)
	if err != nil {
		return "", err
	}

	var out bytes.Buffer

	if contentType == "image/jpeg" {
		// The quality the page writes a photograph at before sending it.
		if err := jpeg.Encode(&out, scaled, &jpeg.Options{Quality: 90}); err != nil {
			return "", fmt.Errorf("the picture could not be written: %w", err)
		}

		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
	}

	if err := png.Encode(&out, scaled); err != nil {
		return "", fmt.Errorf("the picture could not be written: %w", err)
	}

	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}
