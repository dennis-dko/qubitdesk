package service_test

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// An owner away today is passed over by a notification that does not tell the
// absent, and the colleague covering for them is told in their place - in the
// colleague's language, saying for whom; one that tells the absent too tells
// both. An absence still ahead changes nothing, and one without a substitute
// tells nobody in the owner's place.
func TestAnAbsentAgentIsCoveredByTheirSubstitute(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "Printer")

	if _, err := n.tickets.UpdateTicket(ctx, n.admin, printer.ID, command.UpdateTicketCommand{
		OwnerID: &n.agentUser.ID,
	}); err != nil {
		t.Fatal(err)
	}

	despite := true

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Answered"), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{"AgentOwner"},
	})
	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Answered anyway"), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{"AgentOwner"},
		DespiteOutOfOffice: &despite,
	})

	// answer is what one more answer tells: told lists each account's oldest
	// first, so the lines that were there before come first in each account's.
	answer := func() []string {
		t.Helper()

		before := map[string]int{}
		for _, line := range n.told(t) {
			before[line]++
		}

		if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{
			Body: ptr("Toner ordered."),
		}); err != nil {
			t.Fatal(err)
		}

		var fresh []string

		for _, line := range n.told(t) {
			if before[line] > 0 {
				before[line]--

				continue
			}

			fresh = append(fresh, line)
		}

		return fresh
	}

	today := model.CalendarDay(*n.clock)
	away := func(start, end int, substitute *uint) {
		t.Helper()

		if err := n.users.SetOutOfOffice(ctx, n.agentUser.ID, &model.OutOfOffice{
			Start: today.AddDate(0, 0, start), End: today.AddDate(0, 0, end), SubstituteID: substitute,
		}); err != nil {
			t.Fatal(err)
		}
	}

	away(0, 2, &n.bob.ID)

	if told := answer(); !slices.Equal(told, []string{
		"Agnes Agent: Answered anyway", "Bob Agent: Answered", "Bob Agent: Answered anyway",
	}) {
		t.Fatalf("an answer while Agnes is away told %v; want her only where told despite it, and Bob both", told)
	}

	mine, _, err := n.notifications.Mine(ctx, &service.Principal{User: n.bob})
	if err != nil {
		t.Fatal(err)
	}

	if len(mine) == 0 || !strings.HasPrefix(mine[0].Body, "Du vertrittst Agnes Agent.\n\n") {
		t.Errorf("Bob's notification reads %q; want it to say in German whom he covers for", mine[0].Body)
	}

	away(1, 3, &n.bob.ID)

	if told := answer(); !slices.Equal(told, []string{"Agnes Agent: Answered", "Agnes Agent: Answered anyway"}) {
		t.Errorf("an answer before Agnes's absence begins told %v; want her alone, as before", told)
	}

	away(0, 0, nil)

	if told := answer(); !slices.Equal(told, []string{"Agnes Agent: Answered anyway"}) {
		t.Errorf("an answer while Agnes is away with nobody covering told %v; want only what tells the absent", told)
	}
}

// A colleague is told once however they come to be told - covering for an
// absent owner and watching the ticket in their own right - and then in their
// own right; and a substitute who cannot read the ticket is not told about it.
func TestASubstituteIsToldOnceAndOnlyWhatTheyMayRead(t *testing.T) {
	ctx := context.Background()
	n := newNotifying(t)
	printer := n.open(t, n.admin, n.desk, "Printer")

	if _, err := n.tickets.UpdateTicket(ctx, n.admin, printer.ID, command.UpdateTicketCommand{
		OwnerID: &n.agentUser.ID,
	}); err != nil {
		t.Fatal(err)
	}

	if err := n.repo.SetWatching(ctx, printer.ID, n.bob.ID, true); err != nil {
		t.Fatal(err)
	}

	n.define(t, command.NotificationDefinitionCommand{
		Name: ptr("Answered"), Events: &[]string{"ArticleCreate"}, Recipients: &[]string{"AgentOwner", "AgentWatcher"},
	})

	today := model.CalendarDay(*n.clock)

	if err := n.users.SetOutOfOffice(ctx, n.agentUser.ID,
		&model.OutOfOffice{Start: today, End: today, SubstituteID: &n.bob.ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{Body: ptr("Toner ordered.")}); err != nil {
		t.Fatal(err)
	}

	if told := n.told(t); !slices.Equal(told, []string{"Bob Agent: Answered"}) {
		t.Fatalf("an answer told %v; want Bob once", told)
	}

	mine, _, err := n.notifications.Mine(ctx, &service.Principal{User: n.bob})
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(mine[0].Body, "vertrittst") {
		t.Errorf("Bob, watching in his own right, was told as a substitute: %q", mine[0].Body)
	}

	if err := n.repo.SetWatching(ctx, printer.ID, n.bob.ID, false); err != nil {
		t.Fatal(err)
	}

	if err := n.users.SetOutOfOffice(ctx, n.agentUser.ID,
		&model.OutOfOffice{Start: today, End: today, SubstituteID: &n.customer.ID}); err != nil {
		t.Fatal(err)
	}

	if _, err := n.tickets.AddArticle(ctx, n.admin, printer.ID, command.AddArticleCommand{Body: ptr("Toner here.")}); err != nil {
		t.Fatal(err)
	}

	if told := n.told(t); len(told) != 1 {
		t.Errorf("covered by a customer, who cannot read the ticket, an answer told %v; want nobody new", told)
	}
}

// The notifications write their own words to a substitute under substitute.,
// and every language has them - and nothing else under substitute., which
// nothing would read.
func TestTheSubstitutesWordsAreInEveryDictionary(t *testing.T) {
	written := map[string]bool{}
	pattern := regexp.MustCompile(`"(substitute\.[A-Za-z]+)"`)

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		source, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}

		for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
			written[match[1]] = true
		}
	}

	if len(written) == 0 {
		t.Fatal("no words for a substitute found in the service; this test is reading nothing")
	}

	for _, language := range i18n.Languages()[1:] {
		words := i18n.Dictionary(language)

		for key := range written {
			if words[key] == "" {
				t.Errorf("the notifications write %s and %s has no words for it", key, language)
			}
		}

		for key := range words {
			if strings.HasPrefix(key, "substitute.") && !written[key] {
				t.Errorf("%s has %s, which the notifications no longer write", language, key)
			}
		}
	}
}
