package web_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The buttons that keep their own size are named alike wherever the pills are
// sized, and every button with a class of its own is either named there or acts.
//
// A button that acts is a pill as high as a field; the small ones - a link in a
// row, the cross on a notice, the eye inside a password field, the calendar
// inside a date field - keep the sizes their own rules give them. CSS has no way
// to name that list once, so it is written five times: for the height, for the
// shadow under the form's own answer, for the lift under the pointer since
// 2026-12-01, for the give under a press since 2026-12-02, and again for a touch
// screen, where a rule lowering everything to 44 pixels would otherwise win. A
// button left out of one copy is a 48-pixel pill, a shadowed, lifted or shrinking
// one, in that copy's case only - a cross the height of a field on a telephone,
// and nowhere else.
func TestTheButtonsThatKeepTheirOwnSizeAreNamedAlike(t *testing.T) {
	css := asset(t, "/app.css")

	lists := regexp.MustCompile(`button:where\(:not\(([^)]*)\)\)`).FindAllStringSubmatch(css, -1)
	if len(lists) != 5 {
		t.Fatalf("the stylesheet sizes buttons with %d :where lists, want five", len(lists))
	}

	names := func(list string) []string {
		var out []string

		for _, name := range strings.Split(list, ",") {
			out = append(out, strings.TrimSpace(name))
		}

		slices.Sort(out)

		return out
	}

	height, shadow, lift, press, touch := names(lists[0][1]), names(lists[1][1]), names(lists[2][1]),
		names(lists[3][1]), names(lists[4][1])

	if !slices.Equal(height, touch) {
		t.Errorf("a touch screen keeps %v at their own size, and every other screen %v", touch, height)
	}

	// The lift leaves out the buttons that keep their own size, and any button
	// turned off.
	if lifted := slices.DeleteFunc(slices.Clone(lift), func(name string) bool { return name == ":disabled" }); !slices.Equal(height, lifted) {
		t.Errorf("the lift under the pointer leaves out %v, and the height %v", lifted, height)
	}

	// The give under a press leaves out the same as the lift.
	if !slices.Equal(lift, press) {
		t.Errorf("a press shrinks all but %v, and the lift leaves out %v", press, lift)
	}

	for _, name := range height {
		if !slices.Contains(shadow, name) {
			t.Errorf("%s keeps its own size but is given the shadow of the form's own answer", name)
		}
	}

	// And every class a button carries in the markup or the script is either one
	// of those or one that acts, unless the button is one of them by another: the
	// lists leave it out then whatever else it is called.
	acting := map[string]bool{".secondary": true, ".danger": true, ".row-apart": true, ".login-submit": true,
		".bulk-assign": true, ".bulk-clear": true, ".import-close": true}
	markup := asset(t, "/") + pageScript(t)

	for _, m := range regexp.MustCompile(`(?:<button[^>]*\sclass="|el\('button', \{[^}]*class: ')([^"']+)`).
		FindAllStringSubmatch(markup, -1) {
		classes := strings.Fields(m[1])

		if slices.ContainsFunc(classes, func(class string) bool { return slices.Contains(height, "."+class) }) {
			continue
		}

		for _, class := range classes {
			name := "." + class

			if !acting[name] && !strings.HasPrefix(class, "week-") {
				t.Errorf("a button carries the class %s, which is neither named among the small ones nor "+
					"known to act", name)
			}
		}
	}
}
