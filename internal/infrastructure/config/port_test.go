package config_test

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
)

// A metrics port something already answers on is refused before GoFr is built,
// as the served port is, so the refusal reaches the console instead of going
// down with GoFr's Fatal.
func TestPortInUseNamesAMetricsPortThatIsTaken(t *testing.T) {
	// Held on every interface, which a dial to the bare port reaches whichever
	// loopback address it tries first.
	held, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("cannot take a port to hold: %v", err)
	}

	t.Cleanup(func() { _ = held.Close() })

	free, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("cannot find a free port: %v", err)
	}

	served := free.Addr().(*net.TCPAddr).Port
	_ = free.Close()

	taken := held.Addr().(*net.TCPAddr).Port

	t.Setenv("HTTP_PORT", strconv.Itoa(served))
	t.Setenv("METRICS_PORT", strconv.Itoa(taken))

	err = config.PortInUse(context.Background())
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("port %d, where the metrics are served", taken)) {
		t.Errorf("a metrics port that is taken was answered with %v", err)
	}
}

// The installer listens where the application will be served once it has its
// database, so that the address somebody opened for the installer is the one the
// application answers on afterwards.
func TestTheInstallerListensWhereTheApplicationWillBeServed(t *testing.T) {
	for _, raw := range []string{"", "8080", "0", "-1", "eighty"} {
		t.Setenv("HTTP_PORT", raw)

		want := strconv.Itoa(config.ServedPort(mapConfig{"HTTP_PORT": raw}))
		if got := config.InstallerSettings().HTTPPort; got != want {
			t.Errorf("with HTTP_PORT=%q the installer listens on %q, and the application will be served on %s",
				raw, got, want)
		}
	}
}

// The served port is read the way GoFr reads HTTP_PORT, in its factory.go:
// whatever strconv.Atoi cannot read, and anything not positive, is 8000. Read any
// other way, a part asking where the application is served is told a port GoFr
// does not serve.
func TestTheServedPortIsReadTheWayGoFrReadsIt(t *testing.T) {
	for raw, want := range map[string]int{
		"":       8000,
		"8080":   8080,
		"0":      8000,
		"-1":     8000,
		"eighty": 8000,
		" 8080":  8000,
	} {
		if got := config.ServedPort(mapConfig{"HTTP_PORT": raw}); got != want {
			t.Errorf("HTTP_PORT=%q is served on %d, where GoFr serves %d", raw, got, want)
		}
	}
}
