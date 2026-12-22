package mailbox

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/emersion/go-message/mail"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// Compose puts an article written to go out by mail together as a message:
// from and to the addresses it names, under its subject, with its own id and
// the one it answers - as In-Reply-To and References both, which is what keeps
// a conversation together in the customer's mail - its text as plain text and,
// where somebody formatted it, as a page as well, and its files, where it has
// any, each a part of its own under its name and type. Its blind copies are no
// part of it: the envelope carries them.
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

	var message bytes.Buffer

	text := writingsOf(article.Body, article.BodyHTML)

	if len(article.Files) == 0 {
		if err := text.alone(&message, header); err != nil {
			return nil, err
		}

		return message.Bytes(), nil
	}

	parts, err := mail.CreateWriter(&message, header)
	if err != nil {
		return nil, fmt.Errorf("the message cannot be written: %w", err)
	}

	if err := text.beside(parts); err != nil {
		return nil, err
	}

	for _, file := range article.Files {
		var attached mail.AttachmentHeader
		attached.SetContentType(file.ContentType, nil)
		attached.SetFilename(file.Filename)

		part, err := parts.CreateAttachment(attached)
		if err != nil {
			return nil, fmt.Errorf("the file %q cannot be written: %w", file.Filename, err)
		}

		if err := writePart(part, file.Content); err != nil {
			return nil, err
		}
	}

	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("the message cannot be finished: %w", err)
	}

	return message.Bytes(), nil
}

// writing is a text as one media type has it, in UTF-8.
type writing struct{ kind, content string }

// header is what a writing says about itself where it is a part of a message.
func (w writing) header() mail.InlineHeader {
	var header mail.InlineHeader
	header.SetContentType(w.kind, map[string]string{"charset": "utf-8"})

	return header
}

// writings are one text in every type it goes out in, the one that shows most of
// it last, where RFC 2046 has a mail program look first.
type writings []writing

// writingsOf are the writings of a text: its words and, where somebody formatted
// it, the page it is.
func writingsOf(words, markup string) writings {
	text := writings{{"text/plain", words}}
	if markup != "" {
		text = append(text, writing{"text/html", richtext.Parse(markup).Mail()})
	}

	return text
}

// alone writes the text as all there is to a message.
func (w writings) alone(message io.Writer, header mail.Header) error {
	if len(w) == 1 {
		header.SetContentType(w[0].kind, map[string]string{"charset": "utf-8"})

		body, err := mail.CreateSingleInlineWriter(message, header)
		if err != nil {
			return fmt.Errorf("the message cannot be written: %w", err)
		}

		return writePart(body, []byte(w[0].content))
	}

	parts, err := mail.CreateInlineWriter(message, header)
	if err != nil {
		return fmt.Errorf("the message cannot be written: %w", err)
	}

	return w.into(parts)
}

// beside writes the text as the first part of a message that holds others.
func (w writings) beside(parts *mail.Writer) error {
	if len(w) == 1 {
		body, err := parts.CreateSingleInline(w[0].header())
		if err != nil {
			return fmt.Errorf("the message's text cannot be written: %w", err)
		}

		return writePart(body, []byte(w[0].content))
	}

	inner, err := parts.CreateInline()
	if err != nil {
		return fmt.Errorf("the message's text cannot be written: %w", err)
	}

	return w.into(inner)
}

// into writes each writing as a part, and finishes what holds them.
func (w writings) into(parts *mail.InlineWriter) error {
	for _, each := range w {
		body, err := parts.CreatePart(each.header())
		if err != nil {
			return fmt.Errorf("the message's %s cannot be written: %w", each.kind, err)
		}

		if err := writePart(body, []byte(each.content)); err != nil {
			return err
		}
	}

	if err := parts.Close(); err != nil {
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

	var message bytes.Buffer

	text := writings{
		{"text/plain", notified.Notification.Body}, {"text/html", richtext.Join(heading, said).Mail()},
	}
	if err := text.alone(&message, header); err != nil {
		return nil, err
	}

	return message.Bytes(), nil
}

// writePart writes what a part of the message holds and finishes the part.
func writePart(part io.WriteCloser, content []byte) error {
	if _, err := part.Write(content); err != nil {
		return fmt.Errorf("the message cannot be written: %w", err)
	}

	if err := part.Close(); err != nil {
		return fmt.Errorf("the message cannot be finished: %w", err)
	}

	return nil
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
