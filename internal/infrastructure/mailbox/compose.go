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
// a conversation together in the customer's mail - and its text as plain text
// in UTF-8. Its blind copies are no part of it: the envelope carries them.
//
// automatic marks a message no person wrote, a receipt or a notification, as
// RFC 3834 has it, so that whoever receives it answers nothing automatically -
// the mark Parse reads to leave such a message unanswered here.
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
		header.Set("Auto-Submitted", "auto-generated")
	}

	header.SetContentType("text/plain", map[string]string{"charset": "utf-8"})

	var message bytes.Buffer

	body, err := mail.CreateSingleInlineWriter(&message, header)
	if err != nil {
		return nil, fmt.Errorf("the message cannot be written: %w", err)
	}

	if _, err := io.WriteString(body, article.Body); err != nil {
		return nil, fmt.Errorf("the message's text cannot be written: %w", err)
	}

	if err := body.Close(); err != nil {
		return nil, fmt.Errorf("the message cannot be finished: %w", err)
	}

	return message.Bytes(), nil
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
