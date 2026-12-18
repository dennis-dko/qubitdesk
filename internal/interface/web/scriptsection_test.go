package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// app.js is read section by section, and doc/audit-ledger.md keeps that rotation
// by the names on these banners - so a banner standing over nothing sends the
// reader of its section to an empty one and leaves its code under the banner
// above, read as part of something else. The API tokens' banner stood two lines
// over the week's once the week's functions had been put between it and its own.
func TestEverySectionOfTheScriptHoldsSomething(t *testing.T) {
	banner := regexp.MustCompile(`^// -{8,} (.+?)\r?$`)
	declaration := regexp.MustCompile(`^(async function|function|const|let|class) `)

	section, held := "", true

	closeSection := func() {
		if !held {
			t.Errorf("app.js's section %q declares nothing before the next banner", section)
		}
	}

	for _, line := range strings.Split(readAsset(t, "app.js"), "\n") {
		if named := banner.FindStringSubmatch(line); named != nil {
			closeSection()

			section, held = named[1], false

			continue
		}

		if declaration.MatchString(line) {
			held = true
		}
	}

	closeSection()
}
