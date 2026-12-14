//go:build integration

package integration

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A request asking to be upgraded to a WebSocket is answered as the request it
// is, and its connection is not handed over.
//
// This application serves no WebSocket. Up to v1.64.0 GoFr upgraded any GET
// route a request asked it to, and never closed the connection it had taken
// over, so every such request held a file descriptor for as long as its client
// liked - a way to stop the process accepting anything, open to anybody who can
// reach the port (gofr-dev/gofr issue 4635, fixed in v1.65.0 with no advisory
// that a vulnerability scanner would know). Measured: v1.64.0 answered both
// requests below "101 Switching Protocols", the one that needs a session too.
func TestARequestToUpgradeIsAnsweredAsTheRequestItIs(t *testing.T) {
	t.Parallel()

	a := start(t)
	host := strings.TrimPrefix(a.BaseURL(), "http://")

	for path, want := range map[string]int{
		"/api/v1/branding": http.StatusOK,
		"/api/v1/me":       http.StatusUnauthorized,
	} {
		if got := upgradeAnswer(t, host, path); got != want {
			t.Errorf("a request to upgrade %s was answered %d, want %d as for the GET it is", path, got, want)
		}
	}
}

// upgradeAnswer sends a WebSocket handshake for path and returns the status
// that comes back.
func upgradeAnswer(t *testing.T, host, path string) int {
	t.Helper()

	conn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		t.Fatalf("dialling %s: %v", host, err)
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n", path, host); err != nil {
		t.Fatalf("sending the handshake: %v", err)
	}

	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("reading the answer to the handshake for %s: %v", path, err)
	}

	_ = res.Body.Close()

	return res.StatusCode
}
