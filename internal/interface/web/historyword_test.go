package web_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every kind of thing that happens to a ticket has its words in the list that shows
// it, as has every way an article is written, and the page has none for a kind the
// server never writes.
//
// The words are kept in tables of the page's own, by the event an entry carries and
// the way an article was written; one the tables do not know is shown as it is,
// which is how a code would come to stand in the middle of a German screen.
func TestEveryTicketHistoryEventHasItsWords(t *testing.T) {
	var events, ways []string
	for _, event := range model.HistoryEvents() {
		events = append(events, string(event))
	}

	for _, channel := range model.Channels() {
		ways = append(ways, string(channel))
	}

	for table, written := range map[string][]string{"HISTORY_WORDS": events, "WRITTEN_WORDS": ways} {
		worded := wordedIn(t, table)

		for _, value := range written {
			if !slices.Contains(worded, value) {
				t.Errorf("the server writes %q into a ticket's history and %s has no words for it", value, table)
			}
		}

		for _, value := range worded {
			if !slices.Contains(written, value) {
				t.Errorf("%s has words for %q, which the server never writes into a history", table, value)
			}
		}
	}

	for _, table := range []string{"HISTORY_VALUES", "HISTORY_NOTHING", "HISTORY_ADDED"} {
		for _, value := range wordedIn(t, table) {
			if !slices.Contains(events, value) {
				t.Errorf("%s says what an entry of %q holds, which the server never writes into a history", table, value)
			}
		}
	}
}

// wordedIn reads what a table of the page's words has one for.
func wordedIn(t *testing.T, table string) []string {
	t.Helper()

	words := regexp.MustCompile(`(?s)const ` + table + ` = \{(.*?)\n\};`).FindStringSubmatch(pageScript(t))
	if words == nil {
		t.Fatalf("the page has no %s; this test is reading nothing", table)
	}

	var worded []string
	for _, match := range regexp.MustCompile(`(?m)^\s*([a-z]+): \([a-z, ]*\) =>`).FindAllStringSubmatch(words[1], -1) {
		worded = append(worded, match[1])
	}

	if len(worded) == 0 {
		t.Fatalf("%s names nothing this test can read", table)
	}

	return worded
}
