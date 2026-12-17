package apperror

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestEveryKindOfRecordIsNamedInEnglish holds entityNouns to the kinds of
// record the services can answer are not there, in both directions: a kind
// with no English is named in the sentence by its identifier, which is not
// always a word, and a row for a kind nothing names any more is a word nobody
// reads. Read off the tree as the web package's refusal test reads it for the
// German, from every call that names a kind: apperror.NotFound, the stores'
// problemReading, and the in-memory stores the services' tests run on.
func TestEveryKindOfRecordIsNamedInEnglish(t *testing.T) {
	call := regexp.MustCompile(
		`(?:apperror\.NotFound\(|problemReading\([a-zA-Z]+, |newStore\[[^\]]+\]\()"([a-z]+)"`)
	named := map[string]bool{}

	root := filepath.Join("..", "..")

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		for _, m := range call.FindAllSubmatch(source, -1) {
			named[string(m[1])] = true
		}

		return nil
	})
	if err != nil {
		t.Fatalf("reading the kinds of record the server names: %v", err)
	}

	if len(named) < 20 {
		t.Fatalf("found %d kinds of record named in a not-found; this is reading nothing", len(named))
	}

	for kind := range named {
		if _, ok := entityNouns[kind]; !ok {
			t.Errorf("the server can answer that a %s is not there, and entityNouns has no English for it", kind)
		}
	}

	for kind := range entityNouns {
		if !named[kind] {
			t.Errorf("entityNouns names %q, which no not-found names any more", kind)
		}
	}
}

// TestANotFoundSaysWhatWasNotFoundInWords holds the sentence to the noun: the
// identifier of a knowledge base's article is one word made of two, and it
// stood in the English sentence as it is spelled on the wire.
func TestANotFoundSaysWhatWasNotFoundInWords(t *testing.T) {
	if got, want := NotFound("faqarticle", "7").Error(), "knowledge base article with id 7 not found"; got != want {
		t.Errorf("a knowledge base article not found says %q; want %q", got, want)
	}

	if got, want := NotFound("role", "42").Error(), "role with id 42 not found"; got != want {
		t.Errorf("a role not found says %q; want %q", got, want)
	}
}
