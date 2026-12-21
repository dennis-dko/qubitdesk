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
