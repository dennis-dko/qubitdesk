package mailbox_test

import (
	"bytes"
	"context"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// nobodyListening is a port on the loopback address nothing listens at.
func nobodyListening(t *testing.T) int {
	t.Helper()

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	return port
}

// Checking the outgoing server signs in and offers it the address mail goes
// out from, sending nothing, and what fails says which step failed.
func TestCheckingTheOutgoingServerSaysWhereItFailed(t *testing.T) {
	server := smtptest.Start(t, "desk@example.com", "desk-password")
	server.Refuse("refused@example.com")

	out := model.OutgoingMail{
		Host: "127.0.0.1", Port: server.Port, Security: model.MailSecurityNone,
		Username: "desk@example.com", From: "desk@example.com",
	}

	if err := mailbox.CheckOutgoing(context.Background(), out, "desk-password"); err != nil {
		t.Fatalf("checking the server answered %v", err)
	}

	if got := server.Received(); len(got) != 0 {
		t.Errorf("checking the server sent %d message(s)", len(got))
	}

	nobody := nobodyListening(t)

	for name, tc := range map[string]struct {
		change   func(*model.OutgoingMail)
		password string
		code     string
	}{
		"a wrong password":           {func(*model.OutgoingMail) {}, "guessed", "mailSignInRefused"},
		"an address it turns away":   {func(o *model.OutgoingMail) { o.From = "refused@example.com" }, "desk-password", "mailRecipientRefused"},
		"nobody at the port":         {func(o *model.OutgoingMail) { o.Port = nobody }, "desk-password", "mailUnreachable"},
		"TLS to a plain server":      {func(o *model.OutgoingMail) { o.Security = model.MailSecurityTLS }, "desk-password", "mailTLSFailed"},
		"STARTTLS it does not offer": {func(o *model.OutgoingMail) { o.Security = model.MailSecurityStartTLS }, "desk-password", "mailTLSFailed"},
	} {
		tried := out
		tc.change(&tried)

		if err := mailbox.CheckOutgoing(context.Background(), tried, tc.password); codeOf(err) != tc.code {
			t.Errorf("checking with %s answered %v, want %s", name, err, tc.code)
		}
	}
}

// A message is handed to the server from the sender and for the recipients
// given, signed in with PLAIN where the server offers it and with LOGIN where
// it offers nothing else, and without signing in to a relay that asks nobody.
func TestAMessageIsHandedToTheOutgoingServer(t *testing.T) {
	message := []byte("Subject: Hello\r\n\r\nIt works.\r\n")
	to := []string{"carl@example.com", "dora@example.com"}

	for name, tc := range map[string]struct {
		username string
		options  []smtptest.Option
	}{
		"PLAIN":      {"desk@example.com", nil},
		"LOGIN only": {"desk@example.com", []smtptest.Option{smtptest.LoginOnly()}},
		"a relay":    {"", nil},
	} {
		server := smtptest.Start(t, tc.username, "desk-password", tc.options...)
		out := model.OutgoingMail{
			Host: "127.0.0.1", Port: server.Port, Security: model.MailSecurityNone, Username: tc.username,
		}

		if err := mailbox.Send(context.Background(), out, "desk-password", "desk@example.com", to, message); err != nil {
			t.Errorf("sending through %s answered %v", name, err)

			continue
		}

		got := server.WaitFor(t, 1, 5*time.Second)[0]
		if got.From != "desk@example.com" || !slices.Equal(got.To, to) || got.User != tc.username ||
			!bytes.Contains(got.Data, []byte("It works.")) {
			t.Errorf("sending through %s handed over %+v", name, got)
		}
	}
}

// A recipient the server turns away for good is not worth trying again, one it puts off
// is. So is what fails with every message alike - a server that does not answer, or a
// password or a certificate somebody has yet to put right - or an evening with the wrong
// password would have every answer written in it given up.
func TestAFailedMessageSaysWhetherTryingAgainCanHelp(t *testing.T) {
	server := smtptest.Start(t, "desk@example.com", "desk-password")
	server.Refuse("nobody@example.com")
	server.PutOff("dora@example.com")

	for name, tc := range map[string]struct {
		to, password string
		set          func(*model.OutgoingMail)
		code         string
		again        bool
	}{
		"a recipient turned away": {"nobody@example.com", "desk-password", func(*model.OutgoingMail) {}, "mailRecipientRefused", false},
		"a recipient put off":     {"dora@example.com", "desk-password", func(*model.OutgoingMail) {}, "mailRecipientRefused", true},
		"a server that is not there": {"carl@example.com", "desk-password", func(out *model.OutgoingMail) {
			out.Port = nobodyListening(t)
		}, "mailUnreachable", true},
		"a password changed there": {"carl@example.com", "the-old-password", func(*model.OutgoingMail) {}, "mailSignInRefused", true},
		"a server without encryption": {"carl@example.com", "desk-password", func(out *model.OutgoingMail) {
			out.Security = model.MailSecurityStartTLS
		}, "mailTLSFailed", true},
	} {
		out := model.OutgoingMail{
			Host: "127.0.0.1", Port: server.Port, Security: model.MailSecurityNone, Username: "desk@example.com",
		}
		tc.set(&out)

		err := mailbox.Send(context.Background(), out, tc.password, "desk@example.com", []string{tc.to},
			[]byte("Subject: Hello\r\n\r\nIt works.\r\n"))
		if codeOf(err) != tc.code || mailbox.Temporary(err) != tc.again {
			t.Errorf("%s answered %v, worth trying again: %v; want %s and %v", name, err, mailbox.Temporary(err), tc.code, tc.again)
		}
	}
}

// An outgoing server that takes the connection and never greets holds the
// check up for no longer than the caller's deadline.
func TestAnOutgoingServerThatNeverAnswersIsGivenUpOnAtTheDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	held := make(chan net.Conn, 1)

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			held <- conn
		}
	}()

	t.Cleanup(func() {
		select {
		case conn := <-held:
			_ = conn.Close()
		default:
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	started := time.Now()

	err = mailbox.CheckOutgoing(ctx, model.OutgoingMail{
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Security: model.MailSecurityNone,
		From: "desk@example.com",
	}, "")

	if codeOf(err) != "mailUnreachable" || time.Since(started) > 5*time.Second {
		t.Errorf("a silent server answered %v after %v; want it given up on at the deadline", err, time.Since(started))
	}
}
