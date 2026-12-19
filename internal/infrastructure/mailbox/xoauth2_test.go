package mailbox_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/imaptest"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// accessToken is the one token the test servers below take.
const accessToken = "access-token-from-the-provider"

func takesTheAccessToken(token string) bool { return token == accessToken }

// A mailbox naming a sign-in profile is signed in to with the access token the
// profile got, through XOAUTH2 - checked and read alike - and another token is
// a refused sign-in. Its password is not what opens it: a provider that has
// switched passwords off refuses one.
func TestAMailboxNamingASignInProfileIsOpenedWithItsToken(t *testing.T) {
	port := imaptest.Start(t,
		imaptest.Holding(crlf("From: carl@example.com", "To: desk@example.com", "Subject: Printer", "", "It jams.")),
		imaptest.XOAuth2(takesTheAccessToken)).Port

	profile := uint(1)
	account := model.MailAccount{
		Host: "127.0.0.1", Port: port, Username: "desk@example.com", Security: model.MailSecurityNone, Folder: "INBOX",
		OAuthProfileID: &profile,
	}

	if messages, err := mailbox.Check(context.Background(), account, accessToken); err != nil || messages != 1 {
		t.Fatalf("checking with the token found %d messages, %v; want the one there", messages, err)
	}

	if _, err := mailbox.Check(context.Background(), account, "an-expired-token"); codeOf(err) != "mailSignInRefused" {
		t.Errorf("checking with another token answered %v, want mailSignInRefused", err)
	}

	byPassword := account
	byPassword.OAuthProfileID = nil

	if _, err := mailbox.Check(context.Background(), byPassword, "desk-password"); codeOf(err) != "mailSignInRefused" {
		t.Errorf("checking with the password answered %v, want mailSignInRefused", err)
	}

	var taken [][]byte

	report, err := mailbox.Read(context.Background(), account, accessToken, mailbox.Limits{Messages: 50, Bytes: 1 << 20},
		func(_ context.Context, raw []byte) error {
			taken = append(taken, raw)

			return nil
		})
	if err != nil || report.Taken != 1 || len(taken) != 1 || !bytes.Contains(taken[0], []byte("It jams.")) {
		t.Errorf("reading with the token took %+v and %d message(s), %v; want the printer's", report, len(taken), err)
	}
}

// An outgoing server naming a sign-in profile is signed in to with the access
// token the profile got, through XOAUTH2, and another token is a refused
// sign-in - refused at the sign-in, rather than taken for a sign-in that worked
// and found out at the sender, which is what answering the server's error
// with nothing is for. Its password is not what opens it.
func TestAnOutgoingServerNamingASignInProfileIsSignedInToWithItsToken(t *testing.T) {
	server := smtptest.Start(t, "desk@example.com", "desk-password", smtptest.XOAuth2(takesTheAccessToken))

	profile := uint(1)
	out := model.OutgoingMail{
		Host: "127.0.0.1", Port: server.Port, Security: model.MailSecurityNone,
		Username: "desk@example.com", From: "desk@example.com", OAuthProfileID: &profile,
	}

	message := []byte("Subject: Hello\r\n\r\nIt works.\r\n")
	if err := mailbox.Send(context.Background(), out, accessToken, "desk@example.com", []string{"carl@example.com"}, message); err != nil {
		t.Fatalf("sending with the token answered %v", err)
	}

	if got := server.WaitFor(t, 1, 5*time.Second)[0]; got.User != "desk@example.com" {
		t.Errorf("the message was handed over signed in as %q, want desk@example.com", got.User)
	}

	if err := mailbox.CheckOutgoing(context.Background(), out, "an-expired-token"); codeOf(err) != "mailSignInRefused" {
		t.Errorf("checking with another token answered %v, want mailSignInRefused", err)
	}

	byPassword := out
	byPassword.OAuthProfileID = nil

	if err := mailbox.CheckOutgoing(context.Background(), byPassword, "desk-password"); codeOf(err) != "mailSignInRefused" {
		t.Errorf("checking with the password answered %v, want mailSignInRefused", err)
	}
}
