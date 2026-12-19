package imaptest

import (
	"bytes"
	"net"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// Server is an IMAP server on the loopback address. Port is where it listens.
type Server struct {
	Port int

	messages [][]byte
}

// Option changes what a server holds.
type Option func(*Server)

// Holding puts the messages given into the inbox, in that order.
func Holding(messages ...[]byte) Option {
	return func(s *Server) { s.messages = append(s.messages, messages...) }
}

// Start runs a server until the test ends. It holds one mailbox,
// desk@example.com's, signed in to with desk-password, whose inbox is empty
// unless an option fills it.
func Start(t testing.TB, options ...Option) *Server {
	t.Helper()

	s := &Server{}
	for _, option := range options {
		option(s)
	}

	memory := imapmemserver.New()
	user := imapmemserver.NewUser("desk@example.com", "desk-password")

	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}

	for _, message := range s.messages {
		if _, err := user.Append("INBOX", bytes.NewReader(message), &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	memory.AddUser(user)

	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memory.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}},
		InsecureAuth: true,
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	s.Port = listener.Addr().(*net.TCPAddr).Port

	return s
}
