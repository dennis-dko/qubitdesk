package service

import (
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
func readText(field string, words, markup *string, longest int) (writtenText, []string) {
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

		document, err := richtext.Parse(*markup)
		if err != nil {
			return text, []string{field + "Html"}
		}

		said = strings.TrimSpace(document.Text())

		if words != nil && strings.Join(strings.Fields(*words), " ") != strings.Join(strings.Fields(said), " ") {
			return text, []string{field + "Html"}
		}

		text.markup = new(string)

		if !document.Plain() {
			*text.markup = document.Markup()
		}
	}

	if model.TooLong(said, longest) {
		return writtenText{}, []string{field}
	}

	text.words = &said

	return text, nil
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

// filledText is a text with fill applied to what it says, in its words and in
// its markup alike, so that both go on saying the same.
func filledText(words, markup string, fill func(string) string) (filledWords, filledMarkup string) {
	if markup == "" {
		return fill(words), ""
	}

	// What is kept was written by richtext, which reads all it writes. A text
	// somebody else put into the database is worth its words all the same.
	document, err := richtext.Parse(markup)
	if err != nil {
		return fill(words), ""
	}

	filled := document.Fill(fill)

	return filled.Text(), filled.Markup()
}
