package web_test

import (
	"regexp"
	"slices"
	"testing"
)

// Nothing is declared twice in one scope, which all the scripts of a page share.
//
// Of two function declarations under one name the later one wins, silently,
// wherever either is called. The general catalog's screen declared
// resetCatalogForm beside the ticket catalog's function of the same name further
// down, and every call meant for the new one ran the old one with no card to
// name: the catalog's form was never put back, and a sign-out threw before it
// had handed the screen back, so it never finished. A script of its own is no
// scope of its own: the reader of formatted texts declared a cellsOf, app.js had
// one already, and every table somebody pasted became lines. Of two constants or
// classes the second takes its whole script down. Nothing reports any of it - a
// linter reading one file asks only for names that are missing or unused there.
func TestNothingIsDeclaredTwiceInOneScope(t *testing.T) {
	declared := regexp.MustCompile(
		`(?m)^(?:(?:async\s+)?function\s*\*?\s*|class\s+|(?:const|let|var)\s+)([A-Za-z_$][A-Za-z0-9_$]*)`)

	scopes := map[string]string{"the page": pageScript(t)}

	for _, script := range everyScript(t) {
		if !slices.Contains(scriptsOfThePage(t), script) {
			scopes[script] = readAsset(t, script)
		}
	}

	for scope, code := range scopes {
		seen := map[string]int{}

		for _, found := range declared.FindAllStringSubmatch(code, -1) {
			seen[found[1]]++
		}

		if scope == "the page" && len(seen) < 500 {
			t.Errorf("the page declares %d names at the top level, so this has stopped reading it", len(seen))
		}

		for name, count := range seen {
			if count > 1 {
				t.Errorf("%s declares %s %d times; only the last of them is ever used", scope, name, count)
			}
		}
	}
}
