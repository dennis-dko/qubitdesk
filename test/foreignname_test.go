package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// foreignName matches the name of the help desk whose function plan this one is
// laid out after, in any case and with or without its version. Dennis decided
// on 2026-12-18 that the plan is read for how it is built and its name is taken
// over in no form: what it calls its placeholders this project writes as its
// own, <QBD_CURRENT_UserFirstname> and the like, and a comment describes what
// this project does rather than whom it does it like.
//
// The name counts as a word of its own after anything but a letter, a digit, a
// + or a /, so that neither Go's certificate package, which carries the three
// letters at the end of its name, nor the inside of a base64 hash in go.sum is
// taken for it. Spelled so that this file does not match it.
var foreignName = regexp.MustCompile(`(?i)(^|[^a-z0-9+/])k[i]x`)

// Every text file git keeps and the name of every file is read for it, as the
// former names are read for in TestNothingStillCarriesTheFormerName - the same
// sweep for the same reason: a name somebody stopped writing comes back with
// the next comment written from the old notes.
func TestNoFileNamesTheHelpDeskItIsModelledOn(t *testing.T) {
	// safe.directory, for the reason TestNothingStillCarriesTheFormerName gives.
	out, err := exec.Command("git", "-c", "safe.directory=*", "-C", "..", "ls-files", "--eol").Output()
	if err != nil {
		t.Fatalf("asking git which files it keeps: %v", err)
	}

	listed := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(listed) < 500 {
		t.Fatalf("git listed %d files; the reading has stopped finding them", len(listed))
	}

	for _, line := range listed {
		meta, path, _ := strings.Cut(line, "\t")
		if foreignName.MatchString(path) {
			t.Errorf("%s is named after another help desk", path)
		}

		if strings.HasPrefix(meta, "i/-text") {
			continue
		}

		content, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(path)))
		if err != nil {
			t.Errorf("reading %s: %v", path, err)

			continue
		}

		for n, text := range strings.Split(string(content), "\n") {
			if foreignName.MatchString(text) {
				t.Errorf("%s:%d names another help desk: %s", path, n+1, strings.TrimSpace(text))
			}
		}
	}
}
