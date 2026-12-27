package mailbox

import (
	"bytes"
	"iter"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/imaging"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// What of a message is looked at, each far past any message somebody sends and
// there so that one made up for it holds nothing up: how long the header of the
// message is and that of a part, how many fields one has and how long each of
// them is, how many parts there are, and how deep one lies within others. What
// lies deeper is kept as a file.
const (
	maxHeader     = 1 << 20
	maxPartHeader = 8 << 10
	maxFields     = 1000
	maxField      = 64 << 10
	maxParts      = 1000
	maxDepth      = 20
)

// part is a message, or one of the parts one is put together from: what it says
// about itself, and what it holds.
type part struct {
	header     textproto.MIMEHeader
	kind       string // its media type, plain text where it names none
	parameters map[string]string
	name       string // the file name it goes by, where it does
	attached   bool   // it says it is to be kept rather than shown
	content    []byte
}

// partOf reads what a message or a part of one says about itself, in as many
// bytes of its header as room allows.
func partOf(raw []byte, room int) part {
	header, content := headerOf(raw, room)

	kind, parameters := saying(header.Get("Content-Type"))
	if !strings.Contains(kind, "/") {
		kind = "text/plain"
	}

	disposition, named := saying(header.Get("Content-Disposition"))

	name := named["filename"]
	if name == "" {
		name = parameters["name"]
	}

	return part{
		header: header, kind: kind, parameters: parameters, name: name,
		attached: disposition == "attachment", content: content,
	}
}

// headerOf reads the header a message or a part starts with, and answers what
// comes after it. A line that is no field belongs to the one before it where that
// is not finished, folded without its space; it is passed over where another
// field follows it, as what an old mailbox writes above a message is; and it
// starts the text where none does, because then the empty line between the two
// was left out. What there is no room for is passed over, the field it stands in
// kept as far as it goes.
func headerOf(raw []byte, room int) (textproto.MIMEHeader, []byte) {
	var (
		header = textproto.MIMEHeader{}
		name   string
		value  []byte
		fields int
		stray  = -1
	)

	add := func(more []byte) {
		more = more[:min(len(more), maxField-len(value), room)]
		value = append(value, more...)
		room -= len(more)
	}

	keep := func() {
		if name != "" && fields <= maxFields {
			header[name] = append(header[name], strings.TrimSpace(letters(value, "", false)))
		}

		name, value = "", value[:0]
	}

	for at := 0; at < len(raw); {
		line, next := raw[at:], len(raw)
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line, next = line[:end], at+end+1
		}

		line = bytes.TrimRight(line, "\r")
		field, said, is := bytes.Cut(line, []byte(":"))
		field = bytes.TrimRight(field, " \t")
		is = is && len(field) > 0 && !bytes.ContainsFunc(field, noFieldName)

		switch {
		case len(line) == 0:
			keep()

			if stray >= 0 {
				return header, raw[stray:]
			}

			return header, raw[next:]
		case fields > 0 && (line[0] == ' ' || line[0] == '\t'):
			add(line)
		case is:
			keep()
			add(said)

			name, stray = textproto.CanonicalMIMEHeaderKey(string(field)), -1
			fields++
		case bytes.HasSuffix(bytes.TrimSpace(value), []byte(";")):
			add([]byte(" "))
			add(line)
		case fields == 0 && !bytes.HasPrefix(line, []byte("From ")) && !bytes.HasPrefix(line, []byte(">From ")):
			return header, raw
		default:
			keep()

			if stray < 0 {
				stray = at
			}
		}

		at = next
	}

	keep()

	if stray >= 0 {
		return header, raw[stray:]
	}

	return header, nil
}

// noFieldName says a letter stands in no field's name: neither one the rules
// leave out nor one that shows a line is a parameter.
func noFieldName(r rune) bool { return r <= ' ' || r > '~' || r == '=' || r == '"' }

