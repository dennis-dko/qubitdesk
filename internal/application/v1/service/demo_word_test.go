package service

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/richtext"
)

// Everything the demo writes is in every dictionary, under demo., and nothing
// there is a word the demo no longer writes.
//
// The demo is written in the language the installer was read in, from the one
// dictionary every part of the application reads; its English stands beside the
// code. A text missing from a dictionary would be written in English into an
// installation set up in another language, which nothing else would notice.
func TestTheDemosWordsAreInEveryDictionary(t *testing.T) {
	written := map[string]bool{}

	for _, word := range demoWords() {
		if !strings.HasPrefix(word.key, "demo.") || word.english == "" {
			t.Errorf("the demo writes %q under %q, which is no word of the demo's", word.english, word.key)
		}

		if written[word.key] {
			t.Errorf("the demo writes two texts under %s", word.key)
		}

		written[word.key] = true
	}

	for _, language := range i18n.Languages()[1:] {
		words := i18n.Dictionary(language)

		for key := range written {
			if words[key] == "" {
				t.Errorf("the demo writes %s and %s has no words for it", key, language)
			}
		}

		for key := range words {
			if strings.HasPrefix(key, "demo.") && !written[key] {
				t.Errorf("%s has %s, which the demo no longer writes", language, key)
			}
		}
	}

	if got := demoTickets[0].title.in(i18n.For("de")); got != "Der Drucker im zweiten Stock druckt leere Seiten" {
		t.Errorf("the first demo ticket's German title reads %q", got)
	}
}

// Everything the demo dates has passed by the time it runs, a ticket's steps
// come after it was opened and in the order they are written, and only a step
// into a waiting state waits - which is what lets the ticket service take each
// of them as the moment it happened.
func TestTheDemosTimelineHasPassed(t *testing.T) {
	contacts := map[string]bool{}

	for _, o := range demoOrganisations {
		for _, person := range o.contacts {
			contacts[person.name] = true
		}
	}

	for _, ticket := range demoTickets {
		if ticket.opened <= 0 {
			t.Errorf("%s is opened %v before the demo runs, which is not before it", ticket.title.key, ticket.opened)
		}

		if !contacts[ticket.contact] {
			t.Errorf("%s is for %q, whom no demo organisation has", ticket.title.key, ticket.contact)
		}

		last := ticket.opened

		for _, step := range ticket.steps {
			if step.ago <= 0 || step.ago >= last {
				t.Errorf("a step of %s is %v before the demo, after %v: out of order or not in the past",
					ticket.title.key, step.ago, last)
			}

			if waits := strings.HasPrefix(step.state, "pending"); waits != (step.waitFor > 0) {
				t.Errorf("a step of %s puts the ticket into %q waiting %v", ticket.title.key, step.state, step.waitFor)
			}

			last = step.ago
		}
	}

	for _, mail := range demoMails {
		if !contacts[mail.contact] {
			t.Errorf("%s is from %q, whom no demo organisation has", mail.subject.key, mail.contact)
		}

		if mail.answers == "" {
			continue
		}

		at := slices.IndexFunc(demoTickets, func(ticket demoTicket) bool { return ticket.title.key == mail.answers })
		if at < 0 {
			t.Errorf("%s answers %s, which is no demo ticket", mail.subject.key, mail.answers)
		} else if demoTickets[at].contact != mail.contact {
			t.Errorf("%s answers the ticket of %q, written by %q", mail.subject.key, demoTickets[at].contact, mail.contact)
		}
	}
}

// What the demo formats is formatted alike in every language, with the same
// placeholders in it. One written bare is an element nobody knows, and gone.
func TestWhatTheDemoFormatsIsFormattedAlikeInEveryLanguage(t *testing.T) {
	var formatted []demoText

	for _, article := range demoArticles {
		formatted = append(formatted, article.body)
	}

	for _, template := range demoTemplates {
		formatted = append(formatted, template.body)
	}

	element, placeholder := regexp.MustCompile(`</?[a-z0-9]+`), regexp.MustCompile(`<QBD_\w+>`)

	for _, text := range formatted {
		english := richtext.Parse(text.english)

		if english.Plain() {
			t.Errorf("%s is written as markup and formats nothing", text.key)
		}

		for _, language := range i18n.Languages() {
			written := text.in(i18n.For(language))
			read := richtext.Parse(written)
			named := placeholder.FindAllString(read.Text(), -1)

			if got, want := element.FindAllString(read.Markup(), -1), element.FindAllString(english.Markup(), -1); !slices.Equal(got, want) {
				t.Errorf("%s is formatted in %s as %v, and in English as %v", text.key, language, got, want)
			}

			if len(named) != strings.Count(written, "QBD_") || !slices.Equal(named, placeholder.FindAllString(english.Text(), -1)) {
				t.Errorf("%s names %v in %s, which is written %s", text.key, named, language, written)
			}
		}
	}
}
