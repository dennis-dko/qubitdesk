//go:build browser

package browser

import (
	"slices"
	"testing"
)

// The history has a sentence for each way something was written, and one each for
// a ticket locked and unlocked. Each was one sentence with a word put into it, and
// read "Wrote a customer portal", "Hat eine Anruf geschrieben" and "Locked it: no".
func TestTheHistorySaysInASentenceHowItWasWrittenAndTheLockWent(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	for _, reads := range []struct {
		language string
		want     []string
	}{
		{"en", []string{
			"Wrote a note", "Took down a call", "Wrote an email", "Wrote in the customer portal", "Locked it", "Unlocked it",
		}},
		{"de", []string{
			"Hat eine Notiz geschrieben", "Hat einen Anruf festgehalten", "Hat eine E-Mail geschrieben",
			"Hat im Kundenportal geschrieben", "Hat es gesperrt", "Hat es freigegeben",
		}},
	} {
		p.chooseLanguage(reads.language)

		var got []string

		p.evalJSON(`JSON.stringify([
			...['note', 'phone', 'email', 'web'].map((way) => describeHistory({ event: 'article', oldValue: '', newValue: way })),
			describeHistory({ event: 'lock', oldValue: 'false', newValue: 'true' }),
			describeHistory({ event: 'lock', oldValue: 'true', newValue: 'false' }),
		])`, &got)

		if !slices.Equal(got, reads.want) {
			t.Errorf("in %q the history says\n%q\nwant\n%q", reads.language, got, reads.want)
		}
	}
}
