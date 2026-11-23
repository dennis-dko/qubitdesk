package mailbox_test

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// imapOnLoopback starts an IMAP server in memory on the loopback address, in
// the clear, holding one message in desk@example.com's inbox, and answers the
// port it listens on.
func imapOnLoopback(t *testing.T) int {
	t.Helper()

	memory := imapmemserver.New()
	user := imapmemserver.NewUser("desk@example.com", "desk-password")

	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}

	message := []byte("From: carl@example.com\r\nTo: desk@example.com\r\nSubject: Printer\r\n\r\nIt jams.\r\n")
	if _, err := user.Append("INBOX", bytes.NewReader(message), &imap.AppendOptions{}); err != nil {
		t.Fatal(err)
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

	return listener.Addr().(*net.TCPAddr).Port
}

// codeOf is the code a refusal carries.
func codeOf(err error) string {
	if detail, ok := apperror.Detail(err); ok {
		return detail.Code
	}

	return ""
}

// Signing in to a mailbox answers how many messages its folder holds, and a
// failure says which step failed: nobody answering, no encryption where the
// account asks for it, the sign-in refused, the folder not there.
func TestCheckingAMailboxSaysWhatItFoundOrWhereItFailed(t *testing.T) {
	port := imapOnLoopback(t)
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
	}

	messages, err := mailbox.Check(context.Background(), account, "desk-password")
	if err != nil || messages != 1 {
		t.Fatalf("the inbox holds %d messages, %v; want the one appended", messages, err)
	}

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	nobody := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()

	for name, tc := range map[string]struct {
		change   func(*model.MailAccount)
		password string
		code     string
	}{
		"a wrong password":     {func(*model.MailAccount) {}, "guessed", "mailSignInRefused"},
		"a folder not there":   {func(a *model.MailAccount) { a.Folder = "Archive" }, "desk-password", "mailFolderMissing"},
		"nobody at the port":   {func(a *model.MailAccount) { a.Port = nobody }, "desk-password", "mailUnreachable"},
		"TLS to a plain inbox": {func(a *model.MailAccount) { a.Security = model.MailSecurityTLS }, "desk-password", "mailTLSFailed"},
	} {
		tried := account
		tc.change(&tried)

		if _, err := mailbox.Check(context.Background(), tried, tc.password); codeOf(err) != tc.code {
			t.Errorf("checking with %s answered %v, want %s", name, err, tc.code)
		}
	}
}

// A mailbox that takes the connection and never greets holds the check up for
// no longer than the caller's deadline.
func TestAMailboxThatNeverAnswersIsGivenUpOnAtTheDeadline(t *testing.T) {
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

	_, err = mailbox.Check(ctx, model.MailAccount{
		Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "desk@example.com",
		Security: model.MailSecurityNone, Folder: "INBOX",
	}, "desk-password")

	if codeOf(err) != "mailUnreachable" || time.Since(started) > 5*time.Second {
		t.Errorf("a silent mailbox answered %v after %v; want it given up on at the deadline", err, time.Since(started))
	}
}
