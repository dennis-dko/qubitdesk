package mailbox_test

import (
	"bytes"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// readBack is a message written here, read by the rules first: Parse reads what
// anybody sends, and would read one of ours that broke them as well.
func readBack(t *testing.T, raw []byte) *model.InboundMail {
	t.Helper()

	message, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("what was written is no message: %v\n%s", err, raw)
	}

	for _, field := range []string{"From", "To", "Cc"} {
		if written := message.Header.Get(field); written != "" {
			if _, err := message.Header.AddressList(field); err != nil {
				t.Errorf("%s: %s is no list of addresses: %v", field, written, err)
			}
		}
	}

	var parts func(kind string, content io.Reader)

	parts = func(kind string, content io.Reader) {
		media, parameters, err := mime.ParseMediaType(kind)
		if err != nil {
			t.Fatalf("%q is no media type: %v", kind, err)
		}

		if !strings.HasPrefix(media, "multipart/") {
			return
		}

		reader := multipart.NewReader(content, parameters["boundary"])

		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				return
			}

			if err != nil {
				t.Fatalf("a part of what was written cannot be read: %v\n%s", err, raw)
			}

			parts(part.Header.Get("Content-Type"), part)
		}
	}

	parts(message.Header.Get("Content-Type"), message.Body)

	return mailbox.Parse(raw)
}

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

	read := readBack(t, raw)
	if read.From.Address != "desk@example.com" || read.From.Name != "Service Desk" {
		t.Errorf("from %+v, want the service desk's address and name", read.From)
	}

	if len(read.To) != 1 || read.To[0].Address != "carl@example.com" || len(read.Cc) != 1 ||
		read.Cc[0].Address != "anna@example.com" {
		t.Errorf("to %+v and cc %+v, want Carl and Anna", read.To, read.Cc)
	}

	if read.Subject != article.Subject || read.Body != article.Body {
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

// An answer somebody formatted goes out as its words and behind them as a page,
// which a mail program that shows both takes first, its files beside the two; one
// that is words alone goes out as those and nothing else.
func TestAFormattedAnswerGoesOutInWordsAndAsAPage(t *testing.T) {
	const page = `<ul><li>Open <span class="tone-red">tray 2</span>.</li></ul>`

	for name, tc := range map[string]struct {
		markup string
		files  []*model.Attachment
		types  []string
	}{
		"words":                {"", nil, []string{"text/plain"}},
		"words and a file":     {"", []*model.Attachment{{Filename: "a.pdf", ContentType: "application/pdf"}}, []string{"multipart/mixed", "text/plain", "application/pdf"}},
		"formatted":            {page, nil, []string{"multipart/alternative", "text/plain", "text/html"}},
		"formatted and a file": {page, []*model.Attachment{{Filename: "a.pdf", ContentType: "application/pdf"}}, []string{"multipart/mixed", "multipart/alternative", "text/plain", "text/html", "application/pdf"}},
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := mailbox.Compose(&model.Article{
				From: "desk@example.com", To: "carl@example.com", Subject: "Printer", Body: "- Open tray 2.", BodyHTML: tc.markup,
				MessageID: "1@example.com", CreatedAt: time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC), Files: tc.files,
			}, false)
			if err != nil {
				t.Fatal(err)
			}

			read := readBack(t, raw)
			if read.Body != "- Open tray 2." || read.BodyHTML != tc.markup || len(read.Files) != len(tc.files) {
				t.Errorf("it reads %q, formatted as %q, with %d files", read.Body, read.BodyHTML, len(read.Files))
			}

			types := make([]string, 0)
			for _, said := range regexp.MustCompile(`(?m)^Content-Type: ([a-z/]+)`).FindAllStringSubmatch(string(raw), -1) {
				types = append(types, said[1])
			}

			if !slices.Equal(types, tc.types) {
				t.Errorf("it is put together of %v, want %v", types, tc.types)
			}
		})
	}
}

