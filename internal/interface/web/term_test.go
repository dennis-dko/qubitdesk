package web_test

import (
	"regexp"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// One word for a team.
//
// German calls the place tickets are sorted into a Team, as the help desk
// QubitDesk follows does, where it had said Queue: an agent who knows that help
// desk looks for "Meine Teams" and "Team anlegen". A placeholder or an option's
// name keeps its technical spelling - <QBD_TICKET_Queue>, Ticket::Queue::Default
// - because that is what is typed, not what is read.
func TestOneWordForATeam(t *testing.T) {
	technical := regexp.MustCompile(`<QBD_[A-Za-z_]+>|[A-Za-z]+(?:::[A-Za-z]+)+`)
	queue := regexp.MustCompile(`\bQueues?\b`)

	for key, sentence := range i18n.Dictionary("de") {
		if queue.MatchString(technical.ReplaceAllString(sentence, "")) {
			t.Errorf("%s says Queue, where every other German sentence says Team: %s", key, sentence)
		}
	}
}

// TestOneWordForATeamInEnglish holds the English the page writes to the same
// word as the German: a team, where it had said queue. Identifiers and
// placeholders keep their spelling, as in German.
func TestOneWordForATeamInEnglish(t *testing.T) {
	technical := regexp.MustCompile(`<QBD_[A-Za-z_]+>|[A-Za-z]+(?:::[A-Za-z]+)+`)
	queue := regexp.MustCompile(`(?i)\bqueues?\b`)

	english := englishOfTheKeys(t)

	// The script's tables of English titles are looked up by a key built at run
	// time, so englishOfTheKeys does not see them.
	for _, table := range []string{"PERMISSION_TITLES", "PERMISSION_DETAILS", "PERMISSION_GROUPS",
		"MACRO_STEP_TITLES", "PLAN_EVENT_TITLES", "RECIPIENT_TITLES", "FIELD_NAMES"} {
		for key, title := range scriptWords(t, table) {
			english[table+"."+key] = title
		}
	}

	for key, sentence := range english {
		if queue.MatchString(technical.ReplaceAllString(sentence, "")) {
			t.Errorf("%s says queue in English, where every other sentence says team: %s", key, sentence)
		}
	}
}
