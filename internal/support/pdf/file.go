package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

// file is a PDF as it is written: one object after another, each by its number,
// and at the end a table of where each begins.
type file struct {
	bytes.Buffer

	begins []int
}

func newFile() *file {
	out := &file{}
	// The four signs behind the version say that this is no text, so that nothing
	// on the way turns its line ends round.
	out.WriteString("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")

	return out
}

// reserve takes the next number, for an object others name before it is written.
func (f *file) reserve() int {
	f.begins = append(f.begins, 0)

	return len(f.begins)
}

// object writes what a number stands for.
func (f *file) object(number int, said string) {
	f.begins[number-1] = f.Len()
	fmt.Fprintf(&f.Buffer, "%d 0 obj\n%s\nendobj\n", number, said)
}

// stream writes content under a number, packed, with what more there is to say
// about it.
func (f *file) stream(number int, more string, content []byte) error {
	packed, err := deflated(content)
	if err != nil {
		return err
	}

	f.packed(number, more+"/Filter/FlateDecode", packed)

	return nil
}

// packed writes content that is packed already, as about says it is.
func (f *file) packed(number int, about string, content []byte) {
	f.begins[number-1] = f.Len()
	fmt.Fprintf(&f.Buffer, "%d 0 obj\n<<%s/Length %d>>\nstream\n", number, about, len(content))
	f.Write(content)
	f.WriteString("\nendstream\nendobj\n")
}

// end writes the table of where each object begins, and which two a reader starts
// at.
func (f *file) end(catalog, about int) {
	table := f.Len()
	fmt.Fprintf(&f.Buffer, "xref\n0 %d\n0000000000 65535 f \n", len(f.begins)+1)

	for _, at := range f.begins {
		fmt.Fprintf(&f.Buffer, "%010d 00000 n \n", at)
	}

	fmt.Fprintf(&f.Buffer, "trailer\n<</Size %d/Root %d 0 R/Info %d 0 R>>\nstartxref\n%d\n%%%%EOF\n",
		len(f.begins)+1, catalog, about, table)
}

func deflated(content []byte) ([]byte, error) {
	var packed bytes.Buffer

	writer := zlib.NewWriter(&packed)
	if _, err := writer.Write(content); err != nil {
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	return packed.Bytes(), nil
}

// number writes a length to the hundredth of a point, finer than any printer.
func number(length float64) string {
	rounded := math.Round(length*100) / 100
	if rounded == 0 {
		// Which may be a nought with a sign.
		return "0"
	}

	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// words writes a text a reader shows about the file, in any script.
func words(text string) string {
	return "<FEFF" + strings.ToUpper(hex.EncodeToString(wide(text))) + ">"
}

// wide is a text by two bytes a sign, the way a PDF says every script.
func wide(text string) []byte {
	var out []byte

	for _, unit := range utf16.Encode([]rune(text)) {
		out = append(out, byte(unit>>8), byte(unit))
	}

	return out
}

// address writes where a link leads. A PDF knows an address by plain signs alone,
// so what is none is escaped as an address escapes it, and its own marks for where
// a text begins and ends as a PDF does.
func address(link string) string {
	var out strings.Builder

	out.WriteByte('(')

	for _, sign := range []byte(link) {
		switch {
		case sign <= ' ' || sign > '~':
			fmt.Fprintf(&out, "%%%02X", sign)
		case strings.IndexByte(`()\`, sign) >= 0:
			out.WriteByte('\\')
			out.WriteByte(sign)
		default:
			out.WriteByte(sign)
		}
	}

	out.WriteByte(')')

	return out.String()
}
