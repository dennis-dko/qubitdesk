package test

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The web interface, the installer and the Android app turn dark at the same
// hours, and none of them by anything else.
//
// The web interface's automatic appearance follows the clock: dark from seven in
// the evening until seven in the morning. The maintainer asked on 2026-12-01 for
// the Android app and the installer to change their background with the time of
// day as well, and for neither to offer it as a setting: the app had followed
// the phone's dark mode and the installer the system's, so the three could
// disagree on the same desk at the same minute. Each keeps its own copy of the
// two hours, because each is a program of its own; this holds the copies
// together, and holds the two that were changed off the systems' own modes.
func TestThePageTheInstallerAndTheAppTurnDarkAtTheSameHours(t *testing.T) {
	read := func(path string) string {
		t.Helper()

		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		return string(body)
	}

	hours := func(name, source string) (from, until string) {
		t.Helper()

		f := regexp.MustCompile(`DARK_FROM_HOUR\s*=\s*(\d+)`).FindStringSubmatch(source)
		u := regexp.MustCompile(`DARK_UNTIL_HOUR\s*=\s*(\d+)`).FindStringSubmatch(source)

		if f == nil || u == nil {
			t.Fatalf("%s names no DARK_FROM_HOUR and DARK_UNTIL_HOUR to hold to the page's", name)
		}

		return f[1], u[1]
	}

	page := read("../internal/interface/web/asset/theme.js")
	installer := read("../internal/interface/installer/asset/install.html")
	app := read("../internal/interface/mobile/src/main/kotlin/io/github/dennisdko/qubitdesk/Look.kt")

	from, until := hours("theme.js", page)

	for name, source := range map[string]string{"the installer": installer, "the Android app": app} {
		if f, u := hours(name, source); f != from || u != until {
			t.Errorf("%s turns dark from %s until %s, and the web interface from %s until %s", name, f, u, from, until)
		}
	}

	if strings.Contains(installer, "prefers-color-scheme") {
		t.Error("the installer still asks the system's dark mode, which the clock was to decide")
	}

	entries, err := os.ReadDir("../internal/interface/mobile/src/main/kotlin/io/github/dennisdko/qubitdesk")
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		source := read("../internal/interface/mobile/src/main/kotlin/io/github/dennisdko/qubitdesk/" + entry.Name())

		if strings.Contains(source, "isSystemInDarkTheme") {
			t.Errorf("%s still asks the phone's dark mode, which the clock was to decide", entry.Name())
		}
	}
}
