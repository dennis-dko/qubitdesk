//go:build browser && !windows

package browser

import (
	"bytes"
	"os"
	"path/filepath"
	"time"
)

// awaitTheLastProcessOf waits until no process names dir as its profile or
// holds a file in it, for as long as browserGone. Linux answers both under
// /proc; a system without it has nothing to ask, and nothing is waited for.
//
// The command line alone was not enough: a writer the runner left behind named
// the profile some other way, and the profile's Default directory was still
// being written to when testing.T removed it.
func awaitTheLastProcessOf(dir string) {
	deadline := time.Now().Add(browserGone)

	for (processNames(dir) || processHoldsAFileIn(dir)) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
}

// processNames says whether a process running here names dir as its profile, as
// the browser does and every helper it starts.
func processNames(dir string) bool {
	processes, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}

	// With the NUL /proc ends each argument with.
	named := []byte("--user-data-dir=" + dir + "\x00")

	for _, process := range processes {
		if name := process.Name(); name[0] < '0' || name[0] > '9' {
			continue
		}

		// A process that has ended reads as nothing, a zombie included.
		line, err := os.ReadFile(filepath.Join("/proc", process.Name(), "cmdline"))
		if err == nil && bytes.Contains(line, named) {
			return true
		}
	}

	return false
}

// writesLate is the command of a stand-in for a helper: one that names dir as
// its profile and writes into it a moment after it was started.
func writesLate(dir string) []string {
	return []string{
		"sh", "-c",
		`sleep 0.3; dir="${1#--user-data-dir=}"; mkdir -p "$dir/Default"; echo late > "$dir/Default/late"`,
		"network-service", "--user-data-dir=" + dir,
	}
}
