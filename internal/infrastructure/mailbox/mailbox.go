package mailbox

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// patience is how long a mailbox is given to answer when the caller's context
// sets no deadline of its own.
const patience = 30 * time.Second

// Check signs in to a mailbox with the password given and opens the folder it
// is read from, answering how many messages the folder holds. What fails is
// refused with a code saying which step failed, because "it did not work" is
// not something anybody setting a mailbox up can act on.
func Check(ctx context.Context, account model.MailAccount, password string) (uint32, error) {
	client, err := dial(ctx, account)
	if err != nil {
		return 0, err
	}
	defer func() { _ = client.Close() }()

	if err := client.Login(account.Username, password).Wait(); err != nil {
		return 0, apperror.Invalidf("the mailbox refused the sign-in: %v", err).
			WithCode("mailSignInRefused", account.Username)
	}

	selected, err := client.Select(account.Folder, nil).Wait()
	if err != nil {
		return 0, apperror.Invalidf("the mailbox has no folder %q: %v", account.Folder, err).
			WithCode("mailFolderMissing", account.Folder)
	}

	_ = client.Logout().Wait()

	return selected.NumMessages, nil
}

// dial connects to a mailbox the way its account says, within the caller's
// deadline, and waits for its greeting.
func dial(ctx context.Context, account model.MailAccount) (*imapclient.Client, error) {
	address := net.JoinHostPort(account.Host, strconv.Itoa(account.Port))

	unreachable := func(err error) error {
		return apperror.Invalidf("the mailbox at %s did not answer: %v", address, err).
			WithCode("mailUnreachable", address)
	}

	conn, err := connect(ctx, address)
	if err != nil {
		return nil, unreachable(err)
	}

	options := &imapclient.Options{TLSConfig: &tls.Config{ServerName: account.Host, MinVersion: tls.VersionTLS12}}

	var client *imapclient.Client

	switch account.Security {
	case model.MailSecurityTLS:
		secured := tls.Client(conn, options.TLSConfig)
		if err := secured.HandshakeContext(ctx); err != nil {
			_ = conn.Close()

			return nil, tlsFailed(address, err)
		}

		client = imapclient.New(secured, options)
	case model.MailSecurityStartTLS:
		client, err = imapclient.NewStartTLS(conn, options)
		if err != nil {
			_ = conn.Close()

			return nil, tlsFailed(address, err)
		}
	default:
		client = imapclient.New(conn, options)
	}

	if err := client.WaitGreeting(); err != nil {
		_ = client.Close()

		return nil, unreachable(err)
	}

	return client, nil
}

// connect dials a mail server within the caller's deadline, or within patience
// where the caller sets none, on a connection none of whose deadlines can be
// set past it.
func connect(ctx context.Context, address string) (net.Conn, error) {
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(patience)
	}

	dialled, err := (&net.Dialer{Deadline: deadline}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}

	conn := bounded{Conn: dialled, deadline: deadline}

	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()

		return nil, err
	}

	return conn, nil
}

// bounded is a connection none of whose deadlines can be set later than the
// caller's. The client sets its own as it waits for each answer, and a deadline
// set once on the connection was simply replaced: a mailbox that took the
// connection and never greeted held a check for the library's minute rather
// than the caller's fraction of a second - measured, by the test that does
// exactly that. A deadline of none is the caller's as well.
type bounded struct {
	net.Conn
	deadline time.Time
}

func (c bounded) clamp(t time.Time) time.Time {
	if t.IsZero() || t.After(c.deadline) {
		return c.deadline
	}

	return t
}

func (c bounded) SetDeadline(t time.Time) error      { return c.Conn.SetDeadline(c.clamp(t)) }
func (c bounded) SetReadDeadline(t time.Time) error  { return c.Conn.SetReadDeadline(c.clamp(t)) }
func (c bounded) SetWriteDeadline(t time.Time) error { return c.Conn.SetWriteDeadline(c.clamp(t)) }

// tlsFailed refuses a mailbox whose encryption could not be agreed: a
// certificate for another name, one nobody vouches for, or a server that does
// not speak TLS where the account says it does.
func tlsFailed(address string, err error) error {
	var verify *tls.CertificateVerificationError
	if errors.As(err, &verify) {
		return apperror.Invalidf("the certificate of %s is not trusted: %v", address, err).
			WithCode("mailTLSFailed", address)
	}

	return apperror.Invalidf("no encrypted connection to %s: %v", address, err).WithCode("mailTLSFailed", address)
}
