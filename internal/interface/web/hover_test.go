package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// Every :hover waits for a pointer that can hover.
//
// A telephone has no pointer resting anywhere, and after a tap it keeps the
// tapped element hovered until something else is touched. A button's hover look
// therefore stayed on after the tap: in the dark theme a secondary button stood
// grey with white words until the next tap somewhere else, which the maintainer
// reported on 2026-12-02 as a button that "keeps its focus". Inside
// @media (hover: hover) a hover look belongs to a mouse, and a finger gets the
// look of a press while it is down and nothing once it has lifted.
func TestEveryHoverWaitsForAPointerThatHovers(t *testing.T) {
	css := stripCSSComments(asset(t, "/app.css"))

	for _, rule := range rulesOf(css) {
		if !strings.Contains(rule.prelude, ":hover") || strings.HasPrefix(rule.prelude, "@") {
			continue
		}

		if rule.within(hoverMedia) {
			continue
		}

		t.Errorf("app.css styles %q outside @media (hover: hover), so a tap on a "+
			"telephone leaves it showing until something else is touched", rule.prelude)
	}
}

var hoverMedia = regexp.MustCompile(`^@media\b.*\bhover:\s*hover\b`)

// cssRule is a rule's prelude and the preludes of the blocks around it, outermost
// first.
type cssRule struct {
	prelude   string
	enclosing []string
}

func (r cssRule) within(media *regexp.Regexp) bool {
	for _, around := range r.enclosing {
		if media.MatchString(around) {
			return true
		}
	}

	return false
}

// rulesOf walks a stylesheet without comments and returns every block it opens,
// nested ones included, with the blocks around each.
func rulesOf(css string) []cssRule {
	var (
		out   []cssRule
		stack []string
		start int
	)

	for i, c := range css {
		switch c {
		case '{':
			prelude := strings.Join(strings.Fields(css[start:i]), " ")
			out = append(out, cssRule{prelude: prelude, enclosing: append([]string(nil), stack...)})
			stack = append(stack, prelude)
			start = i + 1
		case '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}

			start = i + 1
		case ';':
			start = i + 1
		}
	}

	return out
}
