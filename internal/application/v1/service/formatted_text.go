package service

import (
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// writtenText is a text a request writes, as it is kept: its words and, where
// somebody formatted it, its markup. Either is nil where the request leaves what
// there is.
type writtenText struct {
	words  *string
	markup *string

	// pictures are the ids the markup calls the pictures standing in it by.
	pictures []string
}

// readText reads what a request sends for the text it calls field: its words,
// its markup - which it calls field and "Html" - or both, and answers what of it
// cannot be kept.
//
// Markup is written anew from what it says and never kept as it came, and the
// words are read out of it. Words sent beside it have to be the same ones: kept,
// one of the two would be a text nobody was shown. Words alone take away the
// formatting there was, which was another text's, and markup sent empty takes
// away nothing else.
//
// files are what the text came with: a picture stands in it where one of them is
// called by its id, under the file's name where nobody said what it shows. Every other
// one is said in its words, as each is in a text that has no files.
func readText(field string, words, markup *string, longest int, files ...*model.Attachment) (writtenText, []string) {
	var (
		text writtenText
		said string
	)

	if strings.TrimSpace(valueOf(markup)) == "" {
		if words == nil && markup == nil {
			return text, nil
		}

		text.markup = new(string)

		if words == nil {
			return text, nil
		}

		said = strings.TrimSpace(*words)
	} else {
		if len(*markup) > model.MaxMarkupLength {
			return text, []string{field + "Html"}
		}

		document := richtext.Parse(*markup).Keeping(func(id string) (string, bool) {
			at := slices.IndexFunc(files, func(file *model.Attachment) bool { return file.ContentID == id })
			if at < 0 {
				return "", false
			}

			return files[at].Filename, true
		})

		said, text.pictures = document.Text(), document.Pictures()

		if words != nil && strings.Join(strings.Fields(*words), " ") != strings.Join(strings.Fields(said), " ") {
			return text, []string{field + "Html"}
		}

		text.markup = new(string)

		if !document.Plain() {
			*text.markup = document.Markup()
		}

		// Written anew it may be longer than it came, and what is kept has to be
		// a text that can be sent back.
		if len(*text.markup) > model.MaxMarkupLength {
			return writtenText{}, []string{field + "Html"}
		}
	}

	if model.TooLong(said, longest) {
		return writtenText{}, []string{field}
	}

	text.words = &said

	return text, nil
}

// readWhole reads a text sent whole rather than as a change of one: what is left out
// of it is sent empty, so that no words beside markup are not other words than its.
func readWhole(field, words, markup string, longest int) (readWords, readMarkup string, refused []string) {
	said := &words
	if strings.TrimSpace(words) == "" {
		said = nil
	}

	text, refused := readText(field, said, &markup, longest)

	return valueOf(text.words), valueOf(text.markup), refused
}

// picturesOf is what a text's markup calls its pictures by, asked before the files it
// comes with are known. Markup longer than any may be names none: the text is refused for
// it where it is read, and that bound is there so that nobody has it parsed.
func picturesOf(markup *string) []string {
	if len(valueOf(markup)) > model.MaxMarkupLength {
		return nil
	}

	return richtext.Parse(valueOf(markup)).Pictures()
}

// into writes the text over the one kept in words and markup.
func (t writtenText) into(words, markup *string) {
	if t.words != nil {
		*words = *t.words
	}

	if t.markup != nil {
		*markup = *t.markup
	}
}

// introducedText is a text with words of the application's above it, in its
// words and in its markup alike.
func introducedText(introduction, words, markup string) (introducedWords, introducedMarkup string) {
	if markup == "" {
		return introduction + "\n\n" + words, ""
	}

	introduced := richtext.Join(richtext.FromText(introduction), richtext.Parse(markup))

	return introduced.Text(), introduced.Markup()
}

// notedText is a text with a note of the application's under it, in its words
// and in its markup alike.
func notedText(words, markup, note string) (notedWords, notedMarkup string) {
	if markup == "" {
		return strings.TrimSpace(words + "\n\n" + note), ""
	}

	noted := richtext.Join(richtext.Parse(markup), richtext.FromText(note))

	return noted.Text(), noted.Markup()
}

// filledText is a text with fill applied to what it says, in its words and in
// its markup alike, so that both go on saying the same.
func filledText(words, markup string, fill func(string) string) (filledWords, filledMarkup string) {
	if markup == "" {
		return fill(words), ""
	}

	filled := richtext.Parse(markup).Fill(fill)

	return filled.Text(), filled.Markup()
}
