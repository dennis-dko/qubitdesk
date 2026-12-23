package web_test

import (
	"regexp"
	"slices"
	"testing"
)

// The installed application opens without a network from what sw.js kept, so it
// keeps what the page cannot be drawn without: the page itself, its scripts and
// its stylesheet. One left out is asked of a network that is not there, and the
// scripts after it stop at the first name of its they use - an empty window
// that says nothing, on the one visit nobody tries out.
func TestThePageOpensOfflineWithEverythingItLoads(t *testing.T) {
	t.Parallel()

	kept := regexp.MustCompile(`const ESSENTIALS = \[([^\]]*)\];`).FindStringSubmatch(asset(t, "/sw.js"))
	if kept == nil {
		t.Fatal("sw.js keeps no ESSENTIALS, so this test is reading nothing")
	}

	var essentials []string
	for _, path := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(kept[1], -1) {
		essentials = append(essentials, path[1])
	}

	needed := []string{"/"}
	for _, script := range scriptsOfThePage(t) {
		needed = append(needed, "/"+script)
	}

	sheets := regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">`).FindAllStringSubmatch(asset(t, "/"), -1)
	if len(sheets) == 0 {
		t.Fatal("the page names no stylesheet, so this test is reading nothing")
	}

	for _, sheet := range sheets {
		needed = append(needed, sheet[1])
	}

	// And what a script fetches as a file of its own, as the drawings of the icons.
	fetched := regexp.MustCompile(`fetch\('(/[^'?]+\.[a-z]+)'`).FindAllStringSubmatch(pageScript(t), -1)
	if len(fetched) == 0 {
		t.Fatal("no script fetches a file, so this test looks for them where there are none")
	}

	for _, file := range fetched {
		needed = append(needed, file[1])
	}

	for _, path := range needed {
		if !slices.Contains(essentials, path) {
			t.Errorf("the page loads %s, and sw.js keeps no copy of it to open with offline", path)
		}
	}
}
