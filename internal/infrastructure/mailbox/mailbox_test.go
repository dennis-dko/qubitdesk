package mailbox_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/test/imaptest"
)

// imapOnLoopback starts the tests' IMAP server holding the messages given in
// desk@example.com's inbox - one about a printer where none are given - and
// answers the port it listens on.
func imapOnLoopback(t *testing.T, messages ...[]byte) int {
	t.Helper()

	if len(messages) == 0 {
		messages = [][]byte{crlf("From: carl@example.com", "To: desk@example.com", "Subject: Printer", "", "It jams.")}
	}

	return imaptest.Start(t, imaptest.Holding(messages...)).Port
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

// flagsOf reads the flags each message of desk@example.com's inbox carries, in
// the order the messages arrived.
func flagsOf(t *testing.T, port int) [][]imap.Flag {
	t.Helper()

	client, err := imapclient.DialInsecure(net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Login("desk@example.com", "desk-password").Wait(); err != nil {
		t.Fatal(err)
	}

	if _, err := client.Select("INBOX", nil).Wait(); err != nil {
		t.Fatal(err)
	}

	messages, err := client.Fetch(imap.SeqSetNum(1, 2, 3), &imap.FetchOptions{Flags: true}).Collect()
	if err != nil {
		t.Fatal(err)
	}

	flags := make([][]imap.Flag, 0, len(messages))
	for _, message := range messages {
		flags = append(flags, message.Flags)
	}

	return flags
}

// A mailbox is read oldest first: what receive keeps is marked seen, what it
// refuses is marked seen and flagged so that it is not read again every minute
// and stays for somebody to look at, and a second reading finds nothing new.
func TestAMailboxIsReadAndWhatWasTakenIsMarked(t *testing.T) {
	port := imapOnLoopback(t,
		crlf("From: a@example.com", "Subject: First", "", "One."),
		crlf("From: b@example.com", "Subject: Refused", "", "Two."),
		crlf("From: c@example.com", "Subject: Third", "", "Three."))
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
	}

	var received []string

	receive := func(_ context.Context, raw []byte) error {
		subject := mailbox.Parse(raw).Subject

		received = append(received, subject)
		if subject == "Refused" {
			return errors.New("not wanted")
		}

		return nil
	}

	report, err := mailbox.Read(context.Background(), account, "desk-password",
		mailbox.Limits{Messages: 10, Bytes: model.MaxMailBytes}, receive)
	if err != nil {
		t.Fatal(err)
	}

	if report.Taken != 2 || len(report.Failed) != 1 || !slices.Equal(received, []string{"First", "Refused", "Third"}) {
		t.Errorf("the reading took %d and failed %v, handing over %v; want two taken and the refused one failed",
			report.Taken, report.Failed, received)
	}

	flags := flagsOf(t, port)
	if len(flags) != 3 || !slices.Contains(flags[0], imap.FlagSeen) || !slices.Contains(flags[1], imap.FlagFlagged) ||
		!slices.Contains(flags[1], imap.FlagSeen) || slices.Contains(flags[2], imap.FlagFlagged) {
		t.Errorf("the messages carry %v; want all seen and the refused one flagged", flags)
	}

	again, err := mailbox.Read(context.Background(), account, "desk-password",
		mailbox.Limits{Messages: 10, Bytes: model.MaxMailBytes}, receive)
	if err != nil || again.Taken != 0 || len(again.Failed) != 0 {
		t.Errorf("a second reading took %d and failed %v (%v); want nothing new", again.Taken, again.Failed, err)
	}
}

// A message the server sends nothing of is flagged and not handed over: read, it
// would be a ticket that says nothing for nobody, and the message seen. The
// tests' server sends nothing of one whose header it cannot read.
func TestAMessageTheServerSendsNothingOfIsNotTaken(t *testing.T) {
	port := imapOnLoopback(t, crlf("From: a@example.com", "this line is no field", "", "One."))
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
	}

	receive := func(_ context.Context, raw []byte) error {
		t.Errorf("%q was handed over", raw)

		return nil
	}

	report, err := mailbox.Read(context.Background(), account, "desk-password",
		mailbox.Limits{Messages: 10, Bytes: model.MaxMailBytes}, receive)
	if err != nil || report.Taken != 0 || len(report.Failed) != 1 || !slices.Contains(flagsOf(t, port)[0], imap.FlagFlagged) {
		t.Errorf("the reading took %d and failed %v (%v); want the message left flagged", report.Taken, report.Failed, err)
	}
}

