package test

import (
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// publishedPort reads the address a port is published on, where one is named,
// and the port on the host, in the two ways the files below write them: quoted
// in the compose file, bare under a job's services.
var publishedPort = regexp.MustCompile(`(?m)^\s*-\s*"?(?:([\d.]+):)?(\d+):\d+"?\s*$`)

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
			number, err := strconv.Atoi(port[2])
			if err != nil {
				t.Fatalf("%s publishes %q, which is not a number: %v", file, port[2], err)
			}

			if number >= firstHandedOut {
				t.Errorf("%s publishes %d on the host, where the system hands out ports of its own from %d up",
					file, number, firstHandedOut)
			}
		}
	}
}

// The test containers answer the machine they run on and nobody else.
//
// Their passwords are printed in this repository. And on Windows, WSL's relay
// takes a port that is published on every address for itself on 127.0.0.1 and
// ::1, in front of Docker, and stops passing its connections on after a while:
// on 2026-12-23 it did so in the middle of a run against MySQL - taking them and
// answering nothing, then refusing them - and two hundred cases failed while the
// server answered on Docker's own address. A port published on 127.0.0.1 is
// Docker's there, and the relay leaves it alone.
func TestTheTestContainersAnswerThisMachineAlone(t *testing.T) {
	t.Parallel()

	const file = "test/docker-compose.yml"

	found := publishedPort.FindAllStringSubmatch(read(t, filepath.Join("..", filepath.FromSlash(file))), -1)
	if len(found) == 0 {
		t.Fatalf("%s publishes no port this can read", file)
	}

	for _, port := range found {
		if port[1] != "127.0.0.1" {
			t.Errorf("%s publishes %s on every address of the machine; want 127.0.0.1:%[2]s", file, port[2])
		}
	}
}
