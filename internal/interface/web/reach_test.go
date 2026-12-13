package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// Every request the page makes goes through reach, which is where a request that
// never arrived is put into words.
//
// fetch failing before there is an answer throws the browser's own exception,
// worded in the browser's language and its own way - "Failed to fetch" in one,
// "NetworkError when attempting to fetch resource." in another. api() rethrew it
// untouched, and so did the download and both imports, which asked fetch directly
// for a blob or a multipart body: four places, and a fifth would
// have had to remember the same thing. reach is the one place, and this is what
// makes it the only one.
func TestEveryRequestGoesThroughReach(t *testing.T) {
	script := readAsset(t, "app.js")

	call := regexp.MustCompile(`(^|[^.\w])fetch\(`)

	var found []int

	for i, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "*") {
			continue
		}

		if call.MatchString(line) {
			found = append(found, i+1)
		}
	}

	if !strings.Contains(script, "async function reach(") {
		t.Fatal("app.js has no reach, so nothing puts a request that never arrived into words")
	}

	if len(found) != 1 {
		t.Errorf("fetch is called on %d lines of app.js (%v); it belongs in reach alone", len(found), found)
	}
}

// What may ask reach without api(), each for something api() does not give.
//
// api() reads everything an answer carries besides its body - the rights'
// revision, the refusal's code, the envelope - and shows the progress strip. Both
// imports asked reach directly, for the one thing api() would have written wrong,
// the Content-Type of a multipart body, and carried a copy of the rest: neither
// showed the strip while a workbook was checked, and a change to what api() reads
// off an answer would have had to be made three times.
var asksReachDirectly = map[string]string{
	"api":                 "every answer in GoFr's envelope",
	"loadDictionary":      "a dictionary is a file, not an answer of the API",
	"showSignInOffline":   "it asks only whether the installation answers at all",
	"theInstallerAnswers": "the installer is told from the application by the type of its answer",
	"saveDownload":        "it wants a blob, which api() does not decode",
}

func TestOnlyWhatAPICannotGiveAsksReachDirectly(t *testing.T) {
	lines := strings.Split(withoutScriptComments(readAsset(t, "app.js")), "\n")

	declaration := regexp.MustCompile(`^(?:async\s+)?function\*?\s+([A-Za-z_$][\w$]*)`)
	call := regexp.MustCompile(`(^|[^.\w$])reach\(`)

	enclosing := ""
	seen := map[string]bool{}

	for i, line := range lines {
		if m := declaration.FindStringSubmatch(line); m != nil {
			enclosing = m[1]
		}

		if !call.MatchString(line) || strings.Contains(line, "function reach(") {
			continue
		}

		seen[enclosing] = true

		if _, named := asksReachDirectly[enclosing]; !named {
			t.Errorf("app.js:%d asks reach directly, in %s; send it through api(), or name here what api() cannot give it",
				i+1, enclosing)
		}
	}

	for name := range asksReachDirectly {
		if !seen[name] {
			t.Errorf("%s is named as asking reach directly, and does not any more", name)
		}
	}
}
