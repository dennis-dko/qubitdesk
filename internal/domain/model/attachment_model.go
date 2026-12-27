package model

import (
	"mime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxAttachmentBytes is the largest file an article may carry. A file is kept in
// the database whole and read back whole, so it is bounded where it is kept,
// whichever road it arrived by - an upload now, a mail later.
const MaxAttachmentBytes = 20 << 20

// MaxArticleFilesBytes is the most the files written with one article may hold
// together: as much as a message carrying them all still stays within
// MaxMailBytes, because base64 makes four bytes of every three. How many there
// may be is MaxMailFiles, the most a message brings in.
const MaxArticleFilesBytes = MaxMailBytes / 4 * 3

// MaxAttachmentNameLength covers attachments.filename and content_type, both
// VARCHAR(255).
const MaxAttachmentNameLength = 255

// Attachment is a file that came with an article, kept in the database beside
// it. Content is read only when the file itself is asked for; a listing carries
// the rest. TicketID is the article's ticket, which is how a file is reached.
type Attachment struct {
	ID          uint
	ArticleID   uint
	TicketID    uint
	Filename    string
	ContentType string
	Size        int

	// ContentID is what the article's text calls the file by where it is a picture
	// standing in the text, and empty for one that came beside it.
	ContentID string

	Content []byte
}

// FilesBeside are the files an article is written with that stand beside its text. A
// picture standing in the text is part of what the article says, so the history does
// not name it.
func (a *Article) FilesBeside() []*Attachment {
	return slices.DeleteFunc(slices.Clone(a.Files), func(file *Attachment) bool { return file.ContentID != "" })
}

// AttachmentName is the name a file is kept under: the last part of what was
// sent, without a folder a client put in front of it or anything unprintable,
// bounded to its column, and "attachment" where nothing is left of it. A sign that
// turns the letters after it round goes as well: with one in it, a program sent as
// "invoice", the sign and "fdp.exe" reads as "invoiceexe.pdf" wherever it is listed.
func AttachmentName(sent string) string {
	name := sent[strings.LastIndexAny(sent, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}

		return r
	}, name))

	if utf8.RuneCountInString(name) > MaxAttachmentNameLength {
		name = string([]rune(name)[:MaxAttachmentNameLength])
	}

	if name == "" || name == "." || name == ".." {
		return "attachment"
	}

	return name
}

// AttachmentType is the media type a file is kept under: the one sent if it
// reads as one, without its parameters, and otherwise plain bytes. It is what
// the file is called and never how it is served, because a page or a script
// served from this origin would run as this application.
func AttachmentType(sent string) string {
	media, _, err := mime.ParseMediaType(sent)
	if err != nil || !strings.Contains(media, "/") || len(media) > MaxAttachmentNameLength {
		return "application/octet-stream"
	}

	return media
}
