package web_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// openWhereItStands names every form that creates or corrects a record and
// stands on its screen rather than in a window, with the reason.
var openWhereItStands = map[string]string{
	"form-ticket":       "a screen of its own, which the bar leads to from every other and an address names",
	"form-asset":        "a screen of its own, which the bar leads to from every other and an address names",
	"form-faq-article":  "a screen of its own, which the bar leads to from every other and an address names",
	"form-organisation": "a screen of its own, which the bar leads to from every other and an address names",
	"form-contact":      "a screen of its own, which the bar leads to from every other and an address names",
	"form-change":       "a screen of its own, which the bar leads to from every other and an address names",
	"form-workorder":    "a work order of the change open on its page, beside the change's others",
}

// correctedOnly names the forms in a window that only ever correct, so that no
// card offers to make one, with the reason.
var correctedOnly = map[string]string{
	"form-sysconfig": "the options are the application's own: one is changed, never made",
}

// Every form that creates a record or corrects one opens in a window, from the
// button on the card listing the records or from a row's edit.
//
// The maintainer asked on 2026-12-01 in the time recording this was cloned from
// for windows wherever a correction is opened from a list: a form standing
// elsewhere on its screen took somebody away from the list they were working
// through, and one standing above or below its list pushed it off the screen.
// The account and the role forms came with that; the forms the ticket system
// added stood under their tables.
func TestEveryFormThatCorrectsARecordOpensInAWindow(t *testing.T) {
	markup := withoutMarkupComments(readAsset(t, "index.html"))
	seen := map[string]bool{}

	for _, form := range formBlock.FindAllString(markup, -1) {
		if !slices.ContainsFunc(inputTag.FindAllString(form, -1), func(input string) bool {
			return strings.Contains(input, `type="hidden"`) && strings.Contains(input, `name="id"`)
		}) {
			continue
		}

		opening := formTag.FindString(form)

		id := elementID.FindStringSubmatch(opening)
		if id == nil {
			t.Errorf("a form telling creating from correcting by its id has no id of its own: %s", opening)

			continue
		}

		seen[id[1]] = true

		if _, stands := openWhereItStands[id[1]]; stands {
			continue
		}

		var classes []string
		if match := markupClass.FindStringSubmatch(opening); match != nil {
			classes = strings.Fields(match[1])
		}

		if !slices.Contains(classes, "popup-form") {
			t.Errorf("%s creates or corrects a record on its screen; it opens in a window (class popup-form)", id[1])
		}

		kind := strings.TrimPrefix(id[1], "form-")
		if _, only := correctedOnly[id[1]]; !only && !strings.Contains(markup, `id="`+kind+`-new"`) {
			t.Errorf("nothing opens %s to make a new record: no button #%s-new on its card", id[1], kind)
		}
	}

	for _, named := range []map[string]string{openWhereItStands, correctedOnly} {
		for id := range named {
			if !seen[id] {
				t.Errorf("%s is named with a reason, and is no longer a form that creates or corrects a record", id)
			}
		}
	}
}

var (
	formBlock = regexp.MustCompile(`(?s)<form\s[^>]*>.*?</form>`)
	formTag   = regexp.MustCompile(`<form\s[^>]*>`)
	inputTag  = regexp.MustCompile(`<input\s[^>]*>`)
)