// saying reads a field such as a Content-Type: what it says, in small letters,
// and its parameters. A parameter is read as RFC 2231 writes one, in pieces and
// in a charset of its own, in RFC 2047's encoded words, which many programs use
// where they are not allowed, and as it stands where a quote was forgotten.
func saying(field string) (string, map[string]string) {
	var (
		said       string
		parameters = map[string]string{}
		pieces     = map[string][]byte{}
		charsets   = map[string]string{}
	)

	for i, piece := range apart(field, ";") {
		if i == 0 {
			if named := strings.Fields(piece); len(named) > 0 {
				said = strings.ToLower(named[0])
			}

			continue
		}

		name, value, _ := strings.Cut(piece, "=")
		name, order, encoded := strings.Cut(strings.ToLower(strings.TrimSpace(name)), "*")
		value = quotedSigns.Replace(strings.Trim(strings.TrimSpace(value), `"`))

		if !encoded {
			if _, there := parameters[name]; !there {
				parameters[name] = words(value)
			}

			continue
		}

		if order == "" || strings.HasSuffix(order, "*") {
			if of := strings.SplitN(value, "'", 3); len(of) == 3 && pieces[name] == nil {
				charsets[name], value = of[0], of[2]
			}

			if decoded, err := url.PathUnescape(value); err == nil {
				value = decoded
			}
		}

		pieces[name] = append(pieces[name], value...)
	}

	for name, content := range pieces {
		parameters[name] = letters(content, charsets[name], false)
	}

	return said, parameters
}

// quotedSigns are the two signs a quoted parameter writes with a backslash.
var quotedSigns = strings.NewReplacer(`\"`, `"`, `\\`, `\`)

// apart splits a field at any of the signs given, those between quotes aside -
// and with no quote counted as one where one was never closed.
func apart(field, signs string) []string {
	var (
		pieces []string
		quoted bool
		start  int
		quotes = strings.Count(field, `"`)%2 == 0
	)

	for i := range len(field) {
		switch {
		case field[i] == '"' && quotes:
			quoted = !quoted
		case !quoted && strings.IndexByte(signs, field[i]) >= 0:
			pieces = append(pieces, field[start:i])
			start = i + 1
		}
	}

	return append(pieces, field[start:])
}

// between are the parts between the boundary lines of a part that holds several.
// The last of them reaches to the end where nothing closes it: a message cut off
// on its way still says what arrived of it.
func between(content []byte, boundary string) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		if boundary == "" {
			return
		}

		delimiter, start := []byte("--"+boundary), -1

		for at := 0; ; {
			found := bytes.Index(content[at:], delimiter)
			if found < 0 {
				break
			}

			line := at + found
			at = line + len(delimiter)

			if line > 0 && content[line-1] != '\n' {
				continue
			}

			rest, _, _ := bytes.Cut(content[at:], []byte("\n"))
			next := min(at+len(rest)+1, len(content))
			last := string(bytes.TrimSpace(rest)) == "--"

			if len(bytes.TrimSpace(rest)) > 0 && !last {
				continue
			}

			if start >= 0 {
				// The line end before a boundary is the boundary's.
				if !yield(bytes.TrimSuffix(bytes.TrimSuffix(content[start:line], []byte("\n")), []byte("\r"))) {
					return
				}
			}

			if last {
				return
			}

			start, at = next, next
		}

		if start >= 0 {
			yield(content[start:])
		}
	}
}

// passage is what a part says: its words, the text they were read out of where it
// is a page, and whether it said more than a ticket keeps.
type passage struct {
	words string
	page  bool
	text  richtext.Document
	cut   bool
}

// worded is a passage with the words it says, no more of them than a ticket
// keeps.
func (p passage) worded(words string) passage {
	words, cut := shortened(words, model.MaxMailText)
	if cut {
		words += cutMark
		p.cut = true
	}

	p.words = strings.Trim(words, "\n")

	return p
}

// markup is a passage as somebody formatted it, or nothing where nobody did -
// and where it was cut, or is longer than the markup of a text may be: then its
// words are kept alone, because half a page may be formatted as nobody meant it.
func (p passage) markup() string {
	if !p.page || p.cut || p.text.Plain() {
		return ""
	}

	markup := p.text.Markup()
	if len(markup) > model.MaxMarkupLength {
		return ""
	}

	return markup
}

