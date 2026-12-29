package service

import (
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
