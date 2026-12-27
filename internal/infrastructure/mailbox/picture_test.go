package mailbox_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// TestAPageShowsThePicturesItsMessageBrought holds which pictures stand in the page of a
// message, wherever its program puts them: beside the two writings of the text or within
// the later of them, before the page or after it. A page that says nothing but shows one
// is what its sender wrote; and what the message did not bring, or nothing can show, is
// said in words.
func TestAPageShowsThePicturesItsMessageBrought(t *testing.T) {
	const (
		words  = "Content-Type: text/plain\r\n\r\nThe front: [image: front.png]"
		page   = "Content-Type: text/html\r\n\r\n<p>The front: <img src=\"cid:front@page\" alt=\"the front\" width=\"40\"></p>"
		alone  = "Content-Type: text/html\r\n\r\n<img src=cid:front@page>"
		points = "\r\nContent-Transfer-Encoding: base64\r\n\r\niVBORw0KGgo="
		front  = "Content-Type: image/png; name=front.png\r\nContent-ID: <front@page>" + points
		report = "Content-Type: application/pdf; name=report.pdf\r\n\r\n%PDF"

		said  = "The front: [the front]"
		shown = `<p>The front: <img src="cid:front@page" alt="the front" width="40"></p>`
		own   = `<p><img src="cid:front@page" alt="front.png"></p>`
	)

	several := func(kind, boundary string, parts ...string) string {
		return "Content-Type: multipart/" + kind + "; boundary=" + boundary + "\r\n\r\n--" + boundary + "\r\n" +
			strings.Join(parts, "\r\n--"+boundary+"\r\n") + "\r\n--" + boundary + "--"
	}

	many := make([]string, 0, model.MaxMailFiles+2)
	many = append(many, page)

	for range model.MaxMailFiles {
		many = append(many, report)
	}

	for _, tc := range []struct {
		name       string
		raw        string
		body, html string
		files      []string
	}{
		{"beside both writings", several("related", "r", several("alternative", "a", words, page), front), said, shown, []string{"front.png front@page"}},
		{"within the page's own part", several("alternative", "a", words, several("related", "r", page, front)), said, shown, []string{"front.png front@page"}},
		{"in front of the page", several("mixed", "m", front, page), said, shown, []string{"front.png front@page"}},
		{"with a file beside them", several("mixed", "m", several("related", "r", several("alternative", "a", words, page), front), report),
			said, shown, []string{"front.png front@page", "report.pdf "}},
		{"in a page that says nothing", several("related", "r", several("alternative", "a", words, alone), front),
			"[front.png]", own, []string{"front.png front@page"}},
		{"after words of another part", several("mixed", "m", "\r\nHello.", several("related", "r", page, front)),
			"Hello.\n\n" + said, "<p>Hello.</p>" + shown, []string{"front.png front@page"}},
		{"sent to be kept", several("related", "r", page, strings.Replace(front, "\r\n", "\r\nContent-Disposition: attachment\r\n", 1)),
			said, shown, []string{"front.png front@page"}},
		{"said to be no picture", several("related", "r", page, strings.Replace(front, "image/png", "application/octet-stream", 1)),
			said, shown, []string{"front.png front@page"}},
		{"without a name", several("related", "r", alone, strings.Replace(front, "; name=front.png", "", 1)),
			"[attachment.png]", `<p><img src="cid:front@page" alt="attachment.png"></p>`, []string{"attachment.png front@page"}},
		{"twice under one id", several("related", "r", alone, front, strings.Replace(front, "front.png", "later.png", 1)),
			"[front.png]", own, []string{"front.png front@page", "later.png front@page"}},
		{"under another id than the page's", several("related", "r", page, strings.Replace(front, "<front@page>", "<back@page>", 1)),
			said, "", []string{"front.png back@page"}},
		{"that is a drawing", several("related", "r", page, "Content-Type: image/svg+xml; name=front.svg\r\nContent-ID: <front@page>\r\n\r\n<svg/>"),
			said, "", []string{"front.svg "}},
		{"beside words and a page it did not bring one of", several("alternative", "a", words, alone), "The front: [image: front.png]", "", nil},
		{"one more than a message may bring", several("mixed", "m", append(many, front)...), said, "", slices.Repeat([]string{"report.pdf "}, model.MaxMailFiles)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := mailbox.Parse([]byte("From: carl@example.com\r\n" + tc.raw))

			files := make([]string, 0, len(message.Files))
			for _, file := range message.Files {
				files = append(files, file.Name+" "+file.ContentID)
			}

			if message.Body != tc.body || message.BodyHTML != tc.html {
				t.Errorf("it says %q, formatted %q\nwant    %q, formatted %q", message.Body, message.BodyHTML, tc.body, tc.html)
			}

			if !slices.Equal(files, tc.files) && len(files)+len(tc.files) > 0 {
				t.Errorf("it brought %q, want %q", files, tc.files)
			}
		})
	}
}
