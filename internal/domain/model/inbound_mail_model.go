package model

import (
	"net/mail"
	"strings"
)

// InboundMail is a message as it arrived through a mailbox, taken apart: who
// wrote it to whom, what it answered, what it said and the files it carried.
//
// Message ids are kept bare, without their angle brackets, here and in every
// article, so that an id written here and one that arrived compare alike.
type InboundMail struct {
	From       MailAddress
	To         []MailAddress
	Cc         []MailAddress
	Subject    string
	MessageID  string
	InReplyTo  string
	References []string
	Body       string
	Files      []InboundFile

	// Automatic says a program sent the message rather than a person - RFC
	// 3834's Auto-Submitted, as an absence reply or a bounce carries it - which
	// is never answered automatically, or two help desks answer each other.
	Automatic bool

	// Cut names what was left out for being larger than an article keeps: the
	// end of a text, a file.
	Cut []string
}

// MailAddress is one address of a message's header, with the name beside it.
type MailAddress struct {
	Name    string
	Address string
}

// String writes an address the way a header does.
func (a MailAddress) String() string {
	if a.Name == "" {
		return a.Address
	}

	return (&mail.Address{Name: a.Name, Address: a.Address}).String()
}

// AddressList writes addresses the way a header does.
func AddressList(addresses []MailAddress) string {
	written := make([]string, 0, len(addresses))
	for _, address := range addresses {
		written = append(written, address.String())
	}

	return strings.Join(written, ", ")
}

// InboundFile is a file a message carried.
type InboundFile struct {
	Name        string
	ContentType string
	Content     []byte
}

// What one message may bring in. Chosen rather than derived: MaxMailBytes is
// the size most mail servers refuse past, MaxMailText a text far longer than
// anybody writes by hand - what is longer is a pasted log, cut with a word that
// says so - and MaxMailFiles more files than anybody attaches by hand.
const (
	MaxMailBytes = 25 << 20
	MaxMailText  = 1 << 20
	MaxMailFiles = 50
)
