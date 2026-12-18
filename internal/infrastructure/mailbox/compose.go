package mailbox

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"

	"github.com/emersion/go-message/mail"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Compose puts an article written to go out by mail together as a message:
// from and to the addresses it names, under its subject, with its own id and
// the one it answers - as In-Reply-To and References both, which is what keeps
// a conversation together in the customer's mail - its text as plain text in
// UTF-8, and its files, where it has any, each a part of its own under its name
// and type. Its blind copies are no part of it: the envelope carries them.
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

	if len(article.Files) == 0 {
		header.SetContentType("text/plain", map[string]string{"charset": "utf-8"})

		body, err := mail.CreateSingleInlineWriter(&message, header)
		if err != nil {
			return nil, fmt.Errorf("the message cannot be written: %w", err)
		}

		if err := writePart(body, []byte(article.Body)); err != nil {
			return nil, err
		}

		return message.Bytes(), nil
	}

	parts, err := mail.CreateWriter(&message, header)
	if err != nil {
		return nil, fmt.Errorf("the message cannot be written: %w", err)
	}

	var text mail.InlineHeader
	text.SetContentType("text/plain", map[string]string{"charset": "utf-8"})

	body, err := parts.CreateSingleInline(text)
	if err != nil {
		return nil, fmt.Errorf("the message's text cannot be written: %w", err)
	}

	if err := writePart(body, []byte(article.Body)); err != nil {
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

// ComposeNotification puts a notification together as a message no person
// wrote: from the address given to the agent's, under its subject, its text as
// plain text and again as a page of HTML, in which nothing it says is markup -
// a ticket's title is somebody's words, and a mail program runs what a page
// says. Its id is made for the sender's domain rather than for the machine,
// whose name is nobody's business outside it.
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

	var message bytes.Buffer

	parts, err := mail.CreateInlineWriter(&message, header)
	if err != nil {
		return nil, fmt.Errorf("the message cannot be written: %w", err)
	}

	page := "<!DOCTYPE html>\n<html><body>\n<p><strong>" + html.EscapeString(notified.Notification.Subject) +
		"</strong></p>\n<p>" + strings.ReplaceAll(html.EscapeString(notified.Notification.Body), "\n", "<br>\n") +
		"</p>\n</body></html>\n"

	for _, part := range []struct{ kind, content string }{
		{"text/plain", notified.Notification.Body}, {"text/html", page},
	} {
		var inline mail.InlineHeader
		inline.SetContentType(part.kind, map[string]string{"charset": "utf-8"})

		body, err := parts.CreatePart(inline)
		if err != nil {
			return nil, fmt.Errorf("the message's %s cannot be written: %w", part.kind, err)
		}

		if err := writePart(body, []byte(part.content)); err != nil {
			return nil, err
		}
	}

	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("the message cannot be finished: %w", err)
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
