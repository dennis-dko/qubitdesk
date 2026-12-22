package main

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"gofr.dev/pkg/gofr/logging"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// HTTPS that cannot start leaves the process serving plain HTTP, on purpose -
// doc/security.md says why - and what it owes whoever runs it is the line both
// guides quote, because searching the log for that line is how the failure is
// found. A line worded otherwise is a failure the search walks past.
func TestHTTPSThatCannotStartSaysSoInTheLineTheGuidesQuote(t *testing.T) {
	// Held on every interface, where the front end binds: holding only 127.0.0.1
	// is no conflict on Windows.
	held, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("cannot take a port to hold: %v", err)
	}

	t.Cleanup(func() { _ = held.Close() })

	taken := held.Addr().(*net.TCPAddr).Port
	absent := filepath.Join(tempdir.New(t), "absent.pem")

	for _, c := range []struct {
		name string
		cfg  appconfig.Config
		says string
	}{
		{
			name: "no way to a certificate",
			cfg:  appconfig.Config{TLSEnabled: true},
			says: "TLS needs either TLS_DOMAINS",
		},
		{
			name: "a certificate that cannot be read",
			cfg:  appconfig.Config{TLSEnabled: true, TLSCertFile: absent, TLSKeyFile: absent},
			says: "cannot read the certificate and key",
		},
		{
			name: "a port that cannot be bound",
			cfg: appconfig.Config{TLSEnabled: true, TLSDomains: []string{"time.example"},
				TLSCacheDir: tempdir.New(t), TLSPort: taken},
			says: fmt.Sprintf("cannot bind :%d", taken),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			logger := &lineLogger{Logger: logging.NewMockLogger(logging.ERROR)}

			if stop := startTLS(logger, 8000, c.cfg); stop != nil {
				_ = stop(context.Background())

				t.Fatal("HTTPS that could not start was reported as started")
			}

			if len(logger.lines) != 1 {
				t.Fatalf("want the one line, got %q", logger.lines)
			}

			line := logger.lines[0]
			if !strings.HasPrefix(line, "ERROR could not start HTTPS: ") ||
				!strings.Contains(line, c.says) ||
				!strings.HasSuffix(line, "; continuing without HTTPS") {
				t.Errorf("the log says %q, not what the guides quote: "+
					"could not start HTTPS: %s …; continuing without HTTPS", line, c.says)
			}
		})
	}
}