// A picture standing in an answer goes out with the page that shows it, by the id the
// page calls it by, and is no file of the answer's: those stand beside the text, as a
// picture does where the text goes out in words and has no place to show one.
func TestAPictureGoesOutWithThePageItStandsIn(t *testing.T) {
	const page = `<p>See <img src="cid:the%25jam@example.com" alt="the jam">.</p>`

	picture := &model.Attachment{
		Filename: "jam.png", ContentType: "image/png", ContentID: "the%jam@example.com", Content: []byte("points"),
	}
	report := &model.Attachment{Filename: "a.pdf", ContentType: "application/pdf", Content: []byte("pages")}

	for name, tc := range map[string]struct {
		markup string
		files  []*model.Attachment
		types  []string
		shown  bool
	}{
		"alone": {page, []*model.Attachment{picture},
			[]string{"multipart/alternative", "text/plain", "multipart/related", "text/html", "image/png"}, true},
		"with a file beside the text": {page, []*model.Attachment{report, picture},
			[]string{"multipart/mixed", "multipart/alternative", "text/plain", "multipart/related", "text/html", "image/png", "application/pdf"}, true},
		"in words alone": {"", []*model.Attachment{picture},
			[]string{"multipart/mixed", "text/plain", "image/png"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := mailbox.Compose(&model.Article{
				From: "desk@example.com", To: "carl@example.com", Subject: "Printer", Body: "See [the jam].", BodyHTML: tc.markup,
				MessageID: "1@example.com", CreatedAt: time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC), Files: tc.files,
			}, false)
			if err != nil {
				t.Fatal(err)
			}

			if read := readBack(t, raw); read.Body != "See [the jam]." || len(read.Files) != len(tc.files) {
				t.Errorf("it reads %q, with %d files", read.Body, len(read.Files))
			}

			types := make([]string, 0)
			for _, said := range regexp.MustCompile(`(?m)^Content-Type: ([a-z/]+)`).FindAllStringSubmatch(string(raw), -1) {
				types = append(types, said[1])
			}

			if !slices.Equal(types, tc.types) {
				t.Errorf("it is put together of %v, want %v", types, tc.types)
			}

			// The page calls the picture by an address, which writes a percent sign as one
			// escaped; the picture says its id as it is. RFC 2387 has what holds the two
			// say which type of the two is looked at.
			for _, line := range []string{
				`Content-Id: <the%jam@example.com>`, `Content-Disposition: inline; filename=jam.png`, `type="text/html"`,
				`src=3D"cid:the%25jam@example.com"`,
			} {
				if strings.Contains(string(raw), line) != tc.shown {
					t.Errorf("that %s stands in the message is %t, want %t:\n%s", line, !tc.shown, tc.shown, raw)
				}
			}
		})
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

		if !readBack(t, raw).Automatic || !strings.Contains(string(raw), "Auto-Submitted: "+want) {
			t.Errorf("a message answering %q reads:\n%s\nwant it marked %s", answered, raw, want)
		}
	}
}

// A notification goes out by mail as a message no person wrote, from the
// installation's address to the agent's, under its subject: its text as plain
// text and again in a page of HTML, in which nothing it says is markup - a
// ticket's title is somebody's words, and a mail program runs what a page says.
func TestANotificationIsPutTogetherAsAMessageNoPersonWrote(t *testing.T) {
	raw, err := mailbox.ComposeNotification(model.NotificationMail{
		Notification: model.Notification{
			ID: 7, Subject: "New: <script>alert(1)</script>", Body: "A ticket was opened.\nIn the desk.",
			CreatedAt: time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC),
		},
		To: "bob@example.com",
	}, "desk@example.com")
	if err != nil {
		t.Fatal(err)
	}

	read, message := readBack(t, raw), string(raw)

	if read.Subject != "New: <script>alert(1)</script>" || !read.Automatic || read.From.Address != "desk@example.com" ||
		len(read.To) != 1 || read.To[0].Address != "bob@example.com" || !strings.Contains(read.Body, "In the desk.") {
		t.Errorf("the notification was put together as %+v", read)
	}

	// The subject's header carries the words as they are, which no mail program
	// reads as a page; the page is what follows its own type.
	_, page, found := strings.Cut(message, "text/html")
	if !found || strings.Contains(page, "<script>") || !strings.Contains(page, "&lt;script&gt;") {
		t.Errorf("the notification's page reads:\n%s\nwant its words escaped", page)
	}
}

// A notification's page is headed by its subject and is formatted as its text
// is, or says the words where nobody formatted them, and the words go out beside
// it either way.
func TestANotificationsPageIsFormattedAsItsTextIs(t *testing.T) {
	const (
		heading = "<p><strong>New: A &amp; B</strong></p>"
		words   = "- Open <tray 2>."
		list    = `<ul><li>Open <span class="tone-red">&lt;tray 2&gt;</span>.</li></ul>`
	)

	for markup, page := range map[string]string{"": "<p>- Open &lt;tray 2&gt;.</p>", list: list} {
		raw, err := mailbox.ComposeNotification(model.NotificationMail{
			Notification: model.Notification{
				ID: 7, Subject: "New: A & B", Body: words, BodyHTML: markup,
				CreatedAt: time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC),
			},
			To: "bob@example.com",
		}, "desk@example.com")
		if err != nil {
			t.Fatal(err)
		}

		if read := readBack(t, raw); read.BodyHTML != heading+page {
			t.Errorf("formatted as %q, its page reads %q, want %q", markup, read.BodyHTML, heading+page)
		}

		if plain, _, _ := strings.Cut(string(raw), "text/html"); !strings.Contains(plain, words) {
			t.Errorf("formatted as %q, it goes out without its words:\n%s", markup, raw)
		}
	}
}
