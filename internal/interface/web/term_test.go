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

	for key, sentence := range englishOfThePage(t) {
		if queue.MatchString(technical.ReplaceAllString(sentence, "")) {
			t.Errorf("%s says queue in English, where every other sentence says team: %s", key, sentence)
		}
	}
}

// englishOfThePage is englishOfTheKeys with the script's tables of English
// titles, which it does not see because their keys are built at run time.
func englishOfThePage(t *testing.T) map[string]string {
	t.Helper()

	english := englishOfTheKeys(t)

	for _, table := range []string{"PERMISSION_TITLES", "PERMISSION_DETAILS", "PERMISSION_GROUPS",
		"MACRO_STEP_TITLES", "PLAN_EVENT_TITLES", "RECIPIENT_TITLES", "FIELD_NAMES"} {
		for key, title := range scriptWords(t, table) {
			english[table+"."+key] = title
		}
	}

	return english
}

// One word for an SLA, and one for each of its promises.
//
// German called it der Service-Level on one screen and das Service-Level on the
// next, and the time to the first answer was promised as a first response in the
// form and owed as a first answer on the ticket. The help desk QubitDesk follows
// says SLA, spelled out once where it is explained, and Reaktionszeit.
func TestOneWordForAnSLA(t *testing.T) {
	spelledOut := regexp.MustCompile(`(?i)\bservice[ -]level[ -]agreements?\b`)

	for language, tc := range map[string]struct {
		sentences map[string]string
		other     *regexp.Regexp
	}{
		"German":  {i18n.Dictionary("de"), regexp.MustCompile(`\bService-Levels?\b|\bErste Antwort`)},
		"English": {englishOfThePage(t), regexp.MustCompile(`(?i)\bservice levels?\b|\b(?:first|next) answers?\b`)},
	} {
		for key, sentence := range tc.sentences {
			if said := tc.other.FindString(spelledOut.ReplaceAllString(sentence, "")); said != "" {
				t.Errorf("%s says %q in %s, which goes by another name on every other screen: %s", key, said, language, sentence)
			}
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

// TestNothingSaysAnAccountHoldsOneRole holds what is said of the reader's
// rights, and of an account's, to an account that holds several roles. It held
// one until 2026-12-21, and the sentences written then stayed: the tour told an
// administrator to change the role beside a name in the table, which chooses
// none any more, and an agent that a team is reached by "your role" where any of
// them may reach it. The dashboard's sentences are the exception, because a
// dashboard is one role's - the main one's.
func TestNothingSaysAnAccountHoldsOneRole(t *testing.T) {
	inEnglish := regexp.MustCompile(`(?i)\b(?:your|their|its|caller's) (?:current )?role\b|\brole (?:beside )?each\b|\bgive it a role\b`)
	inGerman := regexp.MustCompile(`\b(?:[dsm]einer?|ihrer?) (?:aktuellen )?Rolle\b|\bRolle (?:neben )?jede[sm]\b`)

	for key, sentence := range englishOfTheKeys(t) {
		if !strings.HasPrefix(key, "widget.") && inEnglish.MatchString(sentence) {
			t.Errorf("%s speaks of one role in English, where an account holds several: %s", key, sentence)
		}
	}

	for right, sentence := range scriptWords(t, "PERMISSION_DETAILS") {
		if inEnglish.MatchString(sentence) {
			t.Errorf("%s speaks of one role in English, where an account holds several: %s", right, sentence)
		}
	}

	for key, sentence := range i18n.Dictionary("de") {
		if !strings.HasPrefix(key, "widget.") && inGerman.MatchString(sentence) {
			t.Errorf("%s speaks of one role in German, where an account holds several: %s", key, sentence)
		}
	}

	for n, line := range strings.Split(asset(t, "/openapi.json"), "\n") {
		if said := inEnglish.FindString(line); said != "" && !strings.Contains(line, "dashboard") && !strings.Contains(line, "widget") {
			t.Errorf("openapi.json:%d says %q, where an account holds several roles: %s",
				n+1, said, strings.TrimSpace(line))
		}
	}
}

// TestOneWordForMerging holds German to one word for folding a ticket into
// another. The state such a ticket stands in is called zusammengefasst, as the
// help desk QubitDesk follows calls it, and the button, its question and the
// history said zusammenführen.
func TestOneWordForMerging(t *testing.T) {
	other := regexp.MustCompile(`(?i)zusammen(?:ge|zu)?führ\w*`)

	for key, sentence := range i18n.Dictionary("de") {
		if said := other.FindString(sentence); said != "" {
			t.Errorf("%s says %s, where the state is called zusammengefasst: %s", key, said, sentence)
		}
	}
}

// TestOneWordForAnAsset holds what the organisation keeps an inventory of to the
// word its place, its rights' group and the approved pictures say. The list, the
// links and the rights said configuration item, and the API's description with
// them, under a place called Assets.
func TestOneWordForAnAsset(t *testing.T) {
	other := regexp.MustCompile(`(?i)\bconfiguration items?\b`)

	for language, sentences := range map[string]map[string]string{
		"German": i18n.Dictionary("de"), "English": englishOfThePage(t),
	} {
		for key, sentence := range sentences {
			if other.MatchString(sentence) {
				t.Errorf("%s says configuration item in %s, where the place is called Assets: %s", key, language, sentence)
			}
		}
	}

	for n, line := range strings.Split(asset(t, "/openapi.json"), "\n") {
		if other.MatchString(line) {
			t.Errorf("openapi.json:%d says configuration item, where the page says asset: %s", n+1, strings.TrimSpace(line))
		}
	}
}

// TestOneWordForAnIncident holds German to one word for something that does not
// work: a ticket about it is a Störung, and so is the state of the asset it is
// about, which was called Vorfall in the list the state is chosen from and
// gestört where the state's meaning is set.
func TestOneWordForAnIncident(t *testing.T) {
	german := i18n.Dictionary("de")

	for _, key := range []string{"catalogvalue.incident", "functionality.incident"} {
		if german[key] != german["tickettype.incident"] {
			t.Errorf("%s says %q in German, where a ticket's type says %q", key, german[key], german["tickettype.incident"])
		}
	}
}
