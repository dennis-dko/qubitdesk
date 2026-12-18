package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// A key of its own is answered in SHORTCUTS and nowhere else. The legend on My
// account is drawn from that table and its switch turns off the keys it holds,
// so a letter answered by a listener of its own would be a shortcut nobody is
// told about and nobody can switch off, which WCAG 2.1.4 asks of every shortcut
// that is a single character.
//
// Narrow on purpose: it reads the shape every key handler in app.js compares in,
// event.key against a quoted key, and a space, which a row answers as a button
// does, is no shortcut. A handler written another way passes it unread.
func TestNoKeyOfItsOwnIsAnsweredOutsideTheShortcuts(t *testing.T) {
	js := asset(t, "/app.js")

	compared := regexp.MustCompile(`\.key\s*[!=]==?\s*'((?:[^'\\]|\\.)+)'`)

	answered := 0

	for _, match := range compared.FindAllStringSubmatch(js, -1) {
		answered++

		if key := match[1]; len([]rune(key)) == 1 && key != " " {
			t.Errorf("app.js answers the key %q by itself (%s); a shortcut belongs in SHORTCUTS, "+
				"which the legend is drawn from", key, match[0])
		}
	}

	// Escape and Enter are compared that way in many places, so finding none means
	// the pattern has stopped reading the file rather than that nothing is there.
	if answered < 10 {
		t.Fatalf("found %d key comparisons in app.js, too few to be reading it", answered)
	}

	if !strings.Contains(js, "const SHORTCUTS = [") {
		t.Error("app.js has no SHORTCUTS table for the legend to be drawn from")
	}
}
