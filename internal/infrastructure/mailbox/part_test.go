package mailbox_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// fileNames are the names of the files a message carried, and what each says.
func fileNames(message *model.InboundMail) []string {
	names := make([]string, 0, len(message.Files))
	for _, file := range message.Files {
		names = append(names, file.Name+": "+string(file.Content))
	}

	return names
}

// TestAMessageIsReadHoweverItsProgramWroteIt reads messages as mail programs,
// gateways and scripts really send them, broken in one way each. A message
// refused is one somebody has to go and look for in the mailbox, and one read
// with a part missing is worse: nobody learns that there was more.
func TestAMessageIsReadHoweverItsProgramWroteIt(t *testing.T) {
	const pdf = "Content-Type: application/pdf; name=\"report.pdf\"\r\nContent-Disposition: attachment\r\n\r\n%PDF"

	// parts is a message of several, its last closed unless left open.
	parts := func(kind string, parts ...string) []byte {
		return crlf("From: carl@example.com", "Subject: Printer", "Content-Type: "+kind+`; boundary="b"`, "",
			"This is a message in several parts.", "--b\r\n"+strings.Join(parts, "\r\n--b\r\n")+"\r\n--b--", "", "Never shown.")
	}

	for _, tc := range []struct {
		name  string
		raw   []byte
		body  string
		files []string
	}{
		// The letters.
		{"letters in no charset", crlf("From: carl@example.com", "", "Er kl\xE4mmt."), "Er klämmt.", nil},
		{"letters in a charset nobody knows", crlf("From: carl@example.com", "Content-Type: text/plain; charset=x-none", "", "Er klämmt."),
			"Er klämmt.", nil},
		{"letters in another charset than they say", crlf("From: carl@example.com", "Content-Type: text/plain; charset=utf-8", "", "Er kl\xE4mmt."),
			"Er klämmt.", nil},
		{"one letter broken", crlf("From: carl@example.com", "Content-Type: text/plain; charset=utf-8", "", "Er klämmt, sagt J\xF6rg überall."),
			"Er klämmt, sagt J\uFFFDrg überall.", nil},
		{"Windows' quotes said to be Latin-1", crlf("From: carl@example.com", "Content-Type: text/plain; charset=iso-8859-1", "", "\x84Papierstau\x93"),
			"„Papierstau“", nil},
		{"UTF-8 said to be Latin-1", crlf("From: carl@example.com", "Content-Type: text/plain; charset=iso-8859-1", "", "Er klämmt."), "Er klämmt.", nil},
		{"letters of DOS", crlf("From: carl@example.com", "Content-Type: text/plain; charset=IBM850", "", "Er kl\x84mmt."), "Er klämmt.", nil},
		{"Japanese", crlf("From: carl@example.com", "Content-Type: text/plain; charset=iso-2022-jp", "", "\x1B$B%W%j%s%?\x1B(B"),
			"プリンタ", nil},
		{"a page that says less than something", crlf("From: carl@example.com", "Content-Type: text/html", "", "<p>It jams with paper < 60 g"),
			"It jams with paper < 60 g", nil},
		{"a page that says its charset itself", crlf("From: carl@example.com", "Content-Type: text/html", "",
			`<html><head><meta charset="iso-8859-2"></head><body>pap`+"\xED"+`r nep`+"\xF8"+`ich`+"\xE1"+`z`+"\xED"+`</body></html>`),
			"papír nepřichází", nil},
		{"a mark in front of the letters", crlf("From: carl@example.com", "", "\uFEFFIt jams."), "It jams.", nil},
		{"a character that is none", crlf("From: carl@example.com", "", "It\x00 jams."), "It jams.", nil},
		{"line ends of three kinds", []byte("From: carl@example.com\n\nIt\r\njams\ron\nevery page."), "It\njams\non\nevery page.", nil},

		// How they were carried.
		{"an encoding nobody knows", crlf("From: carl@example.com", "Content-Transfer-Encoding: x-none", "", "It jams."), "It jams.", nil},
		{"signs that encode nothing", crlf("From: carl@example.com", "Content-Transfer-Encoding: Quoted-Printable", "",
			"1 = 1 and =XY, but kl=e4mmt =", "all the time =  ", "it jams=2E   ", "Always="),
			"1 = 1 and =XY, but klämmt all the time it jams.\nAlways", nil},
		{"base64 in pieces", crlf("From: carl@example.com", "Content-Transfer-Encoding: BASE64", "", "SXQg", " amFt cw==", "Lg=="), "It jams.", nil},
		{"base64 with its lines apart", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQg", "", "amFt", "", "cy4="), "It jams.", nil},
		{"base64 broken by what carried it", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQga!", " mFtcy4="), "It jams.", nil},
		{"what a list writes under base64", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFtcy4=", "",
			"_______________", "printers mailing list"), "It jams.", nil},
		{"what a list writes right under base64", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFtcy4=", "----",
			"Carl"), "It jams.", nil},
		{"one word under base64", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFtcy4=", "", "Unsubscribe"),
			"It jams.", nil},
		{"what a list writes under base64 without an end", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFt", "",
			"_______________", "printers"), "It jam", nil},
		{"base64 under an empty line", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "", "SXQgamF", "tcy4="), "It jams.", nil},
		{"base64 cut within a byte", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFtc"), "It jam", nil},
		{"base64 cut off", crlf("From: carl@example.com", "Content-Transfer-Encoding: base64", "", "SXQgamFtcy5"), "It jams.", nil},

		// How it is put together.
		{"no last boundary", []byte("From: carl@example.com\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\n\r\nIt jams.\r\n--b\r\n" + pdf),
			"It jams.", []string{"report.pdf: %PDF"}},
		{"no boundary at all", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=b", "", "It jams."), "It jams.", nil},
		{"a boundary starting like the one around it", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=b", "",
			"--b", "Content-Type: multipart/mixed; boundary=b1", "", "--b1", "", "It jams.", "--b1", pdf, "--b1--", "--b", "", "Always.", "--b--"),
			"It jams.\n\nAlways.", []string{"report.pdf: %PDF"}},
		{"a boundary nobody quoted", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=----=_Part_1", "",
			"------=_Part_1", "", "It jams.", "------=_Part_1", pdf, "------=_Part_1--  ", "", "Never shown."), "It jams.", []string{"report.pdf: %PDF"}},
		{"a boundary nobody named", crlf("From: carl@example.com", "Content-Type: multipart/mixed", "", "It jams.", "-- ", "Carl"), "It jams.\n-- \nCarl", nil},
		{"a line folded without its space", crlf("From: carl@example.com", "Content-Type: multipart/mixed;", `boundary="b"`, "", "--b", "", "It jams.", "--b--"),
			"It jams.", nil},
		{"a boundary that looks like a field", crlf("From: carl@example.com", "Content-Type: multipart/mixed;", `boundary="a:b"`, "", "--a:b", "", "It jams.", "--a:b--"),
			"It jams.", nil},
		{"boundaries in the middle of a line", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=b", "", "see --b", "", "nothing", "--b", "", "It --b", "jams.", "--b--"),
			"It --b\njams.", nil},
		{"parts without a line above their text", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=b", "",
			"--b", "It jams:", "always.", "--b", "  Every page.", "--b--"), "It jams:\nalways.\n\nEvery page.", nil},
		{"a parameter twice", crlf("From: carl@example.com", `Content-Type: multipart/mixed; boundary="b"; boundary="c"`, "",
			"--b", "", "It jams.", "--b", pdf, "--b--"), "It jams.", []string{"report.pdf: %PDF"}},
		{"a parameter nobody ended", crlf("From: carl@example.com", `Content-Type: text/plain; charset="iso-8859-1`, "", "Er kl\xE4mmt."), "Er klämmt.", nil},
		{"a quote nobody closed", crlf("From: carl@example.com", `Content-Type: multipart/mixed; charset="utf-8; boundary=b`, "",
			"--b", "", "It jams.", "--b--"), "It jams.", nil},
		{"a type that is none", crlf("From: carl@example.com", "Content-Type: text", "", "It jams."), "It jams.", nil},
		{"a line of the header that is none", crlf("From jo@example.com Mon Nov 16 10:00:00 2026", "From: carl@example.com", "no field at all", "\tnor this",
			"Content-Type: text/plain; charset=iso-8859-1", "", "Er kl\xE4mmt."), "Er klämmt.", nil},
		{"no line between the header and the text", []byte("From: carl@example.com\r\nIt jams.\r\nAlways."), "It jams.\nAlways.", nil},
		{"no line between the header and two paragraphs", crlf("From: carl@example.com", "It jams.", "", "Always."), "It jams.\n\nAlways.", nil},
		{"a part whose text looks like a header", crlf("From: carl@example.com", "Content-Type: multipart/mixed; boundary=b", "",
			"--b", "It jams.", "Note: always.", "--b--"), "It jams.\nNote: always.", nil},
		{"a space before a colon", crlf("From: carl@example.com", "Content-Type : text/plain; charset=iso-8859-1", "", "Er kl\xE4mmt."), "Er klämmt.", nil},
		{"nothing but a header", []byte("From: carl@example.com"), "", nil},

		// What it carries.
		{"texts around a file", parts("multipart/mixed", "\r\nIt jams.", pdf, "Content-Type: text/plain\r\n\r\nAlways."),
			"It jams.\n\nAlways.", []string{"report.pdf: %PDF"}},
		{"what a list writes under a message", parts("multipart/mixed",
			"Content-Type: multipart/alternative; boundary=a\r\n\r\n--a\r\n\r\nIt jams.\r\n--a\r\nContent-Type: text/html\r\n\r\n<p>It jams.</p>\r\n--a--",
			"Content-Type: text/plain\r\n\r\nprinters mailing list"), "It jams.\n\nprinters mailing list", nil},
		{"a table without a name", parts("multipart/mixed", "\r\nIt jams.", "Content-Type: text/csv\r\n\r\na;b"),
			"It jams.", []string{"attachment.csv: a;b"}},
		{"a text to be kept", parts("multipart/mixed", "\r\nIt jams.", "Content-Type: text/plain\r\nContent-Disposition: attachment\r\n\r\npage 1"),
			"It jams.", []string{"attachment.txt: page 1"}},
		{"a text sent as a file to be shown", parts("multipart/mixed", "\r\nIt jams.",
			"Content-Type: text/plain\r\nContent-Disposition: inline; filename=\"notes.txt\"\r\n\r\npage 1"),
			"It jams.", []string{"notes.txt: page 1"}},
		{"a page that is a file", parts("multipart/mixed", "\r\nIt jams.",
			"Content-Type: text/html; name=\"=?utf-8?Q?St=C3=B6rung.html?=\"\r\n\r\n<p>page 1</p>"),
			"It jams.", []string{"Störung.html: <p>page 1</p>"}},
		{"nothing but texts with names", parts("multipart/mixed", "Content-Type: text/plain; name=msg.txt\r\n\r\nIt jams.",
			"Content-Type: text/plain; name=log.txt\r\n\r\npage 1"), "It jams.", []string{"msg.txt: It jams.", "log.txt: page 1"}},
		{"a text alone with a name", crlf("From: carl@example.com", "Content-Type: text/plain; name=msg.txt", "", "It jams."), "It jams.", nil},
		{"names in pieces and in charsets of their own", parts("multipart/mixed",
			"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename*0*=iso-8859-2'cs'St%F8; filename*1=edek.pdf\r\n\r\n%PDF",
			"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename=x.pdf; filename*=utf-8''St%C3%B6rung%202.pdf\r\n\r\n%PDF",
			"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename=St\xF6rung 3.pdf\r\n\r\n%PDF",
			"Content-Type: application/pdf; name=\"C:\\Temp\\a;\\\"b\\\".pdf\"\r\n\r\n%PDF"),
			"", []string{"Středek.pdf: %PDF", "Störung 2.pdf: %PDF", "Störung 3.pdf: %PDF", `a;"b".pdf: %PDF`}},
		{"an invitation", parts("multipart/alternative", "\r\nLet us look at it.", "Content-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR"),
			"Let us look at it.", []string{"invite.ics: BEGIN:VCALENDAR"}},
		{"what one program alone shows", parts("multipart/alternative", "\r\nIt jams.", "Content-Type: text/x-amp-html\r\n\r\n<html amp>"),
			"It jams.", nil},
		{"nothing but what another program shows", parts("multipart/alternative", "Content-Type: text/enriched\r\n\r\n<bold>It jams.</bold>"),
			"", []string{"attachment: <bold>It jams.</bold>"}},
		{"a message in a message", parts("multipart/mixed", "\r\nSee below.", "Content-Type: message/rfc822\r\n\r\nSubject: Paper\r\n\r\nIt is out."),
			"See below.", []string{"message.eml: Subject: Paper\r\n\r\nIt is out."}},
		{"a text beside pictures", parts("multipart/related", "Content-Type: text/html\r\n\r\n<p>It jams.</p>",
			"Content-Type: image/png\r\nContent-ID: <logo>\r\nContent-Transfer-Encoding: base64\r\n\r\nUE5H"),
			"It jams.", []string{"attachment.png: PNG"}},
		{"a file alone", crlf("From: scanner@example.com", "Content-Type: application/pdf", "Content-Transfer-Encoding: base64", "", "JVBERg=="),
			"", []string{"attachment.pdf: %PDF"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := mailbox.Parse(tc.raw)

			if message.Body != tc.body || !slices.Equal(fileNames(message), tc.files) && len(tc.files)+len(message.Files) > 0 {
				t.Errorf("it says %q and carries %q\nwant    %q and         %q", message.Body, fileNames(message), tc.body, tc.files)
			}

			if len(message.Cut) > 0 {
				t.Errorf("%q is said to be cut", message.Cut)
			}
		})
	}
}

