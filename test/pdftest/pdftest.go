package pdftest

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// File is a PDF as it was read back.
type File struct {
	Title, Language string
	Created         time.Time

	Pages []Page
}

// Page is one of its pages. Every place on it is counted from its upper left corner
// in points, and everything stands in the order it was drawn in.
type Page struct {
	Wide, High float64

	Words    []Words
	Links    []Link
	Pictures []Picture
	Grounds  []Ground
}

// Words are words drawn in one go: X is where they begin, Y the line they stand on
// and Wide how far they reach.
type Words struct {
	Text string
	Font string

	X, Y, Size, Wide float64

	// Color is what they are drawn in, as a page writes one.
	Color string
}

// Link is a part of a page that leads somewhere.
type Link struct {
	To string

	X, Y, Wide, High float64
}

// Picture is a picture as it stands on a page, with its own points.
type Picture struct {
	X, Y, Wide, High float64

	Shown image.Image
}

// Ground is a filled part of a page, a line being a thin one.
type Ground struct {
	X, Y, Wide, High float64

	Color string
}

// Text is what the page says from its top to its bottom, a line each, with a space
// where words stand apart and a tab where they do so by more than a letter.
func (p Page) Text() string {
	var out strings.Builder

	for i, each := range p.Words {
		if i > 0 {
			before := p.Words[i-1]
			gap := each.X - before.X - before.Wide

			switch same := max(each.Size, before.Size) * 0.6; {
			case each.Y-before.Y > same || before.Y-each.Y > same || gap < -1:
				out.WriteByte('\n')
			case gap > max(each.Size, before.Size):
				out.WriteByte('\t')
			case gap > 1 && !strings.HasSuffix(before.Text, " "):
				out.WriteByte(' ')
			}
		}

		out.WriteString(each.Text)
	}

	return out.String()
}

// Text is what all of its pages say.
func (f File) Text() string {
	pages := make([]string, 0, len(f.Pages))
	for _, each := range f.Pages {
		pages = append(pages, each.Text())
	}

	return strings.Join(pages, "\n")
}

// Read reads a file back, and fails the test where it is not as a PDF has to be.
func Read(t testing.TB, content []byte) File {
	t.Helper()

	read, err := readFile(content)
	if err != nil {
		t.Fatalf("this is no PDF anybody could open: %v", err)
	}

	return read
}

// reader is a file with its objects found.
type reader struct {
	content []byte
	begins  []int
	fonts   map[ref]*font
}

func readFile(content []byte) (File, error) {
	if !bytes.HasPrefix(content, []byte("%PDF-1.7\n")) {
		return File{}, fault{0, "it does not begin as one"}
	}

	r := &reader{content: content, fonts: map[ref]*font{}}

	trailer, err := r.table()
	if err != nil {
		return File{}, err
	}

	catalog, err := r.dictAt(trailer["Root"])
	if err != nil {
		return File{}, err
	}

	about, err := r.dictAt(trailer["Info"])
	if err != nil {
		return File{}, err
	}

	created, err := time.Parse("D:20060102150405Z", asText(about["CreationDate"]))
	if err != nil {
		return File{}, err
	}

	made := File{Title: signsOf(asText(about["Title"])), Language: signsOf(asText(catalog["Lang"])), Created: created}

	tree, err := r.dictAt(catalog["Pages"])
	if err != nil {
		return File{}, err
	}

	kids, _ := tree["Kids"].([]any)
	if tree["Count"] != float64(len(kids)) {
		return File{}, fmt.Errorf("it says it has %v pages and has %d", tree["Count"], len(kids))
	}

	for i, each := range kids {
		one, err := r.page(tree, each)
		if err != nil {
			return File{}, fmt.Errorf("page %d: %w", i+1, err)
		}

		made.Pages = append(made.Pages, one)
	}

	holds, err := r.dictAt(tree["Resources"])
	if err != nil {
		return File{}, err
	}

	if fonts, _ := holds["Font"].(dict); len(fonts) != len(r.fonts) {
		return File{}, fmt.Errorf("it carries %d fonts and is written in %d", len(fonts), len(r.fonts))
	}

	return made, nil
}

