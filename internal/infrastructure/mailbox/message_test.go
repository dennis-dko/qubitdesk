package mailbox_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// crlf writes a message's lines the way the wire carries them.
func crlf(lines ...string) []byte {
	return []byte(strings.Join(lines, "\r\n") + "\r\n")
}

// A message is taken apart into what a ticket keeps of it: the sender and the
// addresses, a subject in another charset decoded, the ids bare, the page as its
// sender formatted it rather than the plain words beside it, and the file it
// carried.
func TestAMessageIsTakenApartIntoWhatATicketKeeps(t *testing.T) {
	message := mailbox.Parse(crlf(
		"From: Carl Customer <carl@example.com>",
		"To: desk@example.com, Help <help@example.com>",
		"Cc: boss@example.com",
		"Subject: =?ISO-8859-1?Q?Drucker_kl=E4mmt?=",
		"Message-ID: <a1@example.com>",
		"In-Reply-To: <q0@example.com>",
		"References: <r1@example.com> <q0@example.com>",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="outer"`,
		"",
		"--outer",
		`Content-Type: multipart/alternative; boundary="inner"`,
		"",
		"--inner",
		"Content-Type: text/plain; charset=ISO-8859-1",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"Er kl=E4mmt auf jeder Seite.",
		"--inner",
		"Content-Type: text/html; charset=utf-8",
		"",
		`<p>Er klämmt auf <b>jeder</b> Seite, siehe <a href="https://example.com/stau">hier</a>.</p>`,
		"--inner--",
		"--outer",
		`Content-Type: application/pdf; name="report.pdf"`,
		`Content-Disposition: attachment; filename="report.pdf"`,
		"Content-Transfer-Encoding: base64",
		"",
		"JVBERi0xLjQ=",
		"--outer--",
	))
	want := model.InboundMail{
		From:       model.MailAddress{Name: "Carl Customer", Address: "carl@example.com"},
		Subject:    "Drucker klämmt",
		MessageID:  "a1@example.com",
		InReplyTo:  "q0@example.com",
		References: []string{"r1@example.com", "q0@example.com"},
		Body:       "Er klämmt auf jeder Seite, siehe hier <https://example.com/stau>.",
		BodyHTML:   `<p>Er klämmt auf <strong>jeder</strong> Seite, siehe <a href="https://example.com/stau">hier</a>.</p>`,
	}

	if message.From != want.From || message.Subject != want.Subject || message.MessageID != want.MessageID ||
		message.InReplyTo != want.InReplyTo || !slices.Equal(message.References, want.References) ||
		message.Body != want.Body || message.BodyHTML != want.BodyHTML || message.Automatic {
		t.Errorf("the message was taken apart as %+v; want %+v", message, want)
	}

	if got := model.AddressList(message.To); got != "desk@example.com, Help <help@example.com>" {
		t.Errorf("it was written to %q", got)
	}

	if len(message.Files) != 1 || message.Files[0].Name != "report.pdf" ||
		string(message.Files[0].Content) != "%PDF-1.4" || message.Files[0].ContentType != "application/pdf" {
		t.Errorf("it carried %+v; want the report, decoded", message.Files)
	}
}

// A message in HTML alone is read as a browser shows it: its paragraphs apart,
// entities written out, and what a script or a style says left out. Nobody
// formatted anything in it, so its words are all there is to keep.
func TestAMessageInHTMLAloneIsReadAsItIsShown(t *testing.T) {
	message := mailbox.Parse(crlf(
		"From: carl@example.com",
		"Subject: Printer",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<html><head><style>p { color: red }</style><script>alert('x')</script></head>",
		"<body><p>It jams &amp; squeaks.</p><div>Every   page.</div></body></html>",
	))
	if message.Body != "It jams & squeaks.\n\nEvery page." || message.BodyHTML != "" {
		t.Errorf("the HTML was read as %q, and as %q formatted", message.Body, message.BodyHTML)
	}
}

// A message no person wrote is told by more than RFC 3834's mark, because the
// programs that send most of it never set that one: a mailing list says so
// with List-Id, bulk mail and old auto-responders with Precedence, Exchange
// asks not to be answered with X-Auto-Response-Suppress, and a bounce comes
// from nobody, its Return-Path empty. Any of them leaves the message without an
// automatic answer; a person's message carries none of them.
func TestAMessageFromAProgramIsToldByTheMarksProgramsLeave(t *testing.T) {
	for header, want := range map[string]bool{
		"Precedence: bulk":                  true,
		"Precedence: junk":                  true,
		"Precedence: list":                  true,
		"Precedence: first-class":           false,
		"List-Id: <printers.example.com>":   true,
		"X-Auto-Response-Suppress: All":     true,
		"X-Auto-Response-Suppress: OOF, DR": true,
		"X-Auto-Response-Suppress: RN, NRN": false,
		"Return-Path: <>":                   true,
		"Return-Path: <carl@example.com>":   false,
		"X-Mailer: A person's mail program": false,
	} {
		message := mailbox.Parse(crlf("From: carl@example.com", "Subject: Printer", header, "", "It jams."))
		if message.Automatic != want {
			t.Errorf("%q was read as automatic %t, want %t", header, message.Automatic, want)
		}
	}
}

// A message a program sent says so, and one saying it is no such thing does
// not; a text longer than an article keeps is cut with a word that says so.
func TestAMessageSaysWhatItIsAndWhatWasCut(t *testing.T) {
	for auto, want := range map[string]bool{"auto-replied": true, "no": false, "": false} {
		lines := []string{"From: carl@example.com", "Subject: Away"}
		if auto != "" {
			lines = append(lines, "Auto-Submitted: "+auto)
		}

		message := mailbox.Parse(crlf(append(lines, "", "Back on Monday.")...))
		if message.Automatic != want {
			t.Errorf("Auto-Submitted %q was read as automatic %t, want %t", auto, message.Automatic, want)
		}
	}

	long := strings.Repeat("a", model.MaxMailText+10)

	message := mailbox.Parse(crlf("From: carl@example.com", "Subject: A log", "", long))
	if !strings.HasSuffix(message.Body, "[…]") || len(message.Body) > model.MaxMailText+10 ||
		!slices.Contains(message.Cut, "text") {
		t.Errorf("a text of %d bytes was kept as %d bytes, cut %v; want it cut where an article stops",
			len(long), len(message.Body), message.Cut)
	}
}

// Every field of a message's header is kept for the mail filters to test, by
// its canonical name, decoded to text, and each time it occurs.
func TestAMessageKeepsEveryFieldOfItsHeaderForTheFilters(t *testing.T) {
	message := mailbox.Parse(crlf(
		"From: Carl <carl@example.com>",
		"Subject: Printer",
		"x-spam-flag: YES",
		"X-Customer: =?iso-8859-1?q?M=FCller_GmbH?=",
		"Received: from relay.example.net",
		"Received: from mx.example.org",
		"",
		"It jams."))
	for name, want := range map[string][]string{
		"X-Spam-Flag": {"YES"},
		"X-Customer":  {"Müller GmbH"},
		"Received":    {"from relay.example.net", "from mx.example.org"},
		"From":        {"Carl <carl@example.com>"},
	} {
		if got := message.Header[name]; !slices.Equal(got, want) {
			t.Errorf("the header %s was kept as %q, want %q", name, got, want)
		}
	}
}
