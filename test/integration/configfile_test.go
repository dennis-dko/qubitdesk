//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A line of the configuration file that is no setting ends the start, and the start says
// which line it is - as does the command on the server, which reads the same file.
//
// GoFr ends the process over such a file, and the application reads it before GoFr does with
// a logger that discards, so every one of these ended with status 1 and an empty log. What
// it says holds nothing of what stands in the file: the parser's own words quote it from the
// mistyped line to its end, and a password is as likely to stand there as anything.
func TestAMistypedConfigurationFileIsSaid(t *testing.T) {
	t.Parallel()

	a := start(t)

	file := filepath.Join(a.Dir(), "configs", ".env")
	if err := os.WriteFile(file, []byte("# Settings\nAUTH_ENABLED=true\nTHIS IS NO SETTING\n"+
		"DB_PASSWORD=not-to-be-shown\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{nil, {"recover"}} {
		stdout, stderr, code := a.Command(t, args...)

		if code != 1 || !strings.Contains(stderr, "configs/.env cannot be read: line 3 ") ||
			strings.Contains(stdout+stderr, "not-to-be-shown") {
			t.Errorf("run with %q it exited %d and said:\n%s\n%s", args, code, stdout, stderr)
		}
	}
}
