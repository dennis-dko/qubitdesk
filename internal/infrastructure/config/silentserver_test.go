package config_test

import (
	"context"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
)

// A probe gives up in its own time on a server that takes the connection and
// never answers - a port forwarded to nothing, a database that has stopped -
// rather than holding the start, the installer or the settings card on it.
func TestAProbeGivesUpOnAServerThatNeverAnswers(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("cannot listen: %v", err)
	}

	var (
		mu   sync.Mutex
		held []net.Conn
	)

	go func() {
		for {
			conn, err := silent.Accept()
			if err != nil {
				return
			}

			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()

	// Closing what was taken is what lets a probe that never gave up go at last.
	t.Cleanup(func() {
		_ = silent.Close()

		mu.Lock()
		defer mu.Unlock()

		for _, conn := range held {
			_ = conn.Close()
		}
	})

	port := strconv.Itoa(silent.Addr().(*net.TCPAddr).Port)

	for _, ds := range []config.Datasource{
		{Dialect: "postgres", Host: "127.0.0.1", Port: port, Name: "qubitdesk", User: "qubitdesk",
			Password: "secret", SSLMode: "disable"},
		{Dialect: "mysql", Host: "127.0.0.1", Port: port, Name: "qubitdesk", User: "qubitdesk",
			Password: "secret"},
	} {
		t.Run(ds.Dialect, func(t *testing.T) {
			answered := make(chan error, 1)
			began := time.Now()

			go func() { answered <- config.ProbeDatasource(context.Background(), ds) }()

			select {
			case err := <-answered:
				// Given up on the server, not refused before reaching it - which a
				// connection the driver cannot read or a refused setting would be,
				// at once.
				if err == nil || time.Since(began) < 4*time.Second {
					t.Fatalf("a server that never answered was answered after %s with %v",
						time.Since(began).Round(time.Millisecond), err)
				}

				t.Logf("gave up after %s: %v", time.Since(began).Round(time.Second), err)
			case <-time.After(20 * time.Second):
				t.Fatal("still waiting on a server that never answers after 20s; the probe means to give up after 8")
			}
		})
	}
}
