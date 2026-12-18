package installer

import (
	"os"
	"regexp"
	"testing"
)

// TestTheInstallerWearsTheApplicationsLook holds the installer's glass and neon
// to app.css's, token for token.
//
// The maintainer chose the look on 2026-11-30 - glass and floating surfaces in
// the neon of the clock and the pulse - and asked whether the installer wears it
// too. It did not: it is a page of its own that cannot load app.css, so it
// carries its own copy of what it draws, and a copy nobody holds is a copy that
// drifts. The tokens that carry the look are compared here: the ones that are
// the same in both themes once, and the ones that differ in the light theme and
// in the dark one, which app.css writes first in :root and then in its media
// query, and the installer writes in the same two places.
func TestTheInstallerWearsTheApplicationsLook(t *testing.T) {
	css, err := os.ReadFile("../web/asset/app.css")
	if err != nil {
		t.Fatal(err)
	}

	page, err := os.ReadFile("asset/install.html")
	if err != nil {
		t.Fatal(err)
	}

	values := func(source []byte, token string) []string {
		var found []string

		for _, m := range regexp.MustCompile(`(?m)`+regexp.QuoteMeta(token)+`:\s*([^;]+);`).FindAllSubmatch(source, -1) {
			found = append(found, string(m[1]))
		}

		return found
	}

	for _, token := range []string{"--neon", "--neon-glow", "--glass", "--glass-card", "--glass-line", "--field-bg"} {
		want, got := values(css, token), values(page, token)

		if len(want) == 0 {
			t.Fatalf("app.css sets no %s, so there is nothing to hold the installer to", token)
		}

		if len(got) == 0 || got[0] != want[0] {
			t.Errorf("the installer's %s is %q, app.css's %q", token, got, want[0])
		}
	}

	for _, token := range []string{"--violet", "--sheen", "--float"} {
		want, got := values(css, token), values(page, token)

		if len(want) < 2 {
			t.Fatalf("app.css sets %s %d time(s), want one for each theme", token, len(want))
		}

		if len(got) < 2 || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("the installer's %s is %q in its two themes, app.css's %q and %q", token, got, want[0], want[1])
		}
	}
}
