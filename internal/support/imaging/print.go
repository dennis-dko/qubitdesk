package imaging

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
)

const (
	// MaxPrintedPixels bounds what a picture may have to be printed: a telephone takes
	// photographs of twenty-four megapixels without asking. What is read of one is
	// four bytes for every pixel at the most, and eight in a PNG of twice the depth,
	// which is 200 MB for as long as it takes.
	MaxPrintedPixels = 25 << 20

	// maxLayeredPixels is the same bound for a JPEG sent as one that sharpens as it
	// loads. It is put together in memory, fifteen bytes for every pixel, however
	// small its file is.
	maxLayeredPixels = 14 << 20

	// printedSide is how many points of a picture are printed either way at the most:
	// what fits between the edges of a sheet of A4 at three hundred to the inch.
	printedSide = 2000

	// printedPoints is how many points are printed for every pixel a picture is wide
	// on a page: three hundred to the inch, of which there are ninety-six pixels.
	printedPoints = 300.0 / 96

	// markSide is how many points QubitDesk's mark is printed with, which stands on a
	// sheet about as large as a thumbnail.
	markSide = 256
)

// Printed is a picture made ready for paper.
type Printed struct {
	// Shown is what is to be seen of it: the right way up, with nothing to see
	// through, and with no more points than paper has a use for.
	Shown image.Image

	// Photograph says that it was kept as photographs are, which gives up a little of
	// every point for a fraction of the room.
	Photograph bool

	// Size is how many points it had, the right way up.
	Size image.Point
}

// ForPrint reads a picture of any kind a browser shows and makes it ready for paper:
// of one that moves the first moment, on white what lets something be seen through,
// and upright what a camera held on its side took - as a browser shows it.
//
// wide is how many pixels wide it stands on the page, and nought where it stands as
// wide as it is. It has no more points than paper shows of one so wide, so that
// what a page holds is bounded by the page: a photograph drawn as small as an icon
// does not bring three million points along.
func ForPrint(content []byte, wide int) (Printed, error) {
	kinds := make([]string, 0, len(formats))
	for kind := range formats {
		kinds = append(kinds, kind)
	}

	most := MaxPrintedPixels
	if _, layered := segmentOf(content, layeredFrame, ""); layered {
		most = maxLayeredPixels
	}

	shown, err := pointsOf(content, most, kinds...)
	if err != nil {
		return Printed{}, err
	}

	size, err := sizeOf(content, kinds...)
	if err != nil {
		return Printed{}, err
	}

	held, upright := holds[orientationIn(content)], size
	if held.turned {
		upright = image.Pt(size.Y, size.X)
	}

	scale := min(1, float64(printedSide)/float64(max(size.X, size.Y)))
	if wide > 0 {
		scale = min(scale, printedPoints*float64(wide)/float64(upright.X))
	}

	fewer := image.Pt(max(1, int(float64(size.X)*scale)), max(1, int(float64(size.Y)*scale)))
	kind := TypeOf(content)

	return Printed{
		Shown: held.upright(onPaper(shown, size, fewer)), Size: upright,
		Photograph: kind == "image/jpeg" || kind == "image/webp" && bytes.HasPrefix(content[12:], []byte("VP8 ")),
	}, nil
}

// LogoForPrint makes an installation's logo ready for paper, inline as its settings
// keep it, and QubitDesk's mark in its place where there is none or none that can be
// read. It has no more points than the copy the bar draws, which a logo saved before
// there were copies would bring along.
func LogoForPrint(dataURI string) (Printed, error) {
	wide := BannerWidth / printedPoints

	if content, _, ok := decodeDataURI(dataURI); ok {
		if logo, err := ForPrint(content, int(wide)); err == nil {
			return logo, nil
		}
	}

	mark, err := MarkPNG(markSide)
	if err != nil {
		return Printed{}, err
	}

	return ForPrint(mark, 0)
}

// onPaper is a picture on white with as few points as are asked for, each the mean
// of those it stands for. size is the picture's own rather than that of what was
// read of it: the first moment of one that moves may be a part of it.
//
// It takes one row after the other. The scaler the logos go through keeps thirty-two
// bytes of every point between its two passes, which came to 270 MB for a
// telephone's photograph.
func onPaper(shown image.Image, size, fewer image.Point) *image.RGBA {
	const colors = 3

	out := image.NewRGBA(image.Rectangle{Max: fewer})
	row := image.NewRGBA(image.Rect(0, 0, size.X, 1))
	columns, rows := sharesOf(size.X, fewer.X), sharesOf(size.Y, fewer.Y)

	across := make([]uint64, colors*fewer.X)
	this, next := make([]uint64, len(across)), make([]uint64, len(across))
	whole := uint64(size.X) * uint64(size.Y)

	for y, line := range rows {
		draw.Draw(row, row.Rect, image.White, image.Point{}, draw.Src)
		draw.Draw(row, row.Rect, shown, image.Pt(0, y), draw.Over)
		clear(across)

		for x, one := range columns {
			for i, value := range row.Pix[4*x:][:colors] {
				across[colors*one.into+i] += uint64(value) * one.here

				if one.next > 0 {
					across[colors*(one.into+1)+i] += uint64(value) * one.next
				}
			}
		}

		for i, sum := range across {
			this[i] += sum * line.here
			next[i] += sum * line.next
		}

		if y+1 < len(rows) && rows[y+1].into == line.into {
			continue
		}

		to := out.Pix[out.PixOffset(0, line.into):]
		for x := range fewer.X {
			for i := range colors {
				to[4*x+i] = uint8((this[colors*x+i] + whole/2) / whole)
			}

			to[4*x+colors] = 0xFF
		}

		this, next = next, this
		clear(next)
	}

	return out
}

