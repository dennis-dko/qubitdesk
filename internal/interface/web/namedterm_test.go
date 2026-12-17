package web_test

import (
	"html"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// TestATranslationNamesWhatItsEnglishNames holds every German sentence to the
// formats and abbreviations its English names - PDF, xlsx, API, LDAP - in both
// directions. They are the words a translation leaves as they are, so a German
// sentence naming one its English does not translates a sentence that has gone,
// and one leaving out what its English names was not changed with it. Both came
// with the time recording's dictionary: the cards of the roles and accounts files
// began by describing a PDF of the list, which this application does not make,
// and the tour's step on tokens said nothing of the assistant its English had
// been given.
func TestATranslationNamesWhatItsEnglishNames(t *testing.T) {
	english := englishOfTheKeys(t)
	german := i18n.Dictionary("de")

	// The abbreviations German writes its own way.
	ownWay := map[string]string{"KI": "AI", "TT": "DD", "JJJJ": "YYYY", "ACHTUNG": "WARNING"}

	// Where a German sentence names what its English leaves to the screen around
	// it, and why.
	saysMore := map[string]string{
		"entity.faqarticle": "Artikel alone is a ticket's article as well, and the German word names " +
			"the record in a refusal read anywhere; the English is read on the knowledge base's screen alone",
		"entity.faqcategory": "Kategorie alone is a change's as well, for the same reason",
	}

	compared := 0

	for key, sentence := range german {
		source, found := english[key]
		if !found {
			continue
		}

		compared++

		inEnglish, inGerman := namedTerms(source, nil), namedTerms(sentence, ownWay)
		differ := !sameTerms(inEnglish, inGerman)

		if _, excused := saysMore[key]; excused {
			if !differ {
				t.Errorf("%s names what its English names now; take it out of saysMore", key)
			}

			continue
		}

		if differ {
			t.Errorf("%s names %v in German and %v in English:\n  de: %s\n  en: %s",
				key, inGerman, inEnglish, sentence, source)
		}
	}

	if compared < 1000 {
		t.Fatalf("compared %d German sentences with their English, so this scan has stopped reading the page", compared)
	}
}

// namedTerms is the formats and abbreviations a sentence names, each once,
// written as the English writes them.
func namedTerms(sentence string, ownWay map[string]string) []string {
	seen := map[string]bool{}

	for _, term := range regexp.MustCompile(`\b[A-Z]{2,}\b|\.(?:xlsx|csv|pdf|json|apk|qdbak)\b`).FindAllString(sentence, -1) {
		if english, translated := ownWay[term]; translated {
			term = english
		}

		seen[strings.ToLower(strings.TrimPrefix(term, "."))] = true
	}

	terms := make([]string, 0, len(seen))
	for term := range seen {
		terms = append(terms, term)
	}

	sort.Strings(terms)

	return terms
}

// sameTerms reports whether two sorted lists of terms are the same.
func sameTerms(a, b []string) bool {
	return strings.Join(a, " ") == strings.Join(b, " ")
}

// englishOfTheKeys is the English of every key the page writes, read where it
// is written: a t() call's fallback in the script, joined where it is written in
// parts, the text the document gives an element it marks with data-i18n, and the
// cards' paragraphs the script keeps in SHEET_TEXTS.
func englishOfTheKeys(t *testing.T) map[string]string {
	t.Helper()

	literal := `'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"`
	joined := `((?:` + literal + `)(?:\s*\+\s*(?:` + literal + `))*)`
	parts := regexp.MustCompile(literal)
	unescape := strings.NewReplacer(`\'`, `'`, `\"`, `"`)

	text := func(written string) string {
		var whole strings.Builder

		for _, part := range parts.FindAllString(written, -1) {
			whole.WriteString(unescape.Replace(part[1 : len(part)-1]))
		}

		return whole.String()
	}

	english := map[string]string{}

	keep := func(key, sentence string) {
		if _, seen := english[key]; !seen {
			english[key] = sentence
		}
	}

	script := withoutScriptComments(asset(t, "/app.js"))

	for _, m := range regexp.MustCompile(`\bt\(\s*'([^']+)',\s*`+joined).FindAllStringSubmatch(script, -1) {
		keep(m[1], text(m[2]))
	}

	cards := regexp.MustCompile(`(?s)const SHEET_TEXTS = \{(.*?)\n\};`).FindStringSubmatch(script)
	if cards == nil {
		t.Fatal("app.js declares no SHEET_TEXTS, so this scan has stopped reading the cards")
	}

	for _, m := range regexp.MustCompile(`(\w+):\s*`+joined).FindAllStringSubmatch(cards[1], -1) {
		keep("sheet."+m[1]+".text", text(m[2]))
	}

	for _, m := range regexp.MustCompile(`data-i18n="([^"]+)"[^>]*>([^<]*)`).FindAllStringSubmatch(asset(t, "/"), -1) {
		keep(m[1], html.UnescapeString(m[2]))
	}

	return english
}

// TestATranslationCarriesTheControlsItsEnglishQuotes holds a sentence that
// quotes a control's label in English to carrying that control's label in
// every other language too.
//
// Quoting a label is how a sentence tells somebody which button to press, and
// a translation that leaves the button out sends its reader looking for one
// the English names: the tour said in English that an account is added in the
// window "+ New user" opens, and in German only that one is added, on a screen
// that offers nothing but that button to add one with. Only this way round:
// English writes a screen's name in a sentence without quotes - "under My
// account" - where German quotes it, so a German quote with no English one
// beside it is a language's habit rather than a missing word.
func TestATranslationCarriesTheControlsItsEnglishQuotes(t *testing.T) {
	english := englishOfTheKeys(t)

	labelled := map[string][]string{}
	for key, label := range english {
		labelled[strings.TrimSpace(label)] = append(labelled[strings.TrimSpace(label)], key)
	}

	quoted := regexp.MustCompile(`"([^"]{2,60})"`)
	checked := 0

	for key, sentence := range english {
		for _, quote := range quoted.FindAllStringSubmatch(sentence, -1) {
			controls := labelled[quote[1]]
			if len(controls) == 0 {
				continue
			}

			checked++

			for language, words := range dictionaries(t) {
				translated, ok := words[key]
				if !ok {
					continue
				}

				if !slices.ContainsFunc(controls, func(control string) bool {
					label, ok := words[control]
					return ok && strings.Contains(translated, label)
				}) {
					t.Errorf("%s quotes %q in English, and its %s does not carry that label as %s writes it: %s",
						key, quote[1], language, language, translated)
				}
			}
		}
	}

	if checked < 3 {
		t.Fatalf("found %d labels quoted in the page's sentences, so this scan has stopped reading them", checked)
	}
}