// TestAMessageBringsNoMoreThanItMay holds what a message somebody made up can
// make of itself: files without number, parts in parts, ids to look for, fields
// to keep, and a text cut within a letter, which no database takes.
func TestAMessageBringsNoMoreThanItMay(t *testing.T) {
	const tiny = "--b\r\nContent-Type: application/x; name=\"f\"\r\n\r\nx\r\n"

	files := mailbox.Parse([]byte("From: a@example.com\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n" + strings.Repeat(tiny, 100_000)))
	if len(files.Files) != model.MaxMailFiles || !slices.Equal(files.Cut, []string{"f", "…"}) {
		t.Errorf("%d files were kept and %q named as cut; want the name once and a word that there was more", len(files.Files), files.Cut)
	}

	large := mailbox.Parse(slices.Concat(
		[]byte("From: a@example.com\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: application/x; name=big.iso\r\n\r\n"),
		bytes.Repeat([]byte("x"), model.MaxAttachmentBytes+1), []byte("\r\n--b\r\n\r\n"),
		bytes.Repeat([]byte("a"), model.MaxMailText+10), []byte("\r\n--b\r\n\r\nIt jams.\r\n--b--")))
	if len(large.Files) != 0 || !slices.Equal(large.Cut, []string{"text", "big.iso"}) || !strings.HasSuffix(large.Body, "a\n[…]") {
		t.Errorf("of a file and a text too large %d files were kept and %q named as cut", len(large.Files), large.Cut)
	}

	var deep strings.Builder

	deep.WriteString("From: a@example.com\r\n")

	for i := range 5000 {
		fmt.Fprintf(&deep, "Content-Type: multipart/mixed; boundary=b%d\r\n\r\n--b%d\r\n", i, i)
	}

	if parts := mailbox.Parse([]byte(deep.String() + "\r\nIt jams.")); len(parts.Files) != 1 ||
		!strings.HasSuffix(string(parts.Files[0].Content), "It jams.") {
		t.Errorf("five thousand parts in parts brought %d files; want what lay too deep kept as one", len(parts.Files))
	}

	var references strings.Builder

	for i := range 1000 {
		fmt.Fprintf(&references, " <%d@example.com>", i)
	}

	fields := mailbox.Parse([]byte("X-Long: " + strings.Repeat("a", 2<<20) + "\r\nFrom: a@example.com\r\nReferences:" + references.String() +
		"\r\n" + strings.Repeat("X-A: b\r\n", 50_000) + "\r\nIt jams."))
	if len(fields.References) > 100 || !slices.Contains(fields.References, "999@example.com") || len(fields.Header["X-A"]) > 1000 ||
		fields.From.Address != "a@example.com" || fields.Body != "It jams." {
		t.Errorf("of %q %d ids and %d fields were kept, and the text %q",
			fields.From.Address, len(fields.References), len(fields.Header["X-A"]), fields.Body)
	}

	marked := mailbox.Parse(crlf("From: a@example.com", "Content-Type: multipart/mixed; boundary=b", "", "--b", "Content-Type: text/html", "",
		strings.Repeat("<i></i>", model.MaxMailText/7+10), "--b", "", "It jams.", "--b--"))
	if marked.Body != "[…]\n\nIt jams." || !slices.Equal(marked.Cut, []string{"text"}) {
		t.Errorf("a page longer than its words was read as %q, saying %q was cut", marked.Body, marked.Cut)
	}

	for _, kind := range []string{"text/plain", "text/html"} {
		long := mailbox.Parse(crlf("From: a@example.com", "Content-Type: "+kind+"; charset=utf-8", "", "a"+strings.Repeat("ä", model.MaxMailText)))
		if !utf8.ValidString(long.Body) || !strings.HasSuffix(long.Body, "ä\n[…]") || !slices.Equal(long.Cut, []string{"text"}) {
			t.Errorf("a text of %s was cut to %q, saying %q", kind, long.Body[max(0, len(long.Body)-12):], long.Cut)
		}
	}
}

