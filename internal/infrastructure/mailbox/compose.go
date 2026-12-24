package mailbox

import (
	"bytes"
	"fmt"
	"html"
	"strings"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// Compose puts an article written to go out by mail together as a message:
// from and to the addresses it names, under its subject, with its own id and
// the one it answers - as In-Reply-To and References both, which is what keeps
// a conversation together in the customer's mail - its text as plain text and,
// where somebody formatted it, as a page as well with the pictures standing in it,
// and its files, where it has any, each a part of its own under its name and type.
// Its blind copies are no part of it: the envelope carries them.
//
// automatic marks a message no person wrote, a receipt or a notification, as
// RFC 3834 has it, so that whoever receives it answers nothing automatically -
// the mark Parse reads to leave such a message unanswered here: auto-replied
// where it answers a message, auto-generated where it answers none.
func Compose(article *model.Article, automatic bool) ([]byte, error) {
	var header mail.Header

	from, err := mail.ParseAddress(article.From)
	if err != nil {
		return nil, fmt.Errorf("the address the message goes out from cannot be read: %w", err)
	}

	header.SetAddressList("From", []*mail.Address{from})

	for _, field := range []struct{ key, list string }{{"To", article.To}, {"Cc", article.Cc}} {
		if strings.TrimSpace(field.list) == "" {
			continue
		}

		list, err := mail.ParseAddressList(field.list)
		if err != nil {
			return nil, fmt.Errorf("the message's %s cannot be read: %w", field.key, err)
		}

		header.SetAddressList(field.key, list)
	}

	header.SetSubject(article.Subject)
	header.SetDate(article.CreatedAt)
	header.SetMessageID(article.MessageID)

	if article.InReplyTo != "" {
		header.SetMsgIDList("In-Reply-To", []string{article.InReplyTo})
		header.SetMsgIDList("References", []string{article.InReplyTo})
	}

	if automatic {
		kind := "auto-generated"
		if article.InReplyTo != "" {
			kind = "auto-replied"
		}

		header.Set("Auto-Submitted", kind)
	}

	var pictures, beside []piece

	for _, file := range article.Files {
		// A text that goes out in words alone has no place to show a picture in.
		if file.ContentID != "" && article.BodyHTML != "" {
			pictures = append(pictures, shown(file))
		} else {
			beside = append(beside, attached(file))
		}
	}

	whole := append([]piece{textOf(article.Body, article.BodyHTML, pictures...)}, beside...)

	return written(header, several("mixed", whole...))
}

// piece is one part of a message: what it says about itself, and what it holds - its
// content, or the parts it is put together from.
type piece struct {
	header  message.Header
	content []byte
	pieces  []piece
}

// worded is a text to be shown where it stands, as the media type given, in UTF-8.
func worded(kind, text string) piece {
	var header message.Header

	header.SetContentType(kind, map[string]string{"charset": "utf-8"})
	header.Set("Content-Disposition", "inline")
	header.Set("Content-Transfer-Encoding", "quoted-printable")

	return piece{header: header, content: []byte(text)}
}

// attached is a file beside the text, under its name and type.
func attached(file *model.Attachment) piece {
	return fileAs("attachment", file)
}

// shown is a picture standing in the page it goes out with, which calls it by its id.
func shown(file *model.Attachment) piece {
	picture := fileAs("inline", file)
	picture.header.Set("Content-Id", "<"+file.ContentID+">")

	return picture
}

func fileAs(disposition string, file *model.Attachment) piece {
	var header message.Header

	header.SetContentType(file.ContentType, nil)
	header.SetContentDisposition(disposition, map[string]string{"filename": file.Filename})
	header.Set("Content-Transfer-Encoding", "base64")

	return piece{header: header, content: file.Content}
}

// related is the kind of multipart a page and the pictures it shows are, which has to
// say the type of the one the others belong to (RFC 2387).
const related = `related; type="text/html"`

// several is what the pieces given are together, in the way the kind of multipart
// has them belong to each other; one alone needs nothing around it.
func several(kind string, pieces ...piece) piece {
	if len(pieces) == 1 {
		return pieces[0]
	}

	var header message.Header

	header.Set("Content-Type", "multipart/"+kind)

	return piece{header: header, pieces: pieces}
}

// textOf is a text in every type it goes out in: its words and, where somebody
// formatted it, the page it is with the pictures it shows - the one that shows most of
// it last, where RFC 2046 has a mail program look first.
func textOf(words, markup string, pictures ...piece) piece {
	said := worded("text/plain", words)
	if markup == "" {
		return said
	}

	page := append([]piece{worded("text/html", richtext.Parse(markup).Mail())}, pictures...)

	return several("alternative", said, several(related, page...))
}

// written is a message as it goes out: under the header given, holding the piece.
func written(header mail.Header, whole piece) ([]byte, error) {
	for _, field := range []string{"Content-Type", "Content-Transfer-Encoding"} {
		if said := whole.header.Get(field); said != "" {
			header.Set(field, said)
		}
	}

	var out bytes.Buffer

	writer, err := message.CreateWriter(&out, header.Header)
	if err != nil {
		return nil, fmt.Errorf("the message cannot be written: %w", err)
	}

	if err := whole.into(writer); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}

// into writes what a piece holds, and finishes it.
func (p piece) into(writer *message.Writer) error {
	for _, inner := range p.pieces {
		part, err := writer.CreatePart(inner.header)
		if err != nil {
			return fmt.Errorf("a part of the message cannot be written: %w", err)
		}

		if err := inner.into(part); err != nil {
			return err
		}
	}

	if len(p.content) > 0 {
		if _, err := writer.Write(p.content); err != nil {
			return fmt.Errorf("the message cannot be written: %w", err)
		}
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("the message cannot be finished: %w", err)
	}

	return nil
}

// ComposeNotification puts a notification together as a message no person
// wrote: from the address given to the agent's, under its subject, its text as
// plain text and again as a page of HTML headed by the subject, formatted as the
// notification is, in which nothing else it says is markup - a ticket's title is
// somebody's words, and a mail program runs what a page says. Its id is made for
// the sender's domain rather than for the machine, whose name is nobody's
// business outside it.
func ComposeNotification(notified model.NotificationMail, from string) ([]byte, error) {
	var header mail.Header

	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("the address the message goes out from cannot be read: %w", err)
	}

	to, err := mail.ParseAddress(notified.To)
	if err != nil {
		return nil, fmt.Errorf("the address the message goes to cannot be read: %w", err)
	}

	header.SetAddressList("From", []*mail.Address{sender})
	header.SetAddressList("To", []*mail.Address{to})
	header.SetSubject(notified.Notification.Subject)
	header.SetDate(notified.Notification.CreatedAt)
	header.Set("Auto-Submitted", "auto-generated")

	_, domain, _ := strings.Cut(sender.Address, "@")
	if err := header.GenerateMessageIDWithHostname(domain); err != nil {
		return nil, fmt.Errorf("the message cannot be given an id: %w", err)
	}

	heading := richtext.Parse("<p><strong>" + html.EscapeString(notified.Notification.Subject) + "</strong></p>")

	said := richtext.FromText(notified.Notification.Body)
	if notified.Notification.BodyHTML != "" {
		said = richtext.Parse(notified.Notification.BodyHTML)
	}

	return written(header, several("alternative",
		worded("text/plain", notified.Notification.Body), worded("text/html", richtext.Join(heading, said).Mail())))
}

// Recipients are the addresses an article written to go out by mail is handed
// to the server for: whom it is to, whom it is copied to, and its blind copies.
func Recipients(article *model.Article) ([]string, error) {
	lists := []string{article.To, article.Cc}
	if article.Sending != nil {
		lists = append(lists, article.Sending.Bcc)
	}

	recipients := make([]string, 0)

	for _, list := range lists {
		if strings.TrimSpace(list) == "" {
			continue
		}

		addresses, err := mail.ParseAddressList(list)
		if err != nil {
			return nil, fmt.Errorf("the addresses %q cannot be read: %w", list, err)
		}

		for _, address := range addresses {
			recipients = append(recipients, address.Address)
		}
	}

	return recipients, nil
}
