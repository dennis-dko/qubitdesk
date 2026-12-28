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
	accepts            func(token string) bool

	mu       sync.Mutex
	received []Message
	refused  map[string]string
}

// Option changes what a server offers.
type Option func(*Server)

// LoginOnly offers signing in with LOGIN alone, as Exchange Online does beside
// XOAUTH2.
func LoginOnly() Option { return func(s *Server) { s.mechanisms = "LOGIN" } }

// XOAuth2 offers signing in with XOAUTH2 beside LOGIN, as Exchange Online
// does, taking an access token where accepts says it is good and refusing the
// password, as Exchange does once passwords are switched off. A token it does
// not take is answered as a provider answers one: with a challenge carrying
// the error, and the refusal once the client has answered that with nothing.
func XOAuth2(accepts func(token string) bool) Option {
	return func(s *Server) { s.mechanisms, s.accepts = "LOGIN XOAUTH2", accepts }
}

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
		mechanisms: "PLAIN LOGIN", listener: listener, refused: map[string]string{},
	}

	for _, option := range options {
		option(s)
	}

	go s.serve()

	t.Cleanup(func() { _ = listener.Close() })

	return s
}

// Refuse makes the server turn a recipient away for good, as a server does an
// address it has no mailbox for.
func (s *Server) Refuse(address string) {
	s.answer(address, "550-5.1.1 No such user here.\r\n550 5.1.1 Check the address.")
}

// PutOff makes the server turn a recipient away for now, as a server does one
// whose mailbox is full.
func (s *Server) PutOff(address string) {
	s.answer(address, "452 4.2.2 The mailbox is full.")
}

func (s *Server) answer(address, reply string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refused[strings.ToLower(address)] = reply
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
			name, ok := s.signIn(text, argument)
			if !ok || name != s.username {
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
			if refusal := s.refusalOf(recipient); refusal != "" {
				reply(refusal)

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

// signIn reads who signs in, the way the mechanism named says it, and whether
// what they prove it with holds: the password, or an access token where the
// server takes one, and then never the password.
func (s *Server) signIn(text *textproto.Conn, argument string) (string, bool) {
	mechanism, initial, _ := strings.Cut(argument, " ")
	if !strings.Contains(" "+s.mechanisms+" ", " "+strings.ToUpper(mechanism)+" ") {
		return "", false
	}

	byPassword := func(name, password string) (string, bool) {
		return name, s.accepts == nil && password == s.password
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

	initially := func() (string, bool) {
		if initial == "" {
			return ask("")
		}

		decoded, err := base64.StdEncoding.DecodeString(initial)

		return string(decoded), err == nil
	}

	switch strings.ToUpper(mechanism) {
	case "PLAIN":
		said, ok := initially()
		if !ok {
			return "", false
		}

		parts := strings.Split(said, "\x00")
		if len(parts) != 3 {
			return "", false
		}

		return byPassword(parts[1], parts[2])
	case "XOAUTH2":
		said, ok := initially()
		if !ok {
			return "", false
		}

		name, token, ok := bearer(said)
		if !ok || !s.accepts(token) {
			_, _ = ask(`{"status":"401","schemes":"Bearer"}`)

			return "", false
		}

		return name, true
	default:
		name, ok := ask("Username:")
		if !ok {
			return "", false
		}

		password, ok := ask("Password:")
		if !ok {
			return "", false
		}

		return byPassword(name, password)
	}
}

// bearer reads what XOAUTH2 says - user=, then auth=Bearer and the token, each
// ended by a ^A and the whole by another - into the user and the token.
func bearer(said string) (string, string, bool) {
	fields, ended := strings.CutSuffix(said, "\x01\x01")
	user, token, cut := strings.Cut(fields, "\x01auth=Bearer ")
	user, named := strings.CutPrefix(user, "user=")

	return user, token, ended && cut && named
}

func (s *Server) refusalOf(address string) string {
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
