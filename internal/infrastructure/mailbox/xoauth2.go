package mailbox

import (
	"errors"
	"net/smtp"

	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// signInTo signs in to a mailbox: with its password, or - where it names a
// sign-in profile - with the access token that profile got, through XOAUTH2,
// secret being the one or the other.
func signInTo(client *imapclient.Client, account model.MailAccount, secret string) error {
	if account.OAuthProfileID != nil {
		return client.Authenticate(&xoauth2Client{username: account.Username, token: secret})
	}

	return client.Login(account.Username, secret).Wait()
}

// xoauth2Response is what XOAUTH2 says to sign in: the user and the access
// token, in the form Google and Microsoft both read - neither speaks the
// standard OAUTHBEARER for mail the way it speaks this.
func xoauth2Response(username, token string) []byte {
	return []byte("user=" + username + "\x01auth=Bearer " + token + "\x01\x01")
}

// xoauth2Client signs in to IMAP with an access token. go-sasl brings
// OAUTHBEARER alone, so XOAUTH2 is written here.
type xoauth2Client struct {
	username, token string
}

var _ sasl.Client = (*xoauth2Client)(nil)

func (c *xoauth2Client) Start() (string, []byte, error) {
	return "XOAUTH2", xoauth2Response(c.username, c.token), nil
}

// Next answers the challenge a server sends instead of success - an error in
// JSON - with nothing, which is what makes it end the exchange with the error.
func (c *xoauth2Client) Next([]byte) ([]byte, error) { return []byte{}, nil }

// xoauth2Auth signs in to SMTP with an access token. Like net/smtp's PLAIN it
// says nothing over a connection that is not encrypted, unless the server is
// this machine.
type xoauth2Auth struct {
	username, token, host string
}

var _ smtp.Auth = (*xoauth2Auth)(nil)

func (a *xoauth2Auth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS && !model.Loopback(server.Name) {
		return "", nil, errors.New("unencrypted connection")
	}

	if server.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}

	return "XOAUTH2", xoauth2Response(a.username, a.token), nil
}

// Next answers an error the server sends as a challenge with nothing, as
// xoauth2Client's does.
func (a *xoauth2Auth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return []byte{}, nil
	}

	return nil, nil
}
