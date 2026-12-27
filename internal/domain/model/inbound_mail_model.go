package model

import (
	"net/mail"
	"strings"
	"unicode"
)

// InboundMail is a message as it arrived through a mailbox, taken apart: who
// wrote it to whom, what it answered, what it said and the files it carried.
//
// Message ids are kept bare, without their angle brackets, here and in every
// article, so that an id written here and one that arrived compare alike, and
// none is longer than MaxMessageIDLength.
type InboundMail struct {
	From       MailAddress
	To         []MailAddress
	Cc         []MailAddress
	Subject    string
	MessageID  string
	InReplyTo  string
	References []string
	Files      []InboundFile

	// Body is what the message says, and BodyHTML the same as its sender
	// formatted it, in the markup richtext writes: empty where they formatted
	// nothing, and where what they wrote had to be cut.
	Body     string
	BodyHTML string

	// Header is every field of the message's header, decoded, by its canonical
	// name, for a mail filter to test any of them - the spam mark a scanner
	// added, the list a message came through.
	Header map[string][]string

	// Automatic says the message is never to be answered automatically: a
	// program sent it - an absence reply, a bounce, a mailing list - or its
	// sender asked for no automatic answer, or two help desks answer each other.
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

// String writes an address as a header reads to somebody: the name in its own
// letters, quoted only where RFC 5322 has to quote it, so that it is shown as
// it was written and parses back as the same address an answer will go to.
// net/mail's own String encodes every name that is not ASCII in RFC 2047's
// words, which put "=?utf-8?q?J=C3=B6rg_M=C3=BCller?=" on screen for Jörg
// Müller, and quotes every other one.
//
// A name is one line, as a header's unfolding makes it, so a line break an
// encoded word carried is written as a space. No address is nothing, where
// net/mail writes "@".
func (a MailAddress) String() string {
	if a.Address == "" {
		return ""
	}

	angle := (&mail.Address{Address: a.Address}).String()
	if a.Name == "" {
		return strings.TrimSuffix(strings.TrimPrefix(angle, "<"), ">")
	}

	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, a.Name)

	if strings.ContainsAny(name, `()<>[]:;@\,."`) {
		name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
	}

	return name + " " + angle
}

// AddressList writes addresses the way a header does.
func AddressList(addresses []MailAddress) string {
	written := make([]string, 0, len(addresses))
	for _, address := range addresses {
		written = append(written, address.String())
	}

	return strings.Join(written, ", ")
}

// InboundFile is a file a message carried. ContentID is what the message calls it by,
// where it is a picture that could stand in its text.
type InboundFile struct {
	Name        string
	ContentType string
	ContentID   string
	Content     []byte
}

// What one message may bring in. Chosen rather than derived: MaxMailBytes is
// the size most mail servers refuse past, MaxMailText a text far longer than
// anybody writes by hand - what is longer is a pasted log, cut with a word that
// says so - and MaxMailFiles more files than anybody attaches by hand.
// MaxMessageIDLength is what articles.message_id and in_reply_to hold.
const (
	MaxMailBytes       = 25 << 20
	MaxMailText        = 1 << 20
	MaxMailFiles       = 50
	MaxMessageIDLength = 255
)
