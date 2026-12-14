package smtptest

import (
	"bytes"
	"encoding/base64"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

// Message is what arrived: who it was from, whom it was for, what it said as
// the client wrote it, and who had signed in to send it.
type Message struct {
	From string
	To   []string
	Data []byte
	User string
}

// Server is an SMTP server on the loopback address. Port is where it listens.
type Server struct {
	Port int

	username, password string
	mechanisms         string
	listener           net.Listener

	mu       sync.Mutex
	received []Message
	refused  map[string]bool
}

// Option changes what a server offers.
type Option func(*Server)

// LoginOnly offers signing in with LOGIN alone, as Exchange Online does beside
// XOAUTH2.
func LoginOnly() Option { return func(s *Server) { s.mechanisms = "LOGIN" } }

// Start runs a server until the test ends. With a username it asks to be signed
// in to with that name and password before it takes a message; without one it
// takes messages from anybody, as a relay that knows the machine does.
func Start(t testing.TB, username, password string, options ...Option) *Server {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	s := &Server{
		Port: listener.Addr().(*net.TCPAddr).Port, username: username, password: password,
		mechanisms: "PLAIN LOGIN", listener: listener, refused: map[string]bool{},
	}

	for _, option := range options {
		option(s)
	}

	go s.serve()

	t.Cleanup(func() { _ = listener.Close() })

	return s
}

// Refuse makes the server turn a recipient away, as a server does an address
// it has no mailbox for.
func (s *Server) Refuse(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refused[strings.ToLower(address)] = true
}

// Received is every message taken so far.
func (s *Server) Received() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Message(nil), s.received...)
}

// WaitFor waits until the server has taken n messages, and fails the test if
// it has not within the time given.
func (s *Server) WaitFor(t testing.TB, n int, within time.Duration) []Message {
	t.Helper()

	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if got := s.Received(); len(got) >= n {
			return got
		}
	}

	t.Fatalf("the mail server took %d message(s) within %s, want %d", len(s.Received()), within, n)

	return nil
}

func (s *Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}

		go s.converse(conn)
	}
}

// converse holds one SMTP conversation, as RFC 5321 has it, as far as a client
// sending mail needs it.
func (s *Server) converse(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(time.Minute))

	text := textproto.NewConn(conn)
	reply := func(line string) bool { return text.PrintfLine("%s", line) == nil }

	if !reply("220 smtptest ESMTP") {
		return
	}

	var (
		user    string
		message *Message
	)

	for {
		line, err := text.ReadLine()
		if err != nil {
			return
		}

		verb, argument, _ := strings.Cut(line, " ")

		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			offer := "250-smtptest\r\n250-8BITMIME\r\n250 HELP"
			if s.username != "" {
				offer = "250-smtptest\r\n250-8BITMIME\r\n250 AUTH " + s.mechanisms
			}

			_, _ = conn.Write([]byte(offer + "\r\n"))
		case "AUTH":
			name, password, ok := s.signIn(text, argument)
			if !ok {
				reply("535 5.7.8 Authentication credentials invalid")

				continue
			}

			if name != s.username || password != s.password {
				reply("535 5.7.8 Authentication credentials invalid")

				continue
			}

			user = name
			reply("235 2.7.0 Authentication successful")
		case "MAIL":
			if s.username != "" && user == "" {
				reply("530 5.7.0 Authentication required")

				continue
			}

			message = &Message{From: address(argument), User: user}
			reply("250 2.1.0 OK")
		case "RCPT":
			if message == nil {
				reply("503 5.5.1 MAIL first")

				continue
			}

			recipient := address(argument)
			if s.isRefused(recipient) {
				reply("550 5.1.1 No such user here")

				continue
			}

			message.To = append(message.To, recipient)
			reply("250 2.1.5 OK")
		case "DATA":
			if message == nil || len(message.To) == 0 {
				reply("503 5.5.1 RCPT first")

				continue
			}

			reply("354 Go ahead")

			data, err := text.ReadDotBytes()
			if err != nil {
				return
			}

			message.Data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
			s.take(*message)
			message = nil

			reply("250 2.0.0 Queued")
		case "RSET":
			message = nil
			reply("250 2.0.0 OK")
		case "NOOP":
			reply("250 2.0.0 OK")
		case "QUIT":
			reply("221 2.0.0 Bye")

			return
		default:
			reply("502 5.5.2 Command not recognised")
		}
	}
}

// signIn reads a name and a password the way the mechanism named says them.
func (s *Server) signIn(text *textproto.Conn, argument string) (string, string, bool) {
	mechanism, initial, _ := strings.Cut(argument, " ")
	if !strings.Contains(" "+s.mechanisms+" ", " "+strings.ToUpper(mechanism)+" ") {
		return "", "", false
	}

	ask := func(prompt string) (string, bool) {
		if err := text.PrintfLine("334 %s", base64.StdEncoding.EncodeToString([]byte(prompt))); err != nil {
			return "", false
		}

		line, err := text.ReadLine()
		if err != nil {
			return "", false
		}

		decoded, err := base64.StdEncoding.DecodeString(line)

		return string(decoded), err == nil
	}

	switch strings.ToUpper(mechanism) {
	case "PLAIN":
		var said string

		if initial != "" {
			decoded, err := base64.StdEncoding.DecodeString(initial)
			if err != nil {
				return "", "", false
			}

			said = string(decoded)
		} else {
			var ok bool
			if said, ok = ask(""); !ok {
				return "", "", false
			}
		}

		parts := strings.Split(said, "\x00")
		if len(parts) != 3 {
			return "", "", false
		}

		return parts[1], parts[2], true
	default:
		name, ok := ask("Username:")
		if !ok {
			return "", "", false
		}

		password, ok := ask("Password:")

		return name, password, ok
	}
}

func (s *Server) isRefused(address string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.refused[strings.ToLower(address)]
}

func (s *Server) take(message Message) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.received = append(s.received, message)
}

// address is the address in a MAIL FROM or RCPT TO argument, without its angle
// brackets and whatever parameters follow it.
func address(argument string) string {
	_, rest, _ := strings.Cut(argument, ":")
	rest = strings.TrimSpace(rest)

	if start := strings.Index(rest, "<"); start >= 0 {
		if end := strings.Index(rest[start:], ">"); end >= 0 {
			return rest[start+1 : start+end]
		}
	}

	field, _, _ := strings.Cut(rest, " ")

	return field
}
