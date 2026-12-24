package web_test

import (
	"regexp"
	"testing"
)

// startsFolded names the folds that start closed all the same, each with what its
// head says for what is in it.
var startsFolded = map[string]string{
	"ticket-promises": "how each promise of the ticket's SLA stands, in words and in colour, as the help desk QubitDesk follows has it",
}

// Every fold the markup carries starts open, but for those startsFolded names.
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

	folded := map[string]bool{}

	for _, fold := range folds {
		if open.MatchString(fold) {
			continue
		}

		named := regexp.MustCompile(`\sid="([^"]+)"`).FindStringSubmatch(fold)
		if named == nil || startsFolded[named[1]] == "" {
			t.Errorf("a fold starts closed: %s", fold)

			continue
		}

		folded[named[1]] = true
	}

	for id := range startsFolded {
		if !folded[id] {
			t.Errorf("startsFolded names %s, which is no fold that starts closed", id)
		}
	}
}
