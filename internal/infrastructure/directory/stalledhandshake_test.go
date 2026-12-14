package directory

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// startTLSAccepted is a directory's answer to the first request on a connection
// when that request is StartTLS: message 1, an extended response, success.
var startTLSAccepted = []byte{0x30, 0x0c, 0x02, 0x01, 0x01, 0x78, 0x07, 0x0a, 0x01, 0x00, 0x04, 0x00, 0x04, 0x00}

// A directory that agrees to StartTLS and then never answers the handshake is
// given up on within the time a sign-in waits on a directory, rather than
// holding the sign-in - or a scheduled run - for as long as the connection
// stays open. The client runs that handshake on the connection with no
// deadline of its own.
func TestADirectoryThatStallsItsHandshakeIsGivenUpOn(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("cannot listen: %v", err)
	}

	var (
		mu   sync.Mutex
		held []net.Conn
	)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			mu.Lock()
			held = append(held, conn)
			mu.Unlock()

			request := make([]byte, 512)
			if _, err := conn.Read(request); err == nil {
				_, _ = conn.Write(startTLSAccepted)
			}
		}
	}()

	// Closing what was taken is what lets a handshake that never gave up go.
	t.Cleanup(func() {
		_ = listener.Close()

		mu.Lock()
		defer mu.Unlock()

		for _, conn := range held {
			_ = conn.Close()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	config := model.LDAPConfig{
		Enabled: true, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		StartTLS: true, BaseDN: "dc=example,dc=org",
	}

	answered := make(chan error, 1)

	go func() { answered <- New().TestConnection(ctx, config) }()

	select {
	case err := <-answered:
		if err == nil {
			t.Fatal("a directory that never finished its handshake was taken for a working one")
		}

		t.Logf("given up on: %v", err)
	case <-time.After(15 * time.Second):
		t.Fatal("still waiting on a directory that never finished its handshake after 15s; the sign-in gives it 2")
	}
}