// share says where one of many points goes that are made fewer: into which of the
// fewer, how much of it, and how much of it into the one after.
type share struct {
	into       int
	here, next uint64
}

// sharesOf divides many points among fewer, or as many. What goes into each of the
// fewer comes to many.
func sharesOf(many, fewer int) []share {
	shares := make([]share, many)

	for i := range shares {
		into := i * fewer / many
		over := max(0, (i+1)*fewer-(into+1)*many)
		shares[i] = share{into: into, here: uint64(fewer - over), next: uint64(over)}
	}

	return shares
}

// hold is how a camera was held when it took a picture: whether what it calls a row
// is a column, and which way round either runs.
type hold struct {
	turned, across, down bool
}

// holds are the ways a camera can be held, by the numbers it notes them under.
var holds = map[uint16]hold{
	2: {across: true},
	3: {across: true, down: true},
	4: {down: true},
	5: {turned: true},
	6: {turned: true, down: true},
	7: {turned: true, across: true, down: true},
	8: {turned: true, across: true},
}

// upright turns what a camera took the right way up.
func (h hold) upright(taken *image.RGBA) *image.RGBA {
	if h == (hold{}) {
		return taken
	}

	wide, high := taken.Bounds().Dx(), taken.Bounds().Dy()

	size := image.Rect(0, 0, wide, high)
	if h.turned {
		size = image.Rect(0, 0, high, wide)
	}

	out := image.NewRGBA(size)

	for y := range size.Dy() {
		for x := range size.Dx() {
			column, row := x, y
			if h.turned {
				column, row = y, x
			}

			if h.across {
				column = wide - 1 - column
			}

			if h.down {
				row = high - 1 - row
			}

			copy(out.Pix[out.PixOffset(x, y):][:4], taken.Pix[taken.PixOffset(column, row):][:4])
		}
	}

	return out
}

// The marks between the parts of a JPEG, each behind a byte of FF: the two kinds of
// part that are asked for - what a camera noted, and the frame of one that sharpens
// as it loads -, where the picture itself begins or everything ends, behind which
// there is nothing more to find, and the first and last of those that have no part.
const (
	cameraNotes  = 0xE1
	layeredFrame = 0xC2

	pictureScan  = 0xDA
	pictureEnd   = 0xD9
	firstRestart = 0xD0
	lastRestart  = 0xD7
)

// segmentOf is what follows such a beginning in the first part of a JPEG of one kind
// that has it, and says whether there is any.
//
// It walks over a file as the reader of pictures does, past anything that stands
// between two parts, or a file with a byte too many would be one thing here and
// another one there.
func segmentOf(content []byte, kind byte, beginning string) ([]byte, bool) {
	if !bytes.HasPrefix(content, []byte("\xFF\xD8")) {
		return nil, false
	}

	for at := 2; at+4 <= len(content); {
		mark := content[at+1]
		if content[at] != 0xFF || mark == 0xFF || mark == 0 {
			at++

			continue
		}

		at += 2

		if mark >= firstRestart && mark <= lastRestart {
			continue
		}

		long := int(binary.BigEndian.Uint16(content[at:]))
		if mark == pictureScan || mark == pictureEnd || long < 2 || at+long > len(content) {
			break
		}

		said, begins := bytes.CutPrefix(content[at+2:at+long], []byte(beginning))
		if mark == kind && begins {
			return said, true
		}

		at += long
	}

	return nil, false
}

// orientationIn is the number a camera notes its hold under, and nought where it
// noted none. Its notes are a small TIFF file: a table of entries of twelve bytes,
// each behind its number, in whichever order of bytes the camera writes.
func orientationIn(content []byte) uint16 {
	const orientation, entry = 0x0112, 12

	// A program that changed the picture may have put notes of its own before them.
	notes, _ := segmentOf(content, cameraNotes, "Exif\x00\x00")
	if len(notes) < 8 {
		return 0
	}

	var order binary.ByteOrder = binary.LittleEndian
	if bytes.HasPrefix(notes, []byte("MM")) {
		order = binary.BigEndian
	}

	table := uint64(order.Uint32(notes[4:]))
	if table+2 > uint64(len(notes)) {
		return 0
	}

	entries := notes[table+2:]

	for range order.Uint16(notes[table:]) {
		if len(entries) < entry {
			break
		}

		if order.Uint16(entries) == orientation {
			return order.Uint16(entries[8:])
		}

		entries = entries[entry:]
	}

	return 0
}