// FuzzAMessageIsReadWhateverItIs hands the reader what nobody would write, and
// holds what comes of it to what a database takes and a ticket keeps.
func FuzzAMessageIsReadWhateverItIs(f *testing.F) {
	for _, seed := range []string{
		"From: \"M\xFCller, J\xF6rg\" <jo@example.com>\r\nSubject: =?utf-8?B?SsM=?= =?utf-8?Q?=B6rg?=\r\n\r\nIt jams.",
		"From jo Mon\nTo: a@b (c), d <e@f\nContent-Type: multipart/alternative;\nboundary=\"b\"\n\n--b\n\nx\n--b\n" +
			"Content-Type: text/html; charset=utf-16le\n\n<\x00b\x00>\x00\xE4\x00\n--b\nContent-Type: text/calendar\n\nBEGIN\n--b--",
		"Content-Type: multipart/mixed; boundary=b\n\n--b\n\n - x\n\n--b\nContent-Type: text/html\n\n<ul><li><b>x </b><p>y<pre>z",
		"Content-Type: multipart/mixed; boundary=b\n\n--b\nContent-Type: a/b; name*0*=iso-8859-1''%F6; name*1=\"x\\\"\"\n" +
			"Content-Transfer-Encoding: base64\n\nQUJD=\n\nQUI=\n--b\nContent-Transfer-Encoding: quoted-printable\n\n=E4=\n=XY\n--b--",
		"Content-Type: multipart/related; boundary=b\n\n--b\nContent-Type: text/html\n\n<p>a <img src=cid:x%40y align=left> b<img src=cid:z>\n--b\n" +
			"Content-ID: <x@y>\nContent-Type: image/gif; name=\"a  b.gif\"\n\nGIF89a\n--b--",
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		message := mailbox.Parse(raw)

		texts := []string{message.Subject, message.MessageID, message.InReplyTo}
		texts = append(append(texts, message.References...), message.Cut...)

		for _, address := range append(append(message.To, message.Cc...), message.From) {
			texts = append(texts, address.Name, address.Address)
		}

		for name, values := range message.Header {
			texts = append(append(texts, name), values...)
		}

		for _, file := range message.Files {
			texts = append(texts, file.Name, file.ContentType, file.ContentID)

			if file.Name == "" {
				t.Error("a file has no name")
			}
		}

		for _, text := range texts {
			if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
				t.Errorf("%q holds what is no letter", text)
			}
		}

		if !utf8.ValidString(message.Body) || strings.ContainsFunc(message.Body, func(r rune) bool {
			return unicode.IsControl(r) && r != '\n' && r != '\t'
		}) {
			t.Errorf("the text %q holds what is no letter", message.Body)
		}

		said := richtext.Parse(message.BodyHTML)
		if message.BodyHTML != "" && (said.Markup() != message.BodyHTML || said.Text() != message.Body) {
			t.Errorf("it says %q, and formatted as %q it says %q", message.Body, message.BodyHTML, said.Text())
		}

		for _, id := range said.Pictures() {
			if !slices.ContainsFunc(message.Files, func(file model.InboundFile) bool { return file.ContentID == id }) {
				t.Errorf("the text shows %q, which the message did not bring", id)
			}
		}
	})
}
