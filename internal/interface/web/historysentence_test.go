package web_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// Every kind of thing that happens to a ticket is shown as a sentence, as is every
// way an article is written, and the screen has no sentence for a kind the server
// never writes.
//
// The history is drawn from tables of its own, by the event each line carries and
// the way an article was written; one the tables do not know is shown as it is,
// which is how a code would come to stand in the middle of a German screen.
func TestEveryTicketHistoryEventHasItsSentence(t *testing.T) {
	var events, ways []string
	for _, event := range model.HistoryEvents() {
		events = append(events, string(event))
	}

	for _, channel := range model.Channels() {
		ways = append(ways, string(channel))
	}

	for table, written := range map[string][]string{"HISTORY_SENTENCES": events, "WRITTEN_SENTENCES": ways} {
		worded := sentencesOf(t, table)

		for _, value := range written {
			if !slices.Contains(worded, value) {
				t.Errorf("the server writes %q into a ticket's history and %s has no sentence for it", value, table)
			}
		}

		for _, value := range worded {
			if !slices.Contains(written, value) {
				t.Errorf("%s has a sentence for %q, which the server never writes into a history", table, value)
			}
		}
	}
}

// sentencesOf reads what a table of the page's sentences has one for.
func sentencesOf(t *testing.T, table string) []string {
	t.Helper()

	sentences := regexp.MustCompile(`(?s)const ` + table + ` = \{(.*?)\n\};`).FindStringSubmatch(pageScript(t))
	if sentences == nil {
		t.Fatalf("app.js has no %s; this test is reading nothing", table)
	}

	var worded []string
	for _, match := range regexp.MustCompile(`(?m)^\s*([a-z]+): \((?:entry)?\) =>`).FindAllStringSubmatch(sentences[1], -1) {
		worded = append(worded, match[1])
	}

	return worded
}
