package web_test

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// everyScript is the name of every script there is, the page's own and the ones
// that run elsewhere: the offline shell's and the API documentation's.
func everyScript(t *testing.T) []string {
	t.Helper()

	found, err := filepath.Glob(filepath.Join("asset", "*.js"))
	if err != nil {
		t.Fatal(err)
	}

	scripts := make([]string, 0, len(found))
	for _, path := range found {
		scripts = append(scripts, filepath.Base(path))
	}

	if !slices.Contains(scripts, "app.js") || !slices.Contains(scripts, "sw.js") {
		t.Fatalf("found the scripts %v; this test is no longer reading them", scripts)
	}

	return scripts
}

// scriptsOfThePage are the scripts the page loads, as it names them. They share
// one scope, as a single file would.
func scriptsOfThePage(t *testing.T) []string {
	t.Helper()

	var scripts []string
	for _, tag := range regexp.MustCompile(`<script src="/([^"]+)"></script>`).FindAllStringSubmatch(asset(t, "/"), -1) {
		scripts = append(scripts, tag[1])
	}

	if !slices.Contains(scripts, "app.js") || len(scripts) < 3 {
		t.Fatalf("the page names the scripts %v; this test is no longer reading them", scripts)
	}

	return scripts
}

// pageScript is what the page's scripts say, one after another, so that a check
// of what the page does goes on seeing all of it when a part of app.js moves
// into a script of its own.
func pageScript(t *testing.T) string {
	t.Helper()

	var said strings.Builder
	for _, script := range scriptsOfThePage(t) {
		said.WriteString(asset(t, "/"+script) + "\n")
	}

	return said.String()
}

// Where a top-level declaration begins, which is where the one above it ends.
var nextDeclaration = regexp.MustCompile(`(?m)^(async function |function |class |const |// -----)`)

// functionSource returns the source of one top-level function of the page's.
//
// Three cases cut a function out of the file for themselves, each in its own
// way, and the third way was the one that broke: a fixed nine hundred
// characters after the declaration, which reached past the function it was
// about into the next one but one - so a case asserting something about endTour
// failed when three lines were added to putTheTourAway, and said that ending
// the tour no longer records it as seen.
//
// A body ends where the next declaration at the top level begins. That is a
// fact about the file rather than a number somebody has to keep in step with
// it.
func functionSource(t *testing.T, js, name string) string {
	t.Helper()

	start := regexp.MustCompile(`(?m)^(?:async )?function ` + regexp.QuoteMeta(name) + `\(`).
		FindStringIndex(js)
	if start == nil {
		t.Fatalf("the page's scripts no longer declare %s; this test is reading nothing", name)
	}

	end := nextDeclaration.FindStringIndex(js[start[1]:])
	if end == nil {
		return js[start[0]:]
	}

	return js[start[0] : start[1]+end[0]]
}
