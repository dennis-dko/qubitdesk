package mailbox

import (
	"net/textproto"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Parse takes a message apart: who wrote it to whom, its ids, what it says -
// the plain part where there is one, the HTML part read as text where not - and
// its files, within the bounds model sets on what one message may bring in. What
// is larger is cut, and Cut says what.
//
// There is no message it cannot read, because what arrives is written by every
// program there is. A message refused for a quote its sender's program forgot
// waits in the mailbox until somebody goes and looks, and one read with a part
// missing is worse, because nobody learns that there was more. So what breaks
// the rules a message is written by is read the way it is meant, as mail
// programs do, and what cannot be made out is kept as it came.
func Parse(raw []byte) *model.InboundMail {
	whole := partOf(raw, maxHeader)
	header := whole.header

	message := &model.InboundMail{
		To:         addresses(strings.Join(header.Values("To"), ",")),
		Cc:         addresses(strings.Join(header.Values("Cc"), ",")),
		Subject:    words(header.Get("Subject")),
		References: ids(strings.Join(header.Values("References"), " ")),
		Automatic:  fromAProgram(header),
		Header:     map[string][]string{},
	}

	if from := addresses(strings.Join(header.Values("From"), ",")); len(from) > 0 {
		message.From = from[0]
	}

	if own := ids(header.Get("Message-ID")); len(own) > 0 {
		message.MessageID = own[0]
	}

	if answered := ids(header.Get("In-Reply-To")); len(answered) > 0 {
		message.InReplyTo = answered[0]
	}

	for name, values := range header {
		for _, value := range values {
			message.Header[name] = append(message.Header[name], words(value))
		}
	}

	var taken unpacking

	said := taken.read(whole, 0)
	if said.words == "" {
		// Some programs give every text a name, the message itself included.
		said = taken.named
	}

	message.Body, message.Files, message.Cut = said.words, taken.files, taken.lost

	if said.cut {
		message.Cut = slices.Insert(message.Cut, 0, "text")
	}

	return message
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
func fromAProgram(header textproto.MIMEHeader) bool {
	if auto := strings.TrimSpace(header.Get("Auto-Submitted")); auto != "" && !strings.EqualFold(auto, "no") {
		return true
	}

	switch strings.ToLower(strings.TrimSpace(header.Get("Precedence"))) {
	case "bulk", "junk", "list":
		return true
	}

	if len(header.Values("List-Id")) > 0 || strings.TrimSpace(header.Get("Return-Path")) == "<>" {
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
