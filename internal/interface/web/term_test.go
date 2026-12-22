package web_test

import (
	"regexp"
	"strings"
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

// One word for each thing the mail is set up with.
//
// German called the filters a message meets E-Mail-Filter in the right that
// sets them up and Mail-Filter on their own card, and the addresses a team sends
// from E-Mail-Adressen over the card and Systemadresse on every button and
// message of it. The help desk QubitDesk follows says E-Mail-Filter and
// E-Mail-Adresse, so a compound begins with E-Mail wherever it is written.
func TestOneWordForWhatTheMailIsSetUpWith(t *testing.T) {
	other := regexp.MustCompile(`\bMail-[A-Z]\w*|\bMail(?:adresse|filter)\w*|\bSystemadresse\w*`)

	for key, sentence := range i18n.Dictionary("de") {
		if said := other.FindString(strings.ReplaceAll(sentence, "E-Mail", "")); said != "" {
			t.Errorf("%s says %s, where the other German sentences say E-Mail-Filter and E-Mail-Adresse: %s",
				key, said, sentence)
		}
	}
}

// TestOneWordForATextModule holds the English the page writes and the
// description of the API to the word the right that sets them up says, and the
// German with it: a text module, where the card, its form and every message
// said answer template. The choice in a ticket is held to the card's word in
// both languages, because that is where an agent looks for what the card keeps.
func TestOneWordForATextModule(t *testing.T) {
	other := regexp.MustCompile(`(?i)\b(?:answer|response) templates?\b`)

	english := englishOfTheKeys(t)

	for key, sentence := range english {
		if other.MatchString(sentence) {
			t.Errorf("%s says answer template in English, where the right says text module: %s", key, sentence)
		}
	}

	for n, line := range strings.Split(asset(t, "/openapi.json"), "\n") {
		if other.MatchString(line) {
			t.Errorf("openapi.json:%d says answer template, where the right says text module: %s",
				n+1, strings.TrimSpace(line))
		}
	}

	if choice := english["ticket.template"]; !strings.Contains(choice, "text module") {
		t.Errorf("the choice in a ticket is called %q in English, which is not what the card calls it", choice)
	}

	if choice := i18n.Dictionary("de")["ticket.template"]; !strings.Contains(choice, "Textbaustein") {
		t.Errorf("the choice in a ticket is called %q in German, which is not what the card calls it", choice)
	}
}
