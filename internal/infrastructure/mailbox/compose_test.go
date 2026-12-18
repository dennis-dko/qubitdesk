package mailbox_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// An answer put together for the mail reads back as it was written: from and to
// the addresses it names, its words in German intact, its id and the one it
// answers kept as the customer's mail threads them - and its blind copy in no
// header, only among those the server is handed it for.
func TestAnAnswerIsPutTogetherAsItWasWritten(t *testing.T) {
	article := &model.Article{
		From: "Service Desk <desk@example.com>", To: "Carl Car <carl@example.com>", Cc: "anna@example.com",
		Subject: "Ihr Drucker läuft wieder", Body: "Grüße aus dem Service Desk.\nIhr Team",
		MessageID: "4711.20261218@example.com", InReplyTo: "m1@example.com",
		CreatedAt: time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC),
		Sending:   &model.ArticleSending{Bcc: "boss@example.com"},
	}

	raw, err := mailbox.Compose(article, false)
	if err != nil {
		t.Fatalf("put together: %v", err)
	}

	if strings.Contains(string(raw), "boss@example.com") {
		t.Errorf("the blind copy stands in the message:\n%s", raw)
	}

	read, err := mailbox.Parse(raw)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if read.From.Address != "desk@example.com" || read.From.Name != "Service Desk" {
		t.Errorf("from %+v, want the service desk's address and name", read.From)
	}

	if len(read.To) != 1 || read.To[0].Address != "carl@example.com" || len(read.Cc) != 1 ||
		read.Cc[0].Address != "anna@example.com" {
		t.Errorf("to %+v and cc %+v, want Carl and Anna", read.To, read.Cc)
	}

	// The wire ends a line with CRLF, and a message read keeps the lines it came with.
	if read.Subject != article.Subject || strings.ReplaceAll(read.Body, "\r\n", "\n") != article.Body {
		t.Errorf("subject %q and text %q, want them as written", read.Subject, read.Body)
	}

	if read.MessageID != article.MessageID || read.InReplyTo != "m1@example.com" ||
		!slices.Equal(read.References, []string{"m1@example.com"}) {
		t.Errorf("id %q, answering %q, references %v; want its own and the customer's message",
			read.MessageID, read.InReplyTo, read.References)
	}

	if read.Automatic {
		t.Error("an answer somebody wrote reads as one no person wrote")
	}

	recipients, err := mailbox.Recipients(article)
	if err != nil || !slices.Equal(recipients, []string{"carl@example.com", "anna@example.com", "boss@example.com"}) {
		t.Errorf("handed to the server for %v (%v), want whom it is to, copied to and blind-copied to",
			recipients, err)
	}
}

// A message no person wrote says so, so that the help desk receiving it answers
// nothing automatically - the mark this one reads on what arrives - and says
// which: RFC 3834's auto-replied where it answers a message, a receipt, and
// auto-generated where it answers none.
func TestAMessageNoPersonWroteSaysSo(t *testing.T) {
	for answered, want := range map[string]string{"": "auto-generated", "m1@example.com": "auto-replied"} {
		raw, err := mailbox.Compose(&model.Article{
			From: "desk@example.com", To: "carl@example.com", Subject: "Ticket received", Body: "We have it.",
			MessageID: "1@example.com", InReplyTo: answered, CreatedAt: time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC),
		}, true)
		if err != nil {
			t.Fatal(err)
		}

		read, err := mailbox.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}

		if !read.Automatic || !strings.Contains(string(raw), "Auto-Submitted: "+want) {
			t.Errorf("a message answering %q reads:\n%s\nwant it marked %s", answered, raw, want)
		}
	}
}
