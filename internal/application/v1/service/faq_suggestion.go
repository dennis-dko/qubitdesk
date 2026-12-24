package service

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// Suggestions is the articles about what somebody writes about - a ticket's
// title, the subject of a message - as far as its words say: those still offered
// that hold any of them, the one that says most of them first.
func (s *FAQApplicationService) Suggestions(ctx context.Context, about string) ([]*model.FAQSuggestion, error) {
	return s.articles.Suggest(ctx, tellingWords(about), model.MaxFAQSuggestions)
}

// tellingWords are the words of a text that say what it is about, in lower case,
// each once and at most model.MaxSuggestionWords of them: its runs of letters
// and digits of three and more, but for the fillers.
func tellingWords(text string) []string {
	var words []string

	for word := range strings.FieldsFuncSeq(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if utf8.RuneCountInString(word) < 3 || i18n.Filler(word) || slices.Contains(words, word) {
			continue
		}

		if words = append(words, word); len(words) == model.MaxSuggestionWords {
			break
		}
	}

	return words
}
