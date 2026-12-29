package service

import (
	"regexp"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MaxSearchWords bounds the words one search looks for. Chosen rather than
// derived: every word is looked for in every record the caller reaches, and a
// dozen words is a sentence rather than a search.
const MaxSearchWords = 10

// maxSearchText bounds the text a search is given, as the search fields do.
const maxSearchText = 255

// searchedWords are the words of a text records are searched for. One that is
// longer or has more of them than one search takes is refused, by the parameter
// that asked for it.
func searchedWords(parameter, text string) ([]string, error) {
	words := strings.Fields(text)
	if len(words) > MaxSearchWords || len(text) > maxSearchText {
		return nil, apperror.InvalidFields(parameter)
	}

	return words, nil
}

// unhooked is a text records are searched for with a number in it as a record
// keeps it: without the word the screen, a mail's subject or a label writes before
// one - "A#00000012", "[Ticket#2026122900000012]" - so that a number copied from
// any of them finds its record. A hook is the installation's word; see hookedNumber.
func unhooked(text string, hooks ...string) string {
	for _, hook := range hooks {
		if hook = strings.TrimSpace(hook); hook == "" {
			continue
		}

		pattern, err := regexp.Compile(`(?i)(?:^|[\s\[])` + regexp.QuoteMeta(hook) + `\s*(\d+)\]?`)
		if err == nil {
			text = pattern.ReplaceAllString(text, " $1")
		}
	}

	return text
}
