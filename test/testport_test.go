package test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// publishedPort reads a port published on the host, in the two ways the files
// below write one: quoted in the compose file, bare under a job's services.
var publishedPort = regexp.MustCompile(`(?m)^\s*-\s*"?(\d+):\d+"?\s*$`)

// The test containers publish no port on the host that the system hands out to
// connections of its own, so nothing else on the machine can be holding one
// when they start.
//
// Linux takes the local end of an outgoing connection from 32768 to 60999, and
// Windows from 49152 up, where Hyper-V also reserves ranges of its own at every
// boot. A port in either range is free most of the time and taken some of the
// time. On 2026-12-07 a pull request's directory and tracing job failed before
// a single test ran, because Docker on the runner could not bind the collector's
// 51686: "address already in use". And on the maintainer's machine a reserved
// range once covered 55432, where the test PostgreSQL listened.
func TestTheTestContainersPublishNoPortTheSystemHandsOut(t *testing.T) {
	t.Parallel()

	// Linux's first; Windows' starts higher.
	const firstHandedOut = 32768

	for _, file := range []string{"test/docker-compose.yml", ".github/workflows/ci.yml"} {
		found := publishedPort.FindAllStringSubmatch(read(t, filepath.Join("..", filepath.FromSlash(file))), -1)

		// A file this reads no port in has not been measured, which is not the
		// same as a file without a port in the range.
		if len(found) == 0 {
			t.Errorf("%s publishes no port this can read", file)
		}

		for _, port := range found {
			number, err := strconv.Atoi(port[1])
			if err != nil {
				t.Fatalf("%s publishes %q, which is not a number: %v", file, port[1], err)
			}

			if number >= firstHandedOut {
				t.Errorf("%s publishes %d on the host, where the system hands out ports of its own from %d up",
					file, number, firstHandedOut)
			}
		}
	}
}
