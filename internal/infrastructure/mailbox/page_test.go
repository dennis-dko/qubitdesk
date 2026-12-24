package mailbox_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
)

// TestAPageIsKeptAsItsSenderFormattedIt holds which writing of a text a ticket
// keeps, and that its words and its markup say the same: a page whole before
// the plain words written out of it, and words before a page there is only the
// beginning of, whose formatting nobody could trust to be all of it.
func TestAPageIsKeptAsItsSenderFormattedIt(t *testing.T) {
	const (
		words = "Content-Type: text/plain\r\n\r\nIt jams."
		page  = "Content-Type: text/html\r\n\r\n<p>It <b>jams</b>.</p>"
	)

	several := func(kind string, parts ...string) []byte {
		return crlf("From: carl@example.com", "Content-Type: multipart/"+kind+"; boundary=b", "",
			"--b\r\n"+strings.Join(parts, "\r\n--b\r\n")+"\r\n--b--")
	}

	long := "Content-Type: text/html\r\n\r\n<p>It <b>jams</b> " + strings.Repeat("on and ", model.MaxMailText/7) + "on.</p>"
	marked := strings.Repeat("<b>a</b><i>b</i>", model.MaxMarkupLength/16)
	half := "Content-Type: text/html\r\n\r\n" + strings.Repeat("<i></i>", model.MaxMailText/14+10)

	for _, tc := range []struct {
		name       string
		raw        []byte
		body, html string
		cut        bool
	}{
		{"beside words", several("alternative", words, page), "It jams.", "<p>It <strong>jams</strong>.</p>", false},
		{"in front of words", several("alternative", page, words), "It jams.", "<p>It <strong>jams</strong>.</p>", false},
		{"the later of two", several("alternative", page, "Content-Type: text/html\r\n\r\n<p>It <i>jams</i>.</p>"),
			"It jams.", "<p>It <em>jams</em>.</p>", false},
		{"that shows a picture and says nothing", several("alternative", words, "Content-Type: text/html\r\n\r\n<img src=cid:jam>"),
			"It jams.", "", false},
		{"that says no more than what its pictures would show", several("alternative", words,
			"Content-Type: text/html\r\n\r\n<img src=\"https://example.com/a.png\" alt=\"Our offer\"><br><img src=\"//example.com/b\" alt=Logo>"),
			"It jams.", "", false},
		{"with a picture from elsewhere among its words", several("alternative", words,
			"Content-Type: text/html\r\n\r\n<p>It <b>jams</b> <img src=\"https://example.com/a.png\" alt=\"the feeder\">.</p>"),
			"It jams [the feeder].", "<p>It <strong>jams</strong> [the feeder].</p>", false},
		{"with a picture it did not bring", several("alternative", words,
			"Content-Type: text/html\r\n\r\n<p>It <b>jams</b> <img src=\"cid:feeder\" alt=\"here\">.</p>"),
			"It jams [here].", "<p>It <strong>jams</strong> [here].</p>", false},
		{"too long, beside words", several("alternative", words, long), "It jams.", "", false},
		{"after words that are no writing of it", several("mixed", "\r\nHello <Carl>,\r\n\r\n\r\nsee below.", page),
			"Hello <Carl>,\n\n\nsee below.\n\nIt jams.",
			"<p>Hello &lt;Carl&gt;,</p><p><br>see below.</p><p>It <strong>jams</strong>.</p>", false},
		{"whose markup is longer than a text's may be", several("mixed", "Content-Type: text/html\r\n\r\n"+marked),
			strings.Repeat("ab", model.MaxMarkupLength/16), "", false},
		{"too long", several("mixed", page, long), "", "", true},
		{"whose words are longer than it is", several("mixed", "Content-Type: text/html\r\n\r\n"+
			strings.Repeat("<blockquote>", 16)+strings.Repeat("a<br>", model.MaxMailText/20)), "", "", true},
		{"one of several that are too long together", several("mixed", words, half, half), "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := mailbox.Parse(tc.raw)

			if message.BodyHTML != tc.html || tc.cut != slices.Equal(message.Cut, []string{"text"}) ||
				!tc.cut && message.Body != tc.body {
				t.Errorf("it says %.200q, formatted %.200q, with %q cut", message.Body, message.BodyHTML, message.Cut)
			}

			if tc.cut && (!strings.HasSuffix(message.Body, "\n[…]") || len(message.Body) > model.MaxMailText+10) {
				t.Errorf("cut, it says %d bytes and ends in %q", len(message.Body), message.Body[len(message.Body)-10:])
			}
		})
	}
}
