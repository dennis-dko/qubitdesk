package web_test

import (
	"regexp"
	"sort"
	"testing"
)

var (
	// startTag is a start tag of the markup, and attribute one attribute of it:
	// its name, and its value where it has one.
	startTag  = regexp.MustCompile(`<[a-zA-Z][^>]*>`)
	attribute = regexp.MustCompile(`\s([a-zA-Z][a-zA-Z0-9:-]*)(?:="([^"]*)")?`)
)

// hiddenUntilItsRight names the elements the markup hides and a right alone
// shows, each with why nothing else decides it.
var hiddenUntilItsRight = map[string]string{
	"tab-admin":     "the Settings place is hidden until the account's rights are known, and its right is all that decides it",
	"ticket-create": "the way to a new ticket is hidden until the account's rights are known, and its right is all that decides it",
}

// An element the markup hides and that names a right is shown the moment
// applyPermissionVisibility finds the account holding it - whatever its own
// screen meant by hiding it. The detail cards of the assets and the changes, and
// their delete buttons, were: each stood open under its list from the first
// sign-in on, empty, offering to delete a record nobody had opened. An element
// whose screen decides when it shows asks for the right in that screen's code,
// or sits in a wrapper that names it; only one its right alone decides may name
// a right and be hidden as well.
func TestNothingHiddenInTheMarkupIsShownByItsRightAlone(t *testing.T) {
	var shownByTheirRight []string

	for _, tag := range startTag.FindAllString(asset(t, "/"), -1) {
		named := map[string]string{}
		for _, match := range attribute.FindAllStringSubmatch(tag, -1) {
			named[match[1]] = match[2]
		}

		_, hidden := named["hidden"]
		_, gated := named["data-perm"]

		if !hidden || !gated {
			continue
		}

		if _, decided := hiddenUntilItsRight[named["id"]]; !decided {
			shownByTheirRight = append(shownByTheirRight, tag)
		}
	}

	sort.Strings(shownByTheirRight)

	for _, tag := range shownByTheirRight {
		t.Errorf("hidden in the markup and shown by its right alone, whatever its screen decides: %s", tag)
	}
}

// The list above stays true: every element it names is in the markup, hidden
// and gated, or the reason given for it describes nothing.
func TestEveryElementHiddenUntilItsRightIsThere(t *testing.T) {
	html := asset(t, "/")

	for id, reason := range hiddenUntilItsRight {
		found := false

		for _, tag := range startTag.FindAllString(html, -1) {
			named := map[string]string{}
			for _, match := range attribute.FindAllStringSubmatch(tag, -1) {
				named[match[1]] = match[2]
			}

			_, hidden := named["hidden"]
			_, gated := named["data-perm"]

			if named["id"] == id && hidden && gated {
				found = true

				break
			}
		}

		if !found {
			t.Errorf("%s is named as hidden until its right (%s), but no element by that id is hidden and gated", id, reason)
		}
	}
}
