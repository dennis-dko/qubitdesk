package web_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestTheNavigationsMarksAreDrawnFilled holds the marks of the tabs and the
// dock to the look the maintainer chose on 2026-12-02, of three drawn side by
// side: a filled shape, with what it shows cut out of it.
//
// The cut is a hole, not white paint. A mark stands on glass, on the neon of
// the current tab, and in the dark look, and a detail painted white would be a
// white detail on every one of them - so a mark is filled with the colour of
// the words round it, and what it cuts out goes through a mask the page
// defines.
func TestTheNavigationsMarksAreDrawnFilled(t *testing.T) {
	page := asset(t, "/")

	var marks []string

	for _, m := range regexp.MustCompile(`<svg class="(?:tab|dock)-icon"[^>]*><use href="#([^"]+)"/>`).FindAllStringSubmatch(page, -1) {
		if !slices.Contains(marks, m[1]) {
			marks = append(marks, m[1])
		}
	}

	// Fourteen tabs, the portal's and the tickets' sharing a mark, and the
	// dock's own two: the greeting and More.
	if len(marks) < 15 {
		t.Fatalf("found the marks of %d places in the tabs and the dock, want all fifteen: %v", len(marks), marks)
	}

	masks := regexp.MustCompile(`(?s)<mask\b.*?</mask>`)
	white := regexp.MustCompile(`(?i)(?:fill|stroke)="(?:#fff|#ffffff|white)"`)
	cuts := regexp.MustCompile(`mask="url\(#([^)]+)\)"`)

	for _, id := range marks {
		start := strings.Index(page, `<symbol id="`+id+`"`)
		if start < 0 {
			t.Errorf("#%s is used and never drawn", id)

			continue
		}

		// What a mask holds is the cut - white for what stays, black for what
		// goes - and the paint is everything else.
		paint := masks.ReplaceAllString(page[start:start+strings.Index(page[start:], "</symbol>")], "")

		if !strings.Contains(paint, `fill="currentColor"`) {
			t.Errorf("#%s is not drawn filled with the colour of the words round it", id)
		}

		if painted := white.FindString(paint); painted != "" {
			t.Errorf("#%s paints a detail white (%s) rather than cutting it out", id, painted)
		}

		for _, cut := range cuts.FindAllStringSubmatch(paint, -1) {
			if !strings.Contains(page, `<mask id="`+cut[1]+`"`) {
				t.Errorf("#%s cuts through #%s, which the page does not define", id, cut[1])
			}
		}
	}
}
