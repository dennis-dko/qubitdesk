package pdftest

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// What a file is made of: names, what stands under each, and references to
// objects. Numbers are float64, texts string and lists []any.
type (
	name string
	dict map[string]any
	ref  int
)

// scanner reads one value of a PDF after another.
type scanner struct {
	content []byte
	at      int
}

// fault is something in the file that is not as a PDF has it.
type fault struct {
	at   int
	what string
}

func (f fault) Error() string { return fmt.Sprintf("at %d: %s", f.at, f.what) }

func isSpace(sign byte) bool { return strings.IndexByte(" \t\r\n\f\x00", sign) >= 0 }

func isDelimiter(sign byte) bool { return strings.IndexByte("()<>[]{}/%", sign) >= 0 }

func (s *scanner) skip() {
	for s.at < len(s.content) {
		switch {
		case isSpace(s.content[s.at]):
			s.at++
		case s.content[s.at] == '%':
			for s.at < len(s.content) && s.content[s.at] != '\n' {
				s.at++
			}
		default:
			return
		}
	}
}

// took says whether a sign or a word comes next, and passes it where it does.
func (s *scanner) took(what string) bool {
	s.skip()

	if !bytes.HasPrefix(s.content[s.at:], []byte(what)) {
		return false
	}

	s.at += len(what)

	return true
}

// word is what comes next up to a space or a sign that begins something else.
func (s *scanner) word() string {
	s.skip()

	from := s.at
	for s.at < len(s.content) && !isSpace(s.content[s.at]) && !isDelimiter(s.content[s.at]) {
		s.at++
	}

	return string(s.content[from:s.at])
}

// value reads what comes next. A word that is no value - in a page's drawing, what
// to do with the values before it - is answered as that word.
func (s *scanner) value() (any, error) {
	switch {
	case s.took("<<"):
		return s.dict()
	case s.took("<"):
		return s.packed()
	case s.took("("):
		return s.text()
	case s.took("["):
		return s.list()
	case s.took("/"):
		return name(s.word()), nil
	}

	word := s.word()
	if word == "" {
		return nil, fault{s.at, "nothing where a value belongs"}
	}

	number, err := strconv.ParseFloat(word, 64)
	if err != nil {
		return operator(word), nil
	}

	// Two whole numbers and an R name an object.
	before := s.at
	if second := s.word(); second == "0" && s.word() == "R" {
		return ref(number), nil
	}

	s.at = before

	return number, nil
}

// operator is a word that is no value.
type operator string

func (s *scanner) dict() (any, error) {
	read := dict{}

	for !s.took(">>") {
		if !s.took("/") {
			return nil, fault{s.at, "a dictionary goes on with something that is no name"}
		}

		called := s.word()

		value, err := s.value()
		if err != nil {
			return nil, err
		}

		if _, twice := read[called]; twice {
			return nil, fault{s.at, "a dictionary says /" + called + " twice"}
		}

		read[called] = value
	}

	return read, nil
}

func (s *scanner) list() (any, error) {
	read := []any{}

	for !s.took("]") {
		value, err := s.value()
		if err != nil {
			return nil, err
		}

		read = append(read, value)
	}

	return read, nil
}

// packed is a text written by its bytes.
func (s *scanner) packed() (any, error) {
	end := bytes.IndexByte(s.content[s.at:], '>')
	if end < 0 {
		return nil, fault{s.at, "a text that does not end"}
	}

	read, err := hex.DecodeString(string(s.content[s.at : s.at+end]))
	if err != nil {
		return nil, fault{s.at, err.Error()}
	}

	s.at += end + 1

	return string(read), nil
}

// text is a text written by its signs, brackets and strokes behind a stroke.
func (s *scanner) text() (any, error) {
	var read []byte

	for open := 1; s.at < len(s.content); s.at++ {
		switch sign := s.content[s.at]; sign {
		case '\\':
			s.at++
		case '(':
			open++
		case ')':
			open--
		}

		if open == 0 {
			s.at++

			return string(read), nil
		}

		read = append(read, s.content[s.at])
	}

	return nil, fault{s.at, "a text that does not end"}
}
