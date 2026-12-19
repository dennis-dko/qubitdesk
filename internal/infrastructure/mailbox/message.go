package mailbox

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/textproto"
	"strings"

	_ "github.com/emersion/go-message/charset" // the charsets mail is written in, from x/text
	"github.com/emersion/go-message/mail"
	"golang.org/x/net/html"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Parse takes a message apart: its addresses, its ids, the text - the plain
// part where there is one, the HTML part read as text where not - and its
// files, within the bounds model sets on what one message may bring in. What
// is larger is cut, and Cut says what.
func Parse(raw []byte) (*model.InboundMail, error) {
	reader, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("the message cannot be read: %w", err)
	}
	defer func() { _ = reader.Close() }()

	header := reader.Header
	message := &model.InboundMail{}

	if from, err := header.AddressList("From"); err == nil && len(from) > 0 {
		message.From = model.MailAddress{Name: from[0].Name, Address: from[0].Address}
	}

	message.To = addresses(header, "To")
	message.Cc = addresses(header, "Cc")
	message.Subject, _ = header.Subject()
	message.MessageID, _ = header.MessageID()

	if replied, err := header.MsgIDList("In-Reply-To"); err == nil && len(replied) > 0 {
		message.InReplyTo = replied[0]
	}

	message.References, _ = header.MsgIDList("References")

	message.Automatic = fromAProgram(header)
	message.Header = headerFields(header)

	var plain, rich string

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("a part of the message cannot be read: %w", err)
		}

		switch partHeader := part.Header.(type) {
		case *mail.InlineHeader:
			kind, _, _ := partHeader.ContentType()

			switch {
			case kind == "text/plain" && plain == "":
				plain = readText(part.Body, message)
			case kind == "text/html" && rich == "":
				rich = readText(part.Body, message)
			case !strings.HasPrefix(kind, "text/") && !strings.HasPrefix(kind, "multipart/"):
				keepFile(message, part.Body, inlineName(partHeader), kind)
			}
		case *mail.AttachmentHeader:
			name, _ := partHeader.Filename()
			kind, _, _ := partHeader.ContentType()
			keepFile(message, part.Body, name, kind)
		}
	}

	message.Body = plain
	if strings.TrimSpace(message.Body) == "" && rich != "" {
		message.Body = htmlText(rich)
	}

	message.Body = strings.TrimSpace(message.Body)

	return message, nil
}

// headerFields is every field of a header by its canonical name, decoded to
// text - a field in a charset nobody knows kept as it arrived - for a mail
// filter to test.
func headerFields(header mail.Header) map[string][]string {
	fields := map[string][]string{}

	for each := header.Fields(); each.Next(); {
		text, err := each.Text()
		if err != nil {
			text = each.Value()
		}

		key := textproto.CanonicalMIMEHeaderKey(each.Key())
		fields[key] = append(fields[key], text)
	}

	return fields
}

// addresses reads a header's list of addresses, none where it cannot be read.
func addresses(header mail.Header, key string) []model.MailAddress {
	list, err := header.AddressList(key)
	if err != nil {
		return nil
	}

	read := make([]model.MailAddress, 0, len(list))
	for _, address := range list {
		read = append(read, model.MailAddress{Name: address.Name, Address: address.Address})
	}

	return read
}

// readText reads a text part up to the length an article keeps, cutting the
// rest with a word that says so.
func readText(body io.Reader, message *model.InboundMail) string {
	text, err := io.ReadAll(io.LimitReader(body, model.MaxMailText+1))
	if err != nil {
		return string(text)
	}

	if len(text) > model.MaxMailText {
		message.Cut = append(message.Cut, "text")

		return string(text[:model.MaxMailText]) + "\n[…]"
	}

	return string(text)
}

// keepFile keeps a file the message carried, unless it is larger than a file
// may be or one more than a message may bring.
func keepFile(message *model.InboundMail, body io.Reader, name, kind string) {
	if name == "" {
		name = "attachment"
	}

	content, err := io.ReadAll(io.LimitReader(body, model.MaxAttachmentBytes+1))

	switch {
	case err != nil, len(content) > model.MaxAttachmentBytes, len(message.Files) >= model.MaxMailFiles:
		message.Cut = append(message.Cut, name)
	default:
		message.Files = append(message.Files, model.InboundFile{Name: name, ContentType: kind, Content: content})
	}
}

// inlineName is the name an inline part gives itself, where it gives one.
func inlineName(header *mail.InlineHeader) string {
	if _, parameters, err := header.ContentDisposition(); err == nil && parameters["filename"] != "" {
		return parameters["filename"]
	}

	if _, parameters, err := mime.ParseMediaType(header.Get("Content-Type")); err == nil {
		return parameters["name"]
	}

	return ""
}

// htmlText reads the text of an HTML part: what a browser would show, a block
// a line of its own, the scripts and styles left out.
func htmlText(document string) string {
	tokens := html.NewTokenizer(strings.NewReader(document))

	var (
		text    strings.Builder
		skipped int
	)

	for {
		switch tokens.Next() {
		case html.ErrorToken:
			// Each line's spaces as one, the empty lines between blocks left out.
			var lines []string

			for _, line := range strings.Split(text.String(), "\n") {
				if line = strings.Join(strings.Fields(line), " "); line != "" {
					lines = append(lines, line)
				}
			}

			return strings.Join(lines, "\n")
		case html.TextToken:
			if skipped == 0 {
				text.Write(tokens.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()

			switch string(name) {
			case "script", "style":
				skipped++
			case "br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4", "h5", "h6":
				text.WriteString("\n")
			}
		case html.EndTagToken:
			if name, _ := tokens.TagName(); string(name) == "script" || string(name) == "style" {
				skipped = max(0, skipped-1)
			}
		}
	}
}

// fromAProgram says a message is not to be answered automatically, by the marks
// the programs that send such mail leave - RFC 3834's Auto-Submitted, a mailing
// list's List-Id, the Precedence bulk mail and old auto-responders set, and the
// empty Return-Path a bounce comes from - and by Exchange's request that its
// message be answered by nothing automatic. Two help desks answering each other
// is what is kept from happening.
func fromAProgram(header mail.Header) bool {
	if auto := strings.TrimSpace(header.Get("Auto-Submitted")); auto != "" && !strings.EqualFold(auto, "no") {
		return true
	}

	switch strings.ToLower(strings.TrimSpace(header.Get("Precedence"))) {
	case "bulk", "junk", "list":
		return true
	}

	if header.Has("List-Id") || strings.TrimSpace(header.Get("Return-Path")) == "<>" {
		return true
	}

	for suppress := range strings.SplitSeq(header.Get("X-Auto-Response-Suppress"), ",") {
		switch strings.ToLower(strings.TrimSpace(suppress)) {
		case "all", "oof", "autoreply":
			return true
		}
	}

	return false
}
