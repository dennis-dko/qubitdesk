package mailbox

import (
	"bytes"
	"fmt"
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
