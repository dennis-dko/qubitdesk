package mailbox

import (
	"net/textproto"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Parse takes a message apart: who wrote it to whom, its ids, what it says - in
// words, and as its sender formatted it where they sent it as a page - and its
// files, within the bounds model sets on what one message may bring in. What is
// larger is cut, and Cut says what.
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

	said := taken.read(whole, 0)()

	// Some programs give every text a name, the message itself included.
	for _, tell := range taken.named {
		if said.words != "" {
			break
		}

		said = tell()
	}

	message.Body, message.BodyHTML = said.words, said.markup()
	message.Files, message.Cut = taken.files, taken.lost

	if said.cut {
		message.Cut = slices.Insert(message.Cut, 0, "text")
	}

	return message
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