// unpacking is a message being taken apart: the files it brought so far, what
// was left out of it, how many parts have been looked at, how much of its pages
// has been read, and the texts in it that go by a name.
type unpacking struct {
	files []model.InboundFile
	lost  []string
	parts int
	pages int
	named []telling
}

// telling answers what a part says. It is asked once every part of the message has been
// looked at, because a page shows the pictures the message brought, and most programs
// send those after it.
type telling func() passage

// read takes a part apart that lies depth parts deep, and answers what tells what it
// says. Plain text and a page are said, unless they are sent as files - by saying so,
// or by going by a name, which mail programs give a text somebody attached
// although it is to be shown; everything else is a file.
func (u *unpacking) read(p part, depth int) telling {
	if strings.HasPrefix(p.kind, "multipart/") && depth < maxDepth {
		if said, several := u.several(p, depth); several {
			return said
		}

		p.kind = "text/plain" // nothing in it tells its parts apart
	}

	if (p.kind == "text/plain" || p.kind == "text/html") && !p.attached {
		said := func() passage { return u.said(p) }

		if p.name == "" || depth == 0 {
			return said
		}

		u.named = append(u.named, said)
	}

	u.keep(p)

	return func() passage { return passage{} }
}

// several reads the parts a part holds and answers what tells what they say, one after
// the other - or, where they are writings of the same text, what the best of them
// says; and false where the part holds none.
func (u *unpacking) several(p part, depth int) (telling, bool) {
	var (
		parts       []telling
		unshown     []part
		found       bool
		alternative = p.kind == "multipart/alternative"
	)

	for raw := range between(p.content, p.parameters["boundary"]) {
		found = true

		if u.parts++; u.parts > maxParts {
			u.lose("…")

			break
		}

		inner := partOf(raw, maxPartHeader)

		if alternative && inner.anotherWriting() {
			unshown = append(unshown, inner)

			continue
		}

		parts = append(parts, u.read(inner, depth+1))
	}

	return func() passage {
		var said []passage

		for _, tell := range parts {
			if one := tell(); one.words != "" {
				said = append(said, one)
			}
		}

		if !alternative {
			return joined(said)
		}

		if len(said) == 0 {
			for _, writing := range unshown {
				u.keep(writing)
			}
		}

		return best(said)
	}, found
}

// anotherWriting says a part is the text of the message once more, for a program
// that shows it another way - AMP, a watch, rich text of 1996 - and not
// something of its own: an invitation is, and so is what goes by a name.
func (p part) anotherWriting() bool {
	return strings.HasPrefix(p.kind, "text/") && p.name == "" && !p.attached &&
		p.kind != "text/plain" && p.kind != "text/html" && p.kind != "text/calendar"
}

// joined is what several parts say one after the other.
func joined(said []passage) passage {
	if len(said) == 1 {
		return said[0]
	}

	var (
		all   passage
		words = make([]string, 0, len(said))
		texts = make([]richtext.Document, 0, len(said))
	)

	for _, one := range said {
		words = append(words, one.words)
		all.page = all.page || one.page
		all.cut = all.cut || one.cut
	}

	if !all.page || all.cut {
		return all.worded(strings.Join(words, "\n\n"))
	}

	for _, one := range said {
		if !one.page {
			one.text = richtext.FromText(one.words)
		}

		texts = append(texts, one.text)
	}

	all.text = richtext.Join(texts...)

	return all.worded(all.text.Text())
}

// unshownPictures are words that stand for pictures and nothing else; see
// richtext.Parse.
var unshownPictures = regexp.MustCompile(`^(\[[^\[\]]*\]\s*)+$`)

// best is the writing of a text a ticket keeps: a page before the plain words
// beside it, which are written out of it or only say that there is one, and
// those before a page there is no more than the beginning of, or that shows
// pictures from elsewhere and nothing else. Of two alike it is the later,
// which RFC 2046 has the better one.
func best(said []passage) passage {
	var chosen passage

	worth := func(one passage) int {
		switch {
		case one.words == "":
			return 0
		case one.page && (one.cut || len(one.text.Pictures()) == 0 && unshownPictures.MatchString(one.words)):
			return 1
		case !one.page:
			return 2
		default:
			return 3
		}
	}

	for _, one := range said {
		if worth(one) >= worth(chosen) {
			chosen = one
		}
	}

	return chosen
}

