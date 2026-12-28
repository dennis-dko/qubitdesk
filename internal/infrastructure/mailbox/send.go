package mailbox

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// CheckOutgoing signs in to the outgoing server and offers it the address mail
// goes out from, as sender and as recipient, taking both back before anything
// is sent. A server that does not answer, will not be signed in to or turns
// the address away says so while it is set up, rather than at the first answer
// to a customer. A sender a server refuses only once it has the message - as
// Exchange Online refuses one the account may not send as - is found by the
// first message.
func CheckOutgoing(ctx context.Context, server model.OutgoingMail, password string) error {
	client, err := submission(ctx, server, password)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	if err := client.Mail(server.From); err != nil {
		return senderRefused(server.From, err)
	}

	if err := client.Rcpt(server.From); err != nil {
		return recipientRefused(server.From, err)
	}

	if err := client.Reset(); err != nil {
		return unreachableServer(server, err)
	}

	_ = client.Quit()

	return nil
}

// Send hands a message to the outgoing server for the recipients given, from
// the address given. What the server refuses is refused with a code saying
// which step it refused, and keeps the server's reply underneath, whose code
// says whether trying again later can help.
func Send(ctx context.Context, server model.OutgoingMail, password, from string, to []string, message []byte) error {
	client, err := submission(ctx, server, password)
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	if err := client.Mail(from); err != nil {
		return senderRefused(from, err)
	}

	for _, recipient := range to {
		if err := client.Rcpt(recipient); err != nil {
			return recipientRefused(recipient, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return messageRefused(err)
	}

	if _, err := writer.Write(message); err != nil {
		return unreachableServer(server, err)
	}

	// The server's verdict on the message is its answer to the closing dot.
	if err := writer.Close(); err != nil {
		return messageRefused(err)
	}

	_ = client.Quit()

	return nil
}

// submission connects to the outgoing server the way it is set up, encrypts
// the connection where it says so and signs in where it names somebody.
func submission(ctx context.Context, server model.OutgoingMail, password string) (*smtp.Client, error) {
	address := net.JoinHostPort(server.Host, strconv.Itoa(server.Port))

	conn, err := connect(ctx, address)
	if err != nil {
		return nil, unreachableServer(server, err)
	}

	config := &tls.Config{ServerName: server.Host, MinVersion: tls.VersionTLS12}

	if server.Security == model.MailSecurityTLS {
		secured := tls.Client(conn, config)
		if err := secured.HandshakeContext(ctx); err != nil {
			_ = conn.Close()

			return nil, tlsFailed(address, err)
		}

		conn = secured
	}

	// The greeting is read here, so a server that takes the connection and
	// never greets is held to the caller's deadline like every other step.
	client, err := smtp.NewClient(conn, server.Host)
	if err != nil {
		_ = conn.Close()

		return nil, unreachableServer(server, err)
	}

	if server.Security == model.MailSecurityStartTLS {
		if offered, _ := client.Extension("STARTTLS"); !offered {
			_ = client.Close()

			return nil, tlsFailed(address, errors.New("the server offers no STARTTLS"))
		}

		if err := client.StartTLS(config); err != nil {
			_ = client.Close()

			return nil, tlsFailed(address, err)
		}
	}

	if server.Username == "" {
		return client, nil
	}

	if err := client.Auth(signIn(client, server, password)); err != nil {
		_ = client.Close()

		return nil, because(apperror.Invalidf("the mail server refused the sign-in: %v", err).
			WithCode("mailSignInRefused", server.Username), err)
	}

	return client, nil
}

// signIn is how the server is signed in to: XOAUTH2 with the access token
// password then holds where the server names a sign-in profile, else PLAIN
// where it offers it, which net/smtp speaks, and LOGIN otherwise - Exchange
// Online offers nothing else beside XOAUTH2.
func signIn(client *smtp.Client, server model.OutgoingMail, password string) smtp.Auth {
	if server.OAuthProfileID != nil {
		return &xoauth2Auth{username: server.Username, token: password, host: server.Host}
	}

	_, offered := client.Extension("AUTH")
	if slices.Contains(strings.Fields(strings.ToUpper(offered)), "PLAIN") {
		return smtp.PlainAuth("", server.Username, password, server.Host)
	}

	return &loginAuth{username: server.Username, password: password, host: server.Host}
}

// loginAuth signs in with SASL LOGIN: the name, then the password, each asked
// for in turn. Like net/smtp's PLAIN it says neither over a connection that is
// not encrypted, unless the server is this machine.
type loginAuth struct {
	username, password, host string
	asked                    int
}

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !model.Loopback(server.Name) {
		return "", nil, errors.New("unencrypted connection")
	}

	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}

	a.asked = 0

	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}

	a.asked++

	switch a.asked {
	case 1:
		return []byte(a.username), nil
	case 2:
		return []byte(a.password), nil
	default:
		return nil, errors.New("the server asked for more than a name and a password")
	}
}

// Temporary reports whether sending failed in a way trying again later can
// mend: at a server that did not answer or could not be signed in to as it is
// set up, which turns every message away alike until somebody puts it right, or
// with a reply of the 4xx class, which RFC 5321 keeps for a failure that may pass.
func Temporary(err error) bool {
	if refusal, ok := apperror.Detail(err); ok &&
		slices.Contains([]string{"mailUnreachable", "mailTLSFailed", "mailSignInRefused"}, refusal.Code) {
		return true
	}

	var reply *textproto.Error

	return errors.As(err, &reply) && reply.Code >= 400 && reply.Code < 500
}

func unreachableServer(server model.OutgoingMail, err error) error {
	address := net.JoinHostPort(server.Host, strconv.Itoa(server.Port))

	return because(apperror.Invalidf("the mail server at %s did not answer: %v", address, err).
		WithCode("mailUnreachable", address), err)
}

func senderRefused(address string, err error) error {
	return because(apperror.Invalidf("the mail server refused to send from %s: %v", address, err).
		WithCode("mailSenderRefused", address), err)
}

func recipientRefused(address string, err error) error {
	return because(apperror.Invalidf("the mail server refused to send to %s: %v", address, err).
		WithCode("mailRecipientRefused", address), err)
}

func messageRefused(err error) error {
	return because(apperror.Invalidf("the mail server refused the message: %v", err).
		WithCode("mailMessageRefused"), err)
}

// because keeps what a refusal was refused for underneath it, a server's reply in the
// server's own words. Temporary reads the reply's code there.
func because(refusal *apperror.Error, cause error) *apperror.Error {
	refusal.Err = cause

	var said *textproto.Error
	if errors.As(cause, &said) {
		refusal.Err = reply{said}
	}

	return refusal
}

// reply is what a mail server answered, as somebody reads it: on one line. The standard
// library quotes it, with the breaks of an answer of several lines written out as \n.
type reply struct{ said *textproto.Error }

func (r reply) Error() string {
	return fmt.Sprintf("%d %s", r.said.Code, strings.Join(strings.Fields(r.said.Msg), " "))
}

func (r reply) Unwrap() error { return r.said }
