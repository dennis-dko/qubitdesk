package pdftest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
)

// font is a font as a file describes it: what its letters say and how wide each of
// them stands, in thousandths of its size.
type font struct {
	called string
	says   map[uint16]string
	wide   map[uint16]float64
}

func (r *reader) font(to ref) (*font, error) {
	about, err := r.dictAt(to)
	if err != nil {
		return nil, err
	}

	inside, _ := about["DescendantFonts"].([]any)
	if about["Subtype"] != name("Type0") || about["Encoding"] != name("Identity-H") || len(inside) != 1 {
		return nil, fmt.Errorf("%v is no font of this application's", about)
	}

	letters, err := r.dictAt(inside[0])
	if err != nil {
		return nil, err
	}

	called, _ := about["BaseFont"].(name)
	made := &font{called: string(called), says: map[uint16]string{}, wide: map[uint16]float64{}}

	if err := made.widths(letters["W"]); err != nil {
		return nil, err
	}

	_, signs, err := r.stream(about["ToUnicode"])
	if err != nil {
		return nil, err
	}

	if err := made.signs(string(signs)); err != nil {
		return nil, err
	}

	described, err := r.dictAt(letters["FontDescriptor"])
	if err != nil {
		return nil, err
	}

	says, outlines, err := r.stream(described["FontFile2"])
	if err != nil {
		return nil, err
	}

	if says["Length1"] != float64(len(outlines)) || described["FontName"] != called || letters["BaseFont"] != called {
		return nil, fmt.Errorf("the font %s is not the one it says", called)
	}

	return made, nil
}

// widths reads how wide letters stand: a letter's number, and how wide it and those
// after it are.
func (f *font) widths(said any) error {
	list, _ := said.([]any)
	if len(list) == 0 || len(list)%2 != 0 {
		return fmt.Errorf("%s says of no letter how wide it is", f.called)
	}

	for i := 0; i < len(list); i += 2 {
		first, _ := list[i].(float64)
		wide, _ := list[i+1].([]any)

		for j, each := range numbers(wide) {
			f.wide[uint16(first)+uint16(j)] = each
		}
	}

	return nil
}

// signs reads the table of what letters say.
func (f *font) signs(table string) error {
	for part := range strings.SplitSeq(table, "endbfchar") {
		at := strings.Index(part, " beginbfchar\n")
		if at < 0 {
			continue
		}

		var many int
		if _, err := fmt.Sscan(part[strings.LastIndexByte(part[:at], '\n')+1:at], &many); err != nil {
			return err
		}

		rows := strings.Split(strings.TrimSpace(part[at+len(" beginbfchar\n"):]), "\n")
		if many != len(rows) || many > 100 {
			return fmt.Errorf("a table of %d signs says it holds %d", len(rows), many)
		}

		for _, row := range rows {
			s := &scanner{content: []byte(row)}

			letter, err := s.value()
			if err != nil {
				return err
			}

			sign, err := s.value()
			if err != nil {
				return err
			}

			code := asText(letter)
			if len(code) != 2 {
				return fmt.Errorf("%q names no letter", row)
			}

			f.says[uint16(code[0])<<8|uint16(code[1])] = signsOf(asText(sign))
		}
	}

	return nil
}

// picture puts a picture where the page asks for it.
func (d *drawing) picture(called any) error {
	pictures, _ := d.holds["XObject"].(dict)

	which, _ := called.(name)

	value, packed, err := d.object(pictures[string(which)])
	if err != nil {
		return err
	}

	about, _ := value.(dict)

	shown, err := unpacked(about, packed)
	if err != nil {
		return fmt.Errorf("the picture %s: %w", which, err)
	}

	if len(d.box) != 6 || d.box[1] != 0 || d.box[2] != 0 {
		return fmt.Errorf("the picture %s stands nowhere: %v", which, d.box)
	}

	size := shown.Bounds().Size()
	if about["Width"] != float64(size.X) || about["Height"] != float64(size.Y) {
		return fmt.Errorf("the picture %s is %v and says it is %v by %v", which, size, about["Width"], about["Height"])
	}

	d.page.Pictures = append(d.page.Pictures, Picture{
		X: d.box[4], Y: d.page.High - d.box[5] - d.box[3], Wide: d.box[0], High: d.box[3], Shown: shown,
	})

	return nil
}

func unpacked(about dict, packed []byte) (image.Image, error) {
	if about["Filter"] == name("DCTDecode") {
		return jpeg.Decode(bytes.NewReader(packed))
	}

	how, _ := about["DecodeParms"].(dict)
	if about["Filter"] != name("FlateDecode") || how["Predictor"] != 15.0 || how["Columns"] != about["Width"] {
		return nil, fmt.Errorf("it is packed as no other: %v", about)
	}

	// Points packed so are what a PNG holds, and are read as one once they have a
	// PNG's words around them.
	wide, _ := about["Width"].(float64)
	high, _ := about["Height"].(float64)

	header := binary.BigEndian.AppendUint32(nil, uint32(wide))
	header = append(binary.BigEndian.AppendUint32(header, uint32(high)), 8, 2, 0, 0, 0)

	whole := []byte("\x89PNG\r\n\x1a\n")
	for _, each := range []struct {
		called string
		body   []byte
	}{{"IHDR", header}, {"IDAT", packed}, {"IEND", nil}} {
		whole = binary.BigEndian.AppendUint32(whole, uint32(len(each.body)))
		said := append([]byte(each.called), each.body...)
		whole = append(whole, said...)
		whole = binary.BigEndian.AppendUint32(whole, crc32.ChecksumIEEE(said))
	}

	return png.Decode(bytes.NewReader(whole))
}