// said is what a part that is a text says. All the pages of a message together
// are read no further than one text is, because reading one costs far more than
// letting it by.
func (u *unpacking) said(p part) passage {
	said := passage{page: p.kind == "text/html"}

	room := model.MaxMailText
	if said.page {
		room = max(0, room-u.pages)
	}

	text, cut := shortened(letters(p.carried(), p.parameters["charset"], said.page), room)
	if said.page {
		u.pages += len(text)

		// Cut within a tag, what there is of the tag would be read as words.
		if open := strings.LastIndexByte(text, '<'); cut && open > strings.LastIndexByte(text, '>') {
			text = text[:open]
		}

		said.text = richtext.Parse(text).Keeping(u.picture)
		text = said.text.Text()
	} else {
		text = strings.TrimSpace(text)
	}

	if said.cut = cut; cut {
		text += cutMark
	}

	return said.worded(text)
}

// picture answers with the name of the file a page calls by an id, where the message
// brought it.
func (u *unpacking) picture(id string) (string, bool) {
	at := slices.IndexFunc(u.files, func(file model.InboundFile) bool { return file.ContentID == id })
	if at < 0 {
		return "", false
	}

	return u.files[at].Name, true
}

// carried is what a part holds, the way it travelled undone.
func (p part) carried() []byte {
	encoding, _ := saying(p.header.Get("Content-Transfer-Encoding"))

	return carried(p.content, encoding)
}

// cutMark stands where a text was longer than a ticket keeps.
const cutMark = "\n[…]"

// shortened is a text no longer than the limit, cut between two letters, and
// whether it was. One already cut, with its mark, is not cut again.
func shortened(text string, limit int) (string, bool) {
	if len(text) <= limit+len(cutMark) {
		return text, false
	}

	end := limit
	for !utf8.RuneStart(text[end]) {
		end--
	}

	return text[:end], true
}

// unnamed is what a file is called that came without a name, by its kind, so
// that whoever opens it is asked by the program that can.
var unnamed = map[string]string{
	"application/json":        "attachment.json",
	"application/pdf":         "attachment.pdf",
	"application/xml":         "attachment.xml",
	"application/zip":         "attachment.zip",
	"image/bmp":               "attachment.bmp",
	"image/gif":               "attachment.gif",
	"image/jpeg":              "attachment.jpg",
	"image/png":               "attachment.png",
	"image/svg+xml":           "attachment.svg",
	"image/tiff":              "attachment.tif",
	"image/webp":              "attachment.webp",
	"message/delivery-status": "attachment.txt",
	"message/rfc822":          "message.eml",
	"text/calendar":           "invite.ics",
	"text/csv":                "attachment.csv",
	"text/html":               "attachment.html",
	"text/plain":              "attachment.txt",
	"text/rfc822-headers":     "attachment.txt",
	"text/vcard":              "attachment.vcf",
	"text/xml":                "attachment.xml",
}

// keep keeps a part as a file, unless it is larger than a file may be or one
// more than a message may bring - with the id the message calls it by only where it is
// a picture a text can show.
func (u *unpacking) keep(p part) {
	name := p.name
	if name == "" {
		name = unnamed[p.kind]
	}

	name = model.AttachmentName(name)

	if len(u.files) >= model.MaxMailFiles {
		u.lose(name)

		return
	}

	content := p.carried()
	if len(content) > model.MaxAttachmentBytes {
		u.lose(name)

		return
	}

	kept := model.InboundFile{Name: name, ContentType: p.kind, Content: content}
	if imaging.TypeOf(content) != "" {
		kept.ContentID = richtext.ContentID(p.header.Get("Content-ID"))
	}

	u.files = append(u.files, kept)
}

// lose notes what is left out of a message, once.
func (u *unpacking) lose(what string) {
	if !slices.Contains(u.lost, what) {
		u.lost = append(u.lost, what)
	}
}
