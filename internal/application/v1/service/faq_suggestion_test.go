package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// What somebody writes about finds the articles about it by its words: whatever
// their case and whatever stands between them, but not by the words every
// sentence is made of, nor by one of fewer than three letters. A text of nothing
// else finds nothing.
func TestArticlesAreSuggestedForWhatIsWrittenAbout(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)
	rooms := k.category(t, "Rooms", nil)

	write := func(title, body string) {
		k.article(t, command.FAQArticleCommand{CategoryID: &rooms.ID, Title: &title, Body: &body})
	}

	write("Connecting the projector", "The lamp is not on: press it.")
	write("Drucker im Flur", "Der Drucker ist nicht für alle da.")
	write("PC and TV", "What is it? An error 1603, and it is not over.")

	for about, want := range map[string][]string{
		"PROJECTOR: no picture!":           {"Connecting the projector"},
		"beamer/projector,lamp":            {"Connecting the projector"},
		"Der Drucker ist nicht erreichbar": {"Drucker im Flur"},
		"Setup ends with 1603":             {"PC and TV"},
		"The PC is not on, and it is over": nil,
		"PC TV":                            nil,
		"  ":                               nil,
		"":                                 nil,
	} {
		suggested, err := k.faq.Suggestions(ctx, about)
		if err != nil {
			t.Fatalf("%q: %v", about, err)
		}

		var titles []string
		for _, suggestion := range suggested {
			titles = append(titles, suggestion.Title)
		}

		if !slices.Equal(titles, want) {
			t.Errorf("%q was answered with %q, want %q", about, titles, want)
		}
	}
}

// A long text is asked about by its first words, each once, so that a mail
// pasted into the question asks the database for no more than a title does.
func TestALongTextIsAskedAboutByItsFirstWords(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)
	rooms := k.category(t, "Rooms", nil)

	k.article(t, command.FAQArticleCommand{CategoryID: &rooms.ID, Title: ptr("Projector"), Body: ptr("Press it.")})

	numbered := func(n int) string {
		words := make([]string, 0, n)
		for place := range n {
			words = append(words, "word"+strings.Repeat("x", place+1))
		}

		return strings.Join(words, " ")
	}

	for says, asked := range map[string]struct {
		about string
		want  int
	}{
		"among the first":   {numbered(model.MaxSuggestionWords-1) + " projector", 1},
		"after the last":    {numbered(model.MaxSuggestionWords) + " projector", 0},
		"after one said on": {strings.Repeat("again7 ", model.MaxSuggestionWords+1) + "projector", 1},
	} {
		if suggested, err := k.faq.Suggestions(ctx, asked.about); err != nil || len(suggested) != asked.want {
			t.Errorf("%s: %d suggested, %v; want %d", says, len(suggested), err, asked.want)
		}
	}
}