// A reading takes no more messages than it is allowed, and a message larger
// than it may take is flagged without being handed over.
func TestAReadingTakesNoMoreThanItIsAllowed(t *testing.T) {
	port := imapOnLoopback(t,
		crlf("From: a@example.com", "Subject: First", "", "One."),
		crlf("From: b@example.com", "Subject: Second", "", "Two."),
		crlf("From: c@example.com", "Subject: Third", "", "Three."))
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
	}

	handed := 0
	receive := func(context.Context, []byte) error { handed++; return nil }

	one, err := mailbox.Read(context.Background(), account, "desk-password",
		mailbox.Limits{Messages: 1, Bytes: model.MaxMailBytes}, receive)
	if err != nil || one.Taken != 1 || handed != 1 {
		t.Errorf("a reading allowed one message took %d, handed %d (%v)", one.Taken, handed, err)
	}

	small, err := mailbox.Read(context.Background(), account, "desk-password",
		mailbox.Limits{Messages: 10, Bytes: 10}, receive)
	if err != nil || small.Taken != 0 || len(small.Failed) != 2 || handed != 1 {
		t.Errorf("a reading allowed ten bytes took %d and failed %v, handing over %d (%v); want both left flagged",
			small.Taken, small.Failed, handed-1, err)
	}
}

// A reread hands the messages a reading flagged to receive again, once what
// refused them has been put right: one taken now loses its flag and stays seen,
// one refused again keeps it for the next try, and a message no reading flagged
// is not handed over again.
func TestARereadTakesAgainWhatAReadingFlagged(t *testing.T) {
	port := imapOnLoopback(t,
		crlf("From: a@example.com", "Subject: First", "", "One."),
		crlf("From: b@example.com", "Subject: Mended", "", "Two."),
		crlf("From: c@example.com", "Subject: Still refused", "", "Three."))
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
	}
	limits := mailbox.Limits{Messages: 10, Bytes: model.MaxMailBytes}
	refused := map[string]bool{"Mended": true, "Still refused": true}

	var received []string

	receive := func(_ context.Context, raw []byte) error {
		subject := mailbox.Parse(raw).Subject

		received = append(received, subject)
		if refused[subject] {
			return errors.New("not wanted")
		}

		return nil
	}

	if _, err := mailbox.Read(context.Background(), account, "desk-password", limits, receive); err != nil {
		t.Fatal(err)
	}

	delete(refused, "Mended")
	received = nil

	report, err := mailbox.Reread(context.Background(), account, "desk-password", limits, receive)
	if err != nil {
		t.Fatal(err)
	}

	if report.Taken != 1 || len(report.Failed) != 1 || !slices.Equal(received, []string{"Mended", "Still refused"}) {
		t.Errorf("the reread took %d and failed %v, handing over %v; want the mended one taken and the other refused",
			report.Taken, report.Failed, received)
	}

	flags := flagsOf(t, port)
	if len(flags) != 3 || slices.Contains(flags[0], imap.FlagFlagged) || !slices.Contains(flags[1], imap.FlagSeen) ||
		slices.Contains(flags[1], imap.FlagFlagged) || !slices.Contains(flags[2], imap.FlagFlagged) {
		t.Errorf("the messages carry %v; want the mended one seen without its flag and the other still flagged", flags)
	}

	received = nil

	if _, err := mailbox.Reread(context.Background(), account, "desk-password", limits, receive); err != nil ||
		!slices.Equal(received, []string{"Still refused"}) {
		t.Errorf("a second reread handed over %v (%v); want only the message still flagged", received, err)
	}
}