// table reads where each object begins and what a reader starts at.
func (r *reader) table() (dict, error) {
	at := bytes.LastIndex(r.content, []byte("startxref"))
	if at < 0 || !bytes.HasSuffix(r.content, []byte("%%EOF\n")) {
		return nil, fault{len(r.content), "it does not end as one"}
	}

	var from int
	if _, err := fmt.Sscanf(string(r.content[at:]), "startxref\n%d", &from); err != nil {
		return nil, err
	}

	s := &scanner{content: r.content, at: from}
	if !s.took("xref") {
		return nil, fault{from, "no table where the file says it is"}
	}

	if first := s.word(); first != "0" {
		return nil, fault{s.at, "a table that does not begin with the first object"}
	}

	var many int
	if _, err := fmt.Sscan(s.word(), &many); err != nil {
		return nil, err
	}

	for i := range many {
		var begins int
		if _, err := fmt.Sscanf(s.word(), "%d", &begins); err != nil {
			return nil, err
		}

		if age, says := s.word(), s.word(); i > 0 && (age != "00000" || says != "n") {
			return nil, fault{s.at, fmt.Sprintf("object %d is not there", i)}
		}

		r.begins = append(r.begins, begins)
	}

	if !s.took("trailer") {
		return nil, fault{s.at, "nothing behind the table"}
	}

	value, err := s.value()
	if err != nil {
		return nil, err
	}

	trailer, _ := value.(dict)
	if trailer["Size"] != float64(many) {
		return nil, fault{s.at, "a table as long as it does not say"}
	}

	return trailer, nil
}

// object reads what stands under a reference, and what a stream among them holds,
// packed as it is.
func (r *reader) object(to any) (any, []byte, error) {
	number, is := to.(ref)
	if !is || int(number) >= len(r.begins) {
		return nil, nil, fmt.Errorf("%v names no object", to)
	}

	s := &scanner{content: r.content, at: r.begins[number]}
	if s.at >= len(r.content) || !s.took(fmt.Sprintf("%d 0 obj", number)) {
		return nil, nil, fault{s.at, fmt.Sprintf("object %d does not begin where the table says", number)}
	}

	value, err := s.value()
	if err != nil {
		return nil, nil, err
	}

	if !s.took("stream\n") {
		if !s.took("endobj") {
			return nil, nil, fault{s.at, fmt.Sprintf("object %d does not end", number)}
		}

		return value, nil, nil
	}

	about, _ := value.(dict)
	long, _ := about["Length"].(float64)
	from, end := s.at, s.at+int(long)

	s.at = end
	if end > len(r.content) || !s.took("endstream") || !s.took("endobj") {
		return nil, nil, fault{from, fmt.Sprintf("object %d is not as long as it says", number)}
	}

	return value, r.content[from:end], nil
}

func (r *reader) dictAt(to any) (dict, error) {
	value, _, err := r.object(to)
	if err != nil {
		return nil, err
	}

	read, is := value.(dict)
	if !is {
		return nil, fmt.Errorf("%v is no dictionary", to)
	}

	return read, nil
}

// stream reads what a stream holds, unpacked, and what it says about itself.
func (r *reader) stream(to any) (dict, []byte, error) {
	value, packed, err := r.object(to)
	if err != nil {
		return nil, nil, err
	}

	about, is := value.(dict)
	if !is || about["Filter"] != name("FlateDecode") {
		return nil, nil, fmt.Errorf("%v is not packed the way every stream here is", to)
	}

	unpacking, err := zlib.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, nil, err
	}

	read, err := io.ReadAll(unpacking)

	return about, read, err
}

func asText(value any) string {
	text, _ := value.(string)

	return text
}

// signsOf are the signs of a text written by two bytes each, which a text of a
// file's own begins with a mark to say.
func signsOf(text string) string {
	text = strings.TrimPrefix(text, "\xFE\xFF")

	units := make([]uint16, 0, len(text)/2)
	for i := 0; i+1 < len(text); i += 2 {
		units = append(units, uint16(text[i])<<8|uint16(text[i+1]))
	}

	return string(utf16.Decode(units))
}
