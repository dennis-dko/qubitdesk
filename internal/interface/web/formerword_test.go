package web

import (
	"regexp"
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
// translates a sentence that is gone. Words a help desk has as well - a
// reminder, an absence, working hours, time accounted on a ticket - are left
// out, because they will be needed.
func TestNoGermanSentenceSpeaksOfTheTimeRecording(t *testing.T) {
	former := regexp.MustCompile(`(?i)stoppuhr|buchung|gebucht|\bbuchen\b|mehrarbeit|überstunden|projekt|stundenzettel|wochenplän|erfasste zeiten`)

	for key, sentence := range i18n.Dictionary("de") {
		if word := former.FindString(sentence); word != "" {
			t.Errorf("%s speaks of %q, which only the time recording has: %s", key, word, sentence)
		}
	}
}
