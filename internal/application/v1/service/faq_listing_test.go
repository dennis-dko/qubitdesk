package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// A category is asked for with everything filed below it, as its line in the tree
// counts it, and a category there is not holds nothing. Its writers are shown what
// is retired and may leave it out; whoever only reads is never shown it, asked for
// or not. What is counted is what is listed.
func TestAListingAsksForACategoryWithEverythingBelowIt(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)

	hardware := k.category(t, "Hardware", nil)
	printers := k.category(t, "Printers", &hardware.ID)
	laser := k.category(t, "Laser", &printers.ID)
	network := k.category(t, "Network", nil)

	for title, category := range map[string]*model.FAQCategory{
		"Desk": hardware, "Jam": printers, "Toner": laser, "VPN": network,
	} {
		k.article(t, command.FAQArticleCommand{Title: ptr(title), Body: ptr("How to."), CategoryID: &category.ID})
	}

	drum := k.article(t, command.FAQArticleCommand{Title: ptr("Drum"), Body: ptr("Gone."), CategoryID: &laser.ID, Valid: ptr(false)})

	expect := func(says string, caller *service.Principal, filter service.FAQListFilter, want ...string) {
		t.Helper()

		filter.Sort = repository.FAQSort{By: repository.FAQByTitle, Ascending: true}

		listed, total, err := k.faq.List(ctx, caller, filter)
		if err != nil {
			t.Fatalf("%s: %v", says, err)
		}

		titles := make([]string, 0, len(listed))
		for _, article := range listed {
			titles = append(titles, article.Title)
		}

		if !slices.Equal(titles, want) || total != uint(len(want)) {
			t.Errorf("%s lists %q of %d, want %q", says, titles, total, want)
		}

		counts, err := k.faq.Breakdown(ctx, caller, filter)
		if err != nil {
			t.Fatalf("%s, counted: %v", says, err)
		}

		var counted uint
		for _, count := range counts {
			counted += count.Articles
		}

		if counted != uint(len(want)) {
			t.Errorf("%s are counted as %d, want %d: %+v", says, counted, len(want), counts)
		}
	}

	expect("everything, for a writer", k.writer, service.FAQListFilter{}, "Desk", "Drum", "Jam", "Toner", "VPN")
	expect("what is still offered, for a writer", k.writer, service.FAQListFilter{Valid: true}, "Desk", "Jam", "Toner", "VPN")
	expect("everything, for a reader", k.reader, service.FAQListFilter{}, "Desk", "Jam", "Toner", "VPN")
	expect("the hardware, two levels down", k.reader, service.FAQListFilter{CategoryID: hardware.ID}, "Desk", "Jam", "Toner")
	expect("the printers", k.writer, service.FAQListFilter{CategoryID: printers.ID}, "Drum", "Jam", "Toner")
	expect("the lowest category", k.reader, service.FAQListFilter{CategoryID: laser.ID}, "Toner")
	expect("a category there is not", k.reader, service.FAQListFilter{CategoryID: 99})
	expect("a retired one by its id, for a writer", k.writer, service.FAQListFilter{IDs: []uint{drum.ID}}, "Drum")
	expect("a retired one by its id, for a reader", k.reader, service.FAQListFilter{IDs: []uint{drum.ID}})
}

// An article is found by its number, with the installation's word before it as the
// screen writes it or without, and listed by its category's name as its reader
// looks one up. What a listing cannot be asked for is refused by the name it was
// asked by.
func TestAListingOfArticlesIsAskedForInItsReadersWords(t *testing.T) {
	ctx := context.Background()
	k := newKnowledge(t)

	k.reader.User.Language = model.LanguageGerman

	var ids []uint

	for _, name := range []string{"Zubehör", "Äußeres", "Bildschirm"} {
		category := k.category(t, name, nil)
		ids = append(ids, k.article(t, command.FAQArticleCommand{
			Title: ptr("About " + name), Body: ptr("How to."), CategoryID: &category.ID,
		}).ID)
	}

	titles := func(filter service.FAQListFilter) []string {
		t.Helper()

		listed, _, err := k.faq.List(ctx, k.reader, filter)
		if err != nil {
			t.Fatalf("%+v: %v", filter, err)
		}

		found := make([]string, 0, len(listed))
		for _, article := range listed {
			found = append(found, article.Title)
		}

		return found
	}

	for _, search := range []string{
		"FAQ#" + model.FAQNumber(ids[1]), "faq#" + model.FAQNumber(ids[1]) + " about", model.FAQNumber(ids[1]),
	} {
		if got := titles(service.FAQListFilter{Search: search}); !slices.Equal(got, []string{"About Äußeres"}) {
			t.Errorf("searching for %q finds %q", search, got)
		}
	}

	if got, want := titles(service.FAQListFilter{Sort: repository.FAQSort{By: repository.FAQByCategory, Ascending: true}}),
		[]string{"About Äußeres", "About Bildschirm", "About Zubehör"}; !slices.Equal(got, want) {
		t.Errorf("by category come %q, want %q", got, want)
	}

	if got := titles(service.FAQListFilter{Limit: 2, Page: 2}); len(got) != 1 {
		t.Errorf("the second page of two holds %q, want the third article alone", got)
	}

	for says, filter := range map[string]service.FAQListFilter{
		"limit": {Limit: service.MaxTicketPage + 1}, "page": {Page: -1}, "sort": {Sort: repository.FAQSort{By: "colour"}},
		"q": {Search: strings.Repeat("word ", service.MaxSearchWords+1)},
	} {
		_, _, err := k.faq.List(ctx, k.reader, filter)
		invalidFields(t, err, says)

		_, _, err = k.faq.Published(ctx, service.Anybody, filter)
		invalidFields(t, err, says)
	}
}
