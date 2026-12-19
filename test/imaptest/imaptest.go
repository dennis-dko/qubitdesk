package imaptest

import (
	"bytes"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
)

// Server is an IMAP server on the loopback address. Port is where it listens.
type Server struct {
	Port int

	messages [][]byte
	accepts  func(token string) bool
}

// Option changes what a server holds or how it is signed in to.
type Option func(*Server)

// Holding puts the messages given into the inbox, in that order.
func Holding(messages ...[]byte) Option {
	return func(s *Server) { s.messages = append(s.messages, messages...) }
}

// XOAuth2 makes the mailbox take an access token through XOAUTH2 where
// accepts says the token is good - one a provider in oidctest gave, say - and
// refuse its password, as a provider does that has switched passwords off. A
// token it does not take is answered as Google and Microsoft answer one: with
// a challenge carrying the error, and the refusal once the client has answered
// that with nothing.
func XOAuth2(accepts func(token string) bool) Option {
	return func(s *Server) { s.accepts = accepts }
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
			if s.accepts != nil {
				return &tokenSession{Session: memory.NewSession(), accepts: s.accepts}, nil, nil
			}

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

// tokenSession is a session of the memory server that is signed in to through
// XOAUTH2 alone.
type tokenSession struct {
	imapserver.Session

	accepts func(token string) bool
}

var _ imapserver.SessionSASL = (*tokenSession)(nil)

// Login refuses the password, whichever it is.
func (s *tokenSession) Login(string, string) error { return imapserver.ErrAuthFailed }

func (s *tokenSession) AuthenticateMechanisms() []string { return []string{"XOAUTH2"} }

func (s *tokenSession) Authenticate(mechanism string) (sasl.Server, error) {
	if mechanism != "XOAUTH2" {
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL mechanism not supported"}
	}

	return &xoauth2Server{session: s}, nil
}

// xoauth2Server signs a session in as the user XOAUTH2 names where the token
// it carries is one the session accepts.
type xoauth2Server struct {
	session *tokenSession
	refused bool
}

func (x *xoauth2Server) Next(response []byte) ([]byte, bool, error) {
	switch {
	case x.refused:
		return nil, true, imapserver.ErrAuthFailed
	case response == nil:
		return nil, false, nil
	}

	user, token, ok := bearer(string(response))
	if !ok || !x.session.accepts(token) {
		x.refused = true

		return []byte(`{"status":"401","schemes":"Bearer"}`), false, nil
	}

	return nil, true, x.session.Session.Login(user, "desk-password")
}

// bearer reads what XOAUTH2 says - user=, then auth=Bearer and the token, each
// ended by a ^A and the whole by another - into the user and the token.
func bearer(said string) (string, string, bool) {
	fields, ended := strings.CutSuffix(said, "\x01\x01")
	user, token, cut := strings.Cut(fields, "\x01auth=Bearer ")
	user, named := strings.CutPrefix(user, "user=")

	return user, token, ended && cut && named
}
