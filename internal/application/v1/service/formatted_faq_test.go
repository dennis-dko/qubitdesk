package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An article of the knowledge base is kept as it was formatted beside its words:
// a change that is about something else leaves both, new words take the old
// ones' formatting with them, and a search reads the words and not the markup.
func TestAnArticleOfTheKnowledgeBaseIsKeptAsItWasFormatted(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)
	printers := k.category(t, "Printers", nil)

	written := k.article(t, command.FAQArticleCommand{
		CategoryID: &printers.ID, Title: ptr("Toner"), BodyHTML: ptr(`<p onclick="x()">Shake the <b>cartridge</b>.</p>`),
	})

	for words, want := range map[string]int{"shake the cartridge": 1, "strong": 0} {
		if found, _, err := k.faq.List(ctx, k.reader, service.FAQListFilter{Search: words}); err != nil || len(found) != want {
			t.Errorf("searching for %q found %d, %v; want %d", words, len(found), err, want)
		}
	}

	renamed, err := k.faq.UpdateArticle(ctx, k.writer, written.ID, command.FAQArticleCommand{Title: ptr("Smudged")})
	if err != nil {
		t.Fatal(err)
	}

	reworded, err := k.faq.UpdateArticle(ctx, k.writer, written.ID, command.FAQArticleCommand{Body: ptr(" Order another. ")})
	if err != nil {
		t.Fatal(err)
	}

	for _, kept := range []struct {
		when          string
		article       *model.FAQArticle
		words, markup string
	}{
		{"written", written, "Shake the cartridge.", "<p>Shake the <strong>cartridge</strong>.</p>"},
		{"given another title", renamed, "Shake the cartridge.", "<p>Shake the <strong>cartridge</strong>.</p>"},
		{"given other words", reworded, "Order another.", ""},
	} {
		if kept.article.Body != kept.words || kept.article.BodyHTML != kept.markup {
			t.Errorf("%s, the article says %q and %q\nwant %q and %q",
				kept.when, kept.article.Body, kept.article.BodyHTML, kept.words, kept.markup)
		}
	}
}

// A formatted article that could not be kept is refused by the field at fault:
// its words where it says nothing or too much, its markup where the words beside
// it are another text's - written anew as well as changed.
func TestAFormattedArticleThatCouldNotBeKeptIsRefused(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)
	printers := k.category(t, "Printers", nil)
	toner := k.article(t, command.FAQArticleCommand{CategoryID: &printers.ID, Title: ptr("Toner"), Body: ptr("Shake it.")})

	for name, refused := range map[string]struct {
		words, markup *string
		field         string
	}{
		"nothing in it":        {nil, ptr("<p><br></p>"), "body"},
		"nothing sent as text": {nil, ptr(""), "body"},
		"too many words":       {nil, ptr("<b>" + strings.Repeat("a", model.MaxFAQBodyLength+1) + "</b>"), "body"},
		"words of another":     {ptr("Bye"), ptr("<b>Hello</b>"), "bodyHtml"},
	} {
		sent := command.FAQArticleCommand{
			CategoryID: &printers.ID, Title: ptr("Paper"), Body: refused.words, BodyHTML: refused.markup,
		}

		_, anew := k.faq.CreateArticle(ctx, k.writer, sent)
		answers := map[string]error{"written anew": anew}

		// An empty markup takes a kept article's formatting away and leaves its
		// words, which is an article still.
		if refused.words != nil || *refused.markup != "" {
			_, answers["changed"] = k.faq.UpdateArticle(ctx, k.writer, toner.ID, sent)
		}

		for how, err := range answers {
			if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != refused.field {
				t.Errorf("an article with %s, %s, was answered %v; want %s refused", name, how, err, refused.field)
			}
		}
	}

	if kept, err := k.faq.Article(ctx, k.writer, toner.ID); err != nil || kept.Title != "Toner" || kept.Body != "Shake it." {
		t.Errorf("a refused change left %+v (%v), want the article as it was", kept, err)
	}
}
