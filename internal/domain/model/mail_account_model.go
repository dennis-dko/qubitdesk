package model

import (
	"net"
	"strings"
	"time"
)

// MailAccount is a mailbox tickets arrive through: where it is, how it is
// signed in to, which of its folders is read, and the queue what arrives in it
// goes to.
//
// Password is stored sealed where the installation has a key, and is never
// handed out: whoever sets a mailbox up types it, and nobody reads it back.
type MailAccount struct {
	ID          uint
	Name        string
	Host        string
	Port        int
	Username    string
	Password    string
	Security    MailSecurity
	Folder      string
	QueueID     uint
	Active      bool
	LastFetchAt *time.Time
	LastError   string

	// Comment is a note for whoever keeps the mailboxes.
	Comment string

	// OAuthProfileID names the sign-in profile the mailbox is signed in to
	// through instead of its password - XOAUTH2 with the access token the
	// profile gets - for a provider that takes no password.
	OAuthProfileID *uint
}

// MailSecurity is how a mailbox is reached: over TLS from the first byte, over
// a connection upgraded to TLS, or in the clear.
type MailSecurity string

// The ways a mailbox is reached. In the clear only on the loopback address,
// where nothing passes a network - a relay on the same machine - because
// anywhere else the password crosses it readable by whoever is on the way.
const (
	MailSecurityTLS      MailSecurity = "tls"
	MailSecurityStartTLS MailSecurity = "starttls"
	MailSecurityNone     MailSecurity = "none"
)

// MaxMailField bounds a mailbox's name, host, user and folder, as their columns
// do; MaxMailPassword bounds the password before it is sealed, so that the
// sealed form fits its column.
const (
	MaxMailField    = 255
	MaxMailPassword = 500
)

// Loopback says whether a host is this machine: an address of the loopback
// range, or the name every system gives it.
func Loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(strings.Trim(host, "[]"))

	return ip != nil && ip.IsLoopback()
}
