package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// timeRecordingsWord matches what this application no longer keeps: the hours,
// the timesheets and the private projects of the time recording it was cloned
// from.
var timeRecordingsWord = regexp.MustCompile(`(?i)recorded (?:working )?(?:time|hours)|\bovertime\b|` +
	`\btimesheets?\b|\btime tracking\b|\bholds no hours\b|\bprivate projects\b|\bcolleagues worked\b`)

// tellsTheHistory are the documents that say what the time recording did, and
// say so: the audit's record of how a rule came about.
var tellsTheHistory = regexp.MustCompile(`^doc/audit-`)

// readByWhoeverRunsIt is what somebody installing, running or reporting a fault
// in the application reads, and what it says of itself on their machine.
var readByWhoeverRunsIt = regexp.MustCompile(`^(?:[A-Z][A-Za-z_]*\.md|Dockerfile|Taskfile\.yml|cmd/configs/|deploy/|build/|doc/|` +
	`test/(?:README\.md|docker-compose|ldap/|probe/|harness/))`)

// What an operator is told is about a help desk. The settings' files warned
// that a synchronisation deletes somebody's recorded hours, the security policy
// held up "nobody may read anybody else's recorded time" as the first rule the
// code is built around, and the image and the Windows file's properties called
// the application project time tracking - none of it wrong to a test, because
// nothing reads those files but the person they mislead.
func TestWhatAnOperatorReadsIsAboutAHelpDesk(t *testing.T) {
	out, err := exec.Command("git", "-c", "safe.directory=*", "-C", "..", "ls-files", "--eol").Output()
	if err != nil {
		t.Fatalf("asking git which files it keeps: %v", err)
	}

	read := 0

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		meta, path, _ := strings.Cut(line, "\t")
		if strings.HasPrefix(meta, "i/-text") || path == "CLAUDE.md" || tellsTheHistory.MatchString(path) ||
			!readByWhoeverRunsIt.MatchString(path) {
			continue
		}

		content, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(path)))
		if err != nil {
			t.Errorf("reading %s: %v", path, err)

			continue
		}

		read++

		for n, text := range strings.Split(string(content), "\n") {
			if said := timeRecordingsWord.FindString(text); said != "" {
				t.Errorf("%s:%d speaks of %q, which this application does not keep: %s",
					path, n+1, said, strings.TrimSpace(text))
			}
		}
	}

	if read < 40 {
		t.Fatalf("read %d files, so this scan has stopped finding what an operator reads", read)
	}
}
