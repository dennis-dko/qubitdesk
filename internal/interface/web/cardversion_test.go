package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// notVersioned names every form on the Settings screen that carries no version,
// with why.
var notVersioned = map[string]string{
	"form-push":            "one switch, and the choice made last is the one meant",
	"form-timezone":        "one zone, and the choice made last is the one meant",
	"form-holidays":        "one place, and the choice made last is the one meant",
	"form-sysconfig":       "one option's value at a time, and the choice made last is the one meant",
	"form-sync-schedule":   "saves the whole directory, with the version its connection card was filled with",
	"form-changes-filters": "filters the administration log and saves nothing",
	"form-dynfield":        "one field among others, corrected as a queue or a state is on the other screens of Settings, none of which carries a version",
}

// Every form on the Settings screen says which version it was filled with, or
// is named in notVersioned with why not. A card holding several values, saved
// from a form filled before somebody else saved it, put back every value they
// had changed; the version is what lets the server refuse that save rather than
// write it, and putOpened what asks the reader before saving theirs anyway.
func TestEverySettingsFormSaysWhichVersionItWasFilledWith(t *testing.T) {
	markup := withoutMarkupComments(asset(t, "/"))

	start := strings.Index(markup, `<section id="view-admin"`)
	end := strings.Index(markup, `</main>`)

	if start < 0 || end < start {
		t.Fatal("the Settings screen is not where this test looks for it")
	}

	forms := regexp.MustCompile(`(?s)<form\s[^>]*id="([^"]+)"[^>]*>(.*?)</form>`).
		FindAllStringSubmatch(markup[start:end], -1)

	if len(forms) == 0 {
		t.Fatal("no form found on the Settings screen; this test is reading nothing")
	}

	seen := map[string]bool{}

	for _, form := range forms {
		id, body := form[1], form[2]
		seen[id] = true

		versioned := strings.Contains(body, `<input type="hidden" name="version">`) ||
			strings.Contains(body, `<input type="hidden" name="brandingVersion">`)
		_, named := notVersioned[id]

		switch {
		case !versioned && !named:
			t.Errorf("#%s on the Settings screen carries no version: give it a hidden version field, "+
				"filled where the form is and sent through putOpened, or name it in notVersioned with why", id)
		case versioned && named:
			t.Errorf("#%s carries a version and is named in notVersioned; drop the row", id)
		}
	}

	for id := range notVersioned {
		if !seen[id] {
			t.Errorf("#%s is named in notVersioned and is no form on the Settings screen; drop the row", id)
		}
	}
}
