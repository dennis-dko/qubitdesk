package mailbox

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	mailcharset "github.com/emersion/go-message/charset"
	"golang.org/x/net/html/charset"
)

// carried is what a part holds once the way it travelled is undone. One that
// names no way anybody knows holds what came.
func carried(content []byte, encoding string) []byte {
	switch encoding {
	case "quoted-printable":
		return fromQuotedPrintable(content)
	case "base64":
		return fromBase64(content)
	default:
		return content
	}
}

// fromQuotedPrintable reads what mail writes with signs for the bytes a line
// may not carry. A sign that stands for no byte stays as it is, because it was
// written by a program that quoted nothing.
func fromQuotedPrintable(content []byte) []byte {
	read := make([]byte, 0, len(content))

	for line := range bytes.Lines(content) {
		text := bytes.TrimRight(line, " \t\r\n")
		end := line[len(bytes.TrimRight(line, "\r\n")):]

		if bytes.HasSuffix(text, []byte("=")) {
			text, end = text[:len(text)-1], nil
		}

		for i := 0; i < len(text); i++ {
			if text[i] == '=' && i+2 < len(text) {
				var value [1]byte
				if _, err := hex.Decode(value[:], text[i+1:i+3]); err == nil {
					read = append(read, value[0])
					i += 2

					continue
				}
			}

			read = append(read, text[i])
		}

		read = append(read, end...)
	}

	return read
}

// fromBase64 reads base64 as far as it is any: what stands between its letters
// is passed over, as RFC 2045 asks, and pieces that each ended on their own
// follow each other. Once one has ended, or an empty line has come, what follows
// has to be another whole one - or it is what a mailing list wrote underneath,
// which read as base64 is noise at the end of a text.
func fromBase64(content []byte) []byte {
	var (
		read  = make([]byte, 0, len(content)/4*3)
		piece []byte
		ended bool
	)

	end := func() {
		// What is left over at a cut end makes no byte, and is an error to it.
		read, _ = base64.RawStdEncoding.AppendDecode(read, piece)
		piece = piece[:0]
	}

	for line := range bytes.Lines(content) {
		line = bytes.TrimSpace(line)

		foreign := func(r rune) bool { return r != '=' && !isBase64(r) }
		if ended && (len(line)%4 != 0 || bytes.ContainsFunc(line, foreign)) {
			break
		}

		ended = ended || len(line) == 0 && len(read)+len(piece) > 0

		for _, letter := range line {
			switch {
			case isBase64(rune(letter)):
				piece = append(piece, letter)
			case letter == '=':
				end()

				ended = true
			}
		}
	}

	end()

	return read
}

// isBase64 says a letter is one of the sixty-four.
func isBase64(r rune) bool {
	return 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z' || '0' <= r && r <= '9' || r == '+' || r == '/'
}

// letters reads bytes as what somebody wrote with them: in the charset they are
// said to be in or, for a page, the one the page names itself. UTF-8 travels
// under the name of Latin-1 and the other way round, and either under none, so
// between those two the bytes decide, and Latin-1 is read as Windows writes it,
// as every mail program does. No letter comes back broken and none that is not
// one, because PostgreSQL refuses both.
func letters(content []byte, label string, page bool) string {
	known, name := charset.Lookup(label)
	if known == nil && page {
		known, name, _ = charset.DetermineEncoding(content, "")
	}

	switch name {
	case "", "replacement":
		// What browsers do not read: a DOS code page, or no charset at all.
		if reader, err := mailcharset.Reader(label, bytes.NewReader(content)); err == nil {
			if read, err := io.ReadAll(reader); err == nil {
				return readable(string(read))
			}
		}

		fallthrough
	case "utf-8", "windows-1252":
		if isUTF8(content) {
			return readable(string(content))
		}

		known, _ = charset.Lookup("windows-1252")
	}

	read, err := known.NewDecoder().Bytes(content)
	if err != nil {
		return readable(string(content))
	}

	return readable(string(read))
}

// isUTF8 says bytes are UTF-8, one broken here and there among its letters
// included: more of them make a letter together than stand for none.
func isUTF8(content []byte) bool {
	whole, broken := 0, 0

	for len(content) > 0 {
		r, size := utf8.DecodeRune(content)

		switch {
		case r == utf8.RuneError && size == 1:
			broken++
		case size > 1:
			whole++
		}

		content = content[size:]
	}

	return whole > broken || broken == 0
}

// lineEnds are the three ways a line has been ended.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// readable is a text a ticket can keep: its lines ended one way, a broken letter
// shown as one, and nothing in it that is no letter.
func readable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}

		return r // which for a broken one is the letter that says so
	}, lineEnds.Replace(strings.TrimPrefix(text, "\uFEFF")))
}

// encodedWord is a piece of a header holding letters a header cannot, as RFC 2047
// writes one: its charset - with a language behind it, as RFC 2231 allows - how
// it is encoded, and what it says.
var encodedWord = regexp.MustCompile(`=\?([^?*\s]+)(?:\*[^?\s]*)?\?([BbQq])\?(.*?)\?=`)

// words reads the text of a header as one line, its encoded words decoded.
// Those that follow each other are read together, because programs cut a letter
// of several bytes in two between them.
func words(text string) string {
	var (
		said    strings.Builder
		content []byte
		label   string
		read    int
	)

	for _, found := range encodedWord.FindAllStringSubmatchIndex(text, -1) {
		between, named := text[read:found[0]], strings.ToLower(text[found[2]:found[3]])
		follows := read > 0 && strings.TrimSpace(between) == ""

		if !follows || named != label {
			said.WriteString(letters(content, label, false))

			content = nil
		}

		if !follows {
			said.WriteString(between)
		}

		encoded := text[found[6]:found[7]]

		if strings.EqualFold(text[found[4]:found[5]], "b") {
			content = append(content, fromBase64([]byte(encoded))...)
		} else {
			content = append(content, fromQuotedPrintable([]byte(strings.ReplaceAll(encoded, "_", "=20")))...)
		}

		label, read = named, found[1]
	}

	said.WriteString(letters(content, label, false))
	said.WriteString(text[read:])

	return strings.Join(strings.Fields(said.String()), " ")
}
