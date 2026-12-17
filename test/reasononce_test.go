package test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// writtenTwiceOnPurpose names, by a sentence of its own, a comment that may stand
// in two places, with the reason it is not one explanation and a copy.
var writtenTwiceOnPurpose = map[string]string{
	"What a success is called is the interface's business": "the datasource's connection test and " +
		"the directory's each answer a success without a message, and a pointer from one to the other " +
		"would send the reader of one card's test into the other card's handler",
}

// A reason is written once, at the narrowest place that owns it.
//
// Two copies of an explanation drift apart, and the copy is what somebody reads.
// The audit asked this by normalising every comment and comparing them; asked
// here, a copy is found when it is written rather than at the next audit.
//
// A comment is compared from its second word on, because the first names what it
// documents, and only from 120 characters up: below that a sentence is a pointer
// more often than a reason, and two pointers to the same place are not a copy.
func TestNoReasonIsWrittenTwice(t *testing.T) {
	whitespace := regexp.MustCompile(`\s+`)
	where := map[string][]string{}

	for _, dir := range []string{"internal", "cmd"} {
		for _, path := range goFilesUnder(t, filepath.Join("..", dir)) {
			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("cannot parse %s: %v", path, err)
			}

			for _, group := range file.Comments {
				text := whitespace.ReplaceAllString(strings.TrimSpace(group.Text()), " ")

				if space := strings.Index(text, " "); space > 0 {
					text = text[space+1:]
				}

				if len(text) < 120 {
					continue
				}

				position := fset.Position(group.Pos())
				where[text] = append(where[text], filepath.ToSlash(position.Filename)+":"+strconv.Itoa(position.Line))
			}
		}
	}

	allowed := map[string]bool{}

	for text, places := range where {
		if len(places) < 2 {
			continue
		}

		for sentence := range writtenTwiceOnPurpose {
			if strings.Contains(text, sentence) {
				allowed[sentence] = true

				places = nil
			}
		}

		if places != nil {
			sort.Strings(places)
			t.Errorf("one reason is written in %d places, %v: say it where it is owned and point "+
				"there from the others\n    %.160s", len(places), places, text)
		}
	}

	for sentence := range writtenTwiceOnPurpose {
		if !allowed[sentence] {
			t.Errorf("%q is named as written twice on purpose, and is not written twice any more", sentence)
		}
	}
}
