package web_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// TestNoGermanSentenceSpeaksOfTheTimeRecording holds the German dictionary to
// the product it translates. The application was cloned from a time recording,
// and its English was rewritten screen by screen while the German beside it
// stayed: the push card promised a stopwatch and a working day without a
// booking, the export listed projects, absences and leave, the tour walked a dock
// with a week and a stopwatch in it, and the time zone decided which day a
// booking fell on - on screens holding none of them. Each word below names
// something only the time recording has, so a German sentence saying one
// translates a sentence that is gone: the time recording's role for somebody who
// works and administers among them, which the refusals of a shipped role still
// offered. Words a help desk has as well - a reminder, an absence, working hours,
// time accounted on a ticket - are left out, because they will be needed.
func TestNoGermanSentenceSpeaksOfTheTimeRecording(t *testing.T) {
	former := regexp.MustCompile(`(?i)stoppuhr|buchung|gebucht|\bbuchen\b|mehrarbeit|überstunden|projekt|stundenzettel|wochenplän|erfasste zeiten|benutzer (&|und) administrator`)

	for key, sentence := range i18n.Dictionary("de") {
		if word := former.FindString(sentence); word != "" {
			t.Errorf("%s speaks of %q, which only the time recording has: %s", key, word, sentence)
		}
	}
}

// TestNoEnglishSentenceSpeaksOfTheTimeRecording holds the English to the same,
// read where it is written - the document and the script's fallbacks - because
// the English was rewritten screen by screen and a sentence nobody opened kept
// what it said: a shipped role's card sent somebody who should work and
// administer to the time recording's "User & administrator" role.
func TestNoEnglishSentenceSpeaksOfTheTimeRecording(t *testing.T) {
	former := regexp.MustCompile(`(?i)stopwatch|\bbook(ing|ed)\b|overtime|timesheet|week plan|user (&amp;|&|and) administrator`)

	for name, text := range map[string]string{
		"the document": asset(t, "/"),
		"the script":   withoutScriptComments(asset(t, "/app.js")),
	} {
		for n, line := range strings.Split(text, "\n") {
			if word := former.FindString(line); word != "" {
				t.Errorf("%s, line %d, speaks of %q, which only the time recording has: %s",
					name, n+1, word, strings.TrimSpace(line))
			}
		}
	}
}
