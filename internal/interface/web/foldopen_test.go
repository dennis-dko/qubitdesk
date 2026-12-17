package web_test

import (
	"regexp"
	"testing"
)

// Every fold the markup carries starts open.
//
// Asked for by the maintainer on 2026-12-04: a fold that starts closed hides
// what is in it behind a press nobody knows to make, and what the folds hold -
// how to write a quick entry, the key to type in when the camera cannot read
// the code - is the help somebody came to the screen for. The reader can still
// fold one away. The folds the script makes are held by their own browser case.
func TestEveryFoldInTheMarkupStartsOpen(t *testing.T) {
	markup := asset(t, "/")

	folds := regexp.MustCompile(`<details\b[^>]*>`).FindAllString(markup, -1)
	open := regexp.MustCompile(`\sopen[\s>=]`)

	if len(folds) < 3 {
		t.Fatalf("found %d folds; this guard is reading the wrong markup", len(folds))
	}

	for _, fold := range folds {
		if !open.MatchString(fold) {
			t.Errorf("a fold starts closed: %s", fold)
		}
	}
}
