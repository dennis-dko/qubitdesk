package web_test

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// The interface is written in English and every other language is a dictionary
// layered over it. That is what makes English the fallback: a key nobody has
// translated yet still renders, in English, instead of falling through to a
// language the reader may not know.
//
// These tests read the shipped assets rather than a copy, so they fail if the
// arrangement is ever undone by hand.

func asset(t *testing.T, path string) string {
	t.Helper()

	rec := get(t, http.MethodGet, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for %s, got %d", path, rec.Code)
	}

	return rec.Body.String()
}

// otherReaders are the parts of each dictionary the page does not read, each
// held to its readers by tests of their own: the installer's, the Android
// app's, the workbooks', the demo's, the usual notifications', what a
// notification says to a substitute, what is said on paper alone, and the i18n
// package's own figures, days and fillers.
var otherReaders = []string{
	"installer.", "mobile.", "workbook.", "demo.", "usual.", "substitute.", "print.", "number.", "layout.", "filler.",
}

// dictionaries are what the page says in each language but English, by
// language: the files the binary carries and hands the page, with the keys the
// page looks up.
func dictionaries(t *testing.T) map[string]map[string]string {
	t.Helper()

	out := map[string]map[string]string{}

	for _, language := range i18n.Languages()[1:] {
		words := map[string]string{}

		for key, sentence := range i18n.Dictionary(language) {
			if !slices.ContainsFunc(otherReaders, func(prefix string) bool { return strings.HasPrefix(key, prefix) }) {
				words[key] = sentence
			}
		}

		out[language] = words
	}

	if len(out["de"]) < 800 {
		t.Fatalf("the German dictionary holds %d of the page's sentences; it is not being read", len(out["de"]))
	}

	return out
}

// codeKeyPattern finds a key the script looks up through t().
//
// The markup is only half the interface. Everything rendered from JavaScript -
// every toast, the guided tour, the setup wizard, the status lines - names its
// key in a t() call instead, and a key missing there fails in exactly the way
// this file exists to prevent: silently, in English, until somebody switches
// language and finds one sentence in the wrong one.
//
// The leading boundary matters. Without it the pattern also matches the tail of
// any identifier ending in t - set('from', …), Format('en-CA', …) - and reports
// argument values as untranslated keys.
var codeKeyPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9_$.])t\('([^']+)'\s*,`)

// scriptAttributeKeyPattern finds a key the script writes into an element it
// builds, as the markup would: el('button', { 'data-i18n': 'wb.import' }). The
// element is translated with the markup's own, so the key is never handed to
// t() and codeKeyPattern cannot see it. The spreadsheet card is built this way,
// and its keys went unchecked in both directions once the one card that also
// named them in the markup was gone.
var scriptAttributeKeyPattern = regexp.MustCompile(`'data-i18n(?:-placeholder|-aria)?':\s*'([^']+)'`)

// codeKeys collects every translation key the script looks up through t(), and
// every one it writes into an element it builds.
func codeKeys(t *testing.T) []string {
	t.Helper()

	code := pageScript(t)

	seen := map[string]bool{}
	for _, pattern := range []*regexp.Regexp{codeKeyPattern, scriptAttributeKeyPattern} {
		for _, m := range pattern.FindAllStringSubmatch(code, -1) {
			seen[m[1]] = true
		}
	}

	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// markupKeys collects every translation key the page markup refers to.
func markupKeys(t *testing.T) []string {
	t.Helper()

	html := asset(t, "/")

	seen := map[string]bool{}

	for _, attribute := range []string{"data-i18n", "data-i18n-placeholder", "data-i18n-aria"} {
		pattern := regexp.MustCompile(attribute + `="([^"]+)"`)
		for _, m := range pattern.FindAllStringSubmatch(html, -1) {
			seen[m[1]] = true
		}
	}

	keys := make([]string, 0, len(seen))
	for key := range seen {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// English lives in the markup, so an English dictionary would be a second source
// of truth that could drift from what the page actually says - and the script
// carries none of its own any more either: every language's words are in the
// files the binary hands it.
func TestEnglishIsTheSourceNotATranslation(t *testing.T) {
	if _, ok := i18n.File("en"); ok {
		t.Error("there is an English dictionary; English is the source and lives in the markup")
	}

	if js := pageScript(t); strings.Contains(js, "const TRANSLATIONS") {
		t.Error("app.js carries a dictionary of its own again; the words belong in the i18n files")
	}
}

// A key the markup uses but a translation lacks shows English there. That is
// the intended fallback, not a licence to leave gaps.
func TestEveryTranslationCoversTheMarkup(t *testing.T) {
	dicts := dictionaries(t)
	keys := markupKeys(t)

	if len(keys) == 0 {
		t.Fatal("no translation keys found in the markup")
	}

	for language, dict := range dicts {
		if language == "en" {
			continue
		}

		var missing []string

		for _, key := range keys {
			if _, ok := dict[key]; !ok {
				missing = append(missing, key)
			}
		}

		if len(missing) > 0 {
			t.Errorf("%s is missing %d key(s), which would render in English: %v",
				language, len(missing), missing)
		}
	}
}

// The same for what the script renders. Without this the guided tour and the
// setup wizard - which are almost entirely t() calls - could lose their
// translation one key at a time with every test still passing.
func TestEveryTranslationCoversTheCodeLookups(t *testing.T) {
	dicts := dictionaries(t)
	keys := codeKeys(t)

	if len(keys) == 0 {
		t.Fatal("no t() lookups found in app.js; the pattern no longer matches how keys are looked up")
	}

	// The tour and the wizard are the two the eye skips over in review, so their
	// absence is called out rather than left to be noticed in a list of forty.
	for _, prefix := range []string{"tour.", "setup."} {
		if !anyWithPrefix(keys, prefix) {
			t.Errorf("no %s keys found at all, which means they stopped going through t() "+
				"and nothing here checks them any more", prefix)
		}
	}

	for language, dict := range dicts {
		if language == "en" {
			continue
		}

		var missing []string

		for _, key := range keys {
			if _, ok := dict[key]; !ok {
				missing = append(missing, key)
			}
		}

		if len(missing) > 0 {
			t.Errorf("%s is missing %d key(s) the script looks up, which would render in English: %v",
				language, len(missing), missing)
		}
	}
}

func anyWithPrefix(keys []string, prefix string) bool {
	for _, key := range keys {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}

	return false
}

// A dictionary entry nobody looks up is dead weight that outlives the text it
// once translated.
func TestNoTranslationIsUnused(t *testing.T) {
	dicts := dictionaries(t)
	js := pageScript(t)
	html := asset(t, "/")
	looked := codeKeys(t)

	// What a key is looked up by, worked out once rather than for every key:
	// each of these reads the source, rejectedFields the whole of internal/,
	// and asked again for every key they kept the race detector's run of this
	// package past go test's ten minutes.
	swapped := swappedLabelKeys(t)
	rejected := rejectedFields(t)
	refusals := restartRefusalCodes(t)
	states := ticketStates(t)
	priorities := shippedPriorities(t)
	types := shippedTicketTypes(t)
	catalogValues := shippedCatalogValues(t)
	catalogClasses := shippedCatalogClasses(t)
	fieldLabels, fieldOptions := shippedFields(t)
	words := tableWords(t)
	entities := notFoundEntities(t)
	rights := permissionRights(t)
	areas := permissionAreas(t)
	rowProblems := importRowProblemCodes(t)
	cards := sheetCards(t)

	for language, dict := range dicts {
		if language == "en" {
			continue
		}

		var unused []string

		for key := range dict {
			// Either the markup names it, or code looks it up via t(), or code hands
			// it to swapTheLabel - which is a lookup with a second job: it declares
			// the key on the element as well, so the next language change translates
			// the message the screen is actually showing rather than the one the
			// markup was written with.
			if strings.Contains(html, `"`+key+`"`) || strings.Contains(js, `t('`+key+`',`) {
				continue
			}

			if slices.Contains(looked, key) {
				continue
			}

			if swapped[key] {
				continue
			}

			// The err.* sentences are looked up by the code the server sent, and the
			// field.* names by the field it rejected, so no literal mentions either.
			// Both have stricter guards of their own -
			// TestEveryServerErrorCodeIsTranslated and TestEveryRejectedFieldIsNamed -
			// which check them against the Go source in both directions.
			if strings.HasPrefix(key, "err.") {
				continue
			}

			// What a language calls itself is read by the server, which writes it
			// into the document for the script's list of languages.
			if key == "language.name" {
				continue
			}

			if field, isField := strings.CutPrefix(key, "field."); isField {
				if _, rejected := rejected[field]; rejected {
					continue
				}
			}

			// Same again for the restart refusals, which are looked up by the code
			// the server sent. TestEveryRestartRefusalIsExplained checks these
			// against the restart package in both directions.
			if code, isRefusal := strings.CutPrefix(key, "restart.unsupported."); isRefusal {
				if _, known := refusals[code]; known {
					continue
				}
			}

			// The ticket states, priorities and types, looked up as
			// t(`status.${status}`) and the like from whatever the server sent, the
			// types a state can have, what an answer to a closed ticket does and how
			// far a role reaches into a queue.
			// TestEveryShippedValueAndStateTypeIsNamedInBothLanguages holds all of
			// them to what ships and what the server knows.
			if state, isState := strings.CutPrefix(key, "status."); isState {
				if _, known := states[state]; known {
					continue
				}
			}

			if name, isPriority := strings.CutPrefix(key, "priority."); isPriority {
				if _, known := priorities[name]; known {
					continue
				}
			}

			if name, isType := strings.CutPrefix(key, "tickettype."); isType {
				if _, known := types[name]; known {
					continue
				}
			}

			// And the general catalog's, looked up as t(`catalogvalue.${name}`) and
			// t(`catalogclass.${class}`) from what the server sent.
			if name, isValue := strings.CutPrefix(key, "catalogvalue."); isValue {
				if _, known := catalogValues[name]; known {
					continue
				}
			}

			if class, isClass := strings.CutPrefix(key, "catalogclass."); isClass {
				if _, known := catalogClasses[class]; known {
					continue
				}
			}

			if shippedFieldWord(key, fieldLabels, fieldOptions) {
				continue
			}

			// The rest of the families the script names from a table of its own,
			// looked up as t(`statetype.${type}`) and the like from what the server
			// lists - see tableWords.
			if prefix, word, family := strings.Cut(key, "."); family && slices.Contains(words[prefix+"."], word) {
				continue
			}

			// What an option of the system configuration does, looked up as
			// t(`sysconfig.${option.name}`) from the listing the server sent.
			// TestEveryConfigOptionIsDescribedInGerman holds them to the options.
			if name, isOption := strings.CutPrefix(key, "sysconfig."); isOption {
				if _, known := model.ConfigOptionNamed(name); known {
					continue
				}
			}

			// What a kind of record is called, looked up as t(`entity.${entity}`)
			// from the first value of a "not found".
			// TestARefusalWritesItsValuesTheWayTheScreenDoes checks that every kind
			// the server names has one.
			if entity, isEntity := strings.CutPrefix(key, "entity."); isEntity &&
				slices.Contains(entities, entity) {
				continue
			}

			// What a right is called and what it allows, looked up as
			// t(`perm.${right}`) and t(`perm.desc.${right}`) from whatever the server
			// listed, and the areas as t(`perm.group.${area}`) from the first part of
			// each identifier. TestEveryPermissionIsNamedAndExplained checks all three
			// against the model, in both directions.
			if rest, isPerm := strings.CutPrefix(key, "perm."); isPerm {
				right := strings.TrimPrefix(strings.TrimPrefix(rest, "desc."), "group.")

				if _, known := rights[right]; known {
					continue
				}

				if _, known := areas[right]; known {
					continue
				}
			}

			// What a role is called and what it is for, looked up as
			// t(`role.name.${name}`) and t(`role.desc.${name}`) from whatever the server
			// sent. TestEverySeededRoleSaysWhatItIsFor checks both against the roles the
			// application ships, in both directions.
			if _, isRole := strings.CutPrefix(key, "role.desc."); isRole {
				continue
			}

			if _, isRole := strings.CutPrefix(key, "role.name."); isRole {
				continue
			}

			// Why one row of an imported file was refused, looked up as
			// t(`row.${code}`) from the code the server sent with it.
			// TestEveryImportRowProblemIsTranslated checks these against the Go source
			// in both directions.
			if code, isRow := strings.CutPrefix(key, "row."); isRow {
				if _, known := rowProblems[code]; known {
					continue
				}
			}

			// The per-table spreadsheet cards, looked up as t(`sheet.${key}.text`)
			// from the table being built. TestEverySheetCardIsNamed checks these
			// against the card list in both directions.
			if rest, isCard := strings.CutPrefix(key, "sheet."); isCard {
				if table, _, cut := strings.Cut(rest, "."); cut {
					if _, known := cards[table]; known {
						continue
					}
				}
			}

			unused = append(unused, key)
		}

		sort.Strings(unused)

		if len(unused) > 0 {
			t.Errorf("%s has %d entry(s) nothing refers to: %v", language, len(unused), unused)
		}
	}
}

// swappedLabelKeys returns the keys handed to swapTheLabel, which declares a key
// on an element as well as translating it. Matched on the call rather than on
// "some quoted word in the middle of a call", so a key that only appears as an
// unrelated argument somewhere is still reported as unused.
func swappedLabelKeys(t *testing.T) map[string]bool {
	t.Helper()

	js := pageScript(t)
	keys := map[string]bool{}

	for _, match := range regexp.MustCompile(`swapTheLabel\([^,]+,\s*'([^']+)'`).
		FindAllStringSubmatch(js, -1) {
		keys[match[1]] = true
	}

	if len(keys) == 0 {
		t.Fatal("no swapTheLabel call found in app.js; this helper is reading nothing")
	}

	return keys
}

// The fallbacks handed to t() are what shows when a key is absent, so they must
// be the English text rather than another language's.
func TestCodeFallbacksAreEnglish(t *testing.T) {
	// The whole script: the other languages' words are in the files the binary
	// hands it, so nothing in here may be anything but English.
	code := pageScript(t)

	// Accented Latin, Greek or Cyrillic letters mean another language leaked
	// into the source. Typographic punctuation is not included: an ellipsis or
	// an em dash is ordinary in English too.
	suspicious := regexp.MustCompile(
		`t\('[^']+',\s*'[^']*[\x{00C0}-\x{024F}\x{0370}-\x{04FF}][^']*'\)`)
	if found := suspicious.FindAllString(code, -1); found != nil {
		t.Errorf("these t() fallbacks do not look like English: %v", found)
	}

	// An accent is not required to write German, so the check above misses the
	// realistic slip: a fallback typed in German that happens to have no umlaut
	// in it. These words are common enough that one of them appearing in what is
	// supposed to be English is worth stopping for, and rare enough as English
	// that a false positive is easy to reword around.
	german := regexp.MustCompile(`(?i)\b(und|oder|nicht|wurde|werden|wird|kann|` +
		`keine|keinen|eine|einen|einer|nur|noch|schon|bitte|wieder|` +
		`gespeichert|fehlgeschlagen|einstellungen|angemeldet|geloescht)\b`)

	for _, call := range regexp.MustCompile(`t\('[^']+',\s*'([^'\\]|\\.)*'`).FindAllString(code, -1) {
		if word := german.FindString(call); word != "" {
			t.Errorf("this t() fallback has the German word %q in it, "+
				"but a fallback is what shows when a translation is missing "+
				"and therefore has to be English: %s", word, call)
		}
	}
}

// A translation is set with textContent, so an HTML entity in one renders as the
// entity.
//
// "API-Dokumentation &#8599;" appeared on screen exactly like that. The markup may
// carry entities - it is parsed as HTML - but a dictionary value never is.
func TestNoTranslationCarriesAnHTMLEntity(t *testing.T) {
	entity := regexp.MustCompile(`&(#[0-9]+|#x[0-9a-fA-F]+|[a-zA-Z]+);`)

	for language, dict := range dictionaries(t) {
		for key, value := range dict {
			if found := entity.FindString(value); found != "" {
				t.Errorf("%s[%q] contains the HTML entity %s, which renders literally; "+
					"write the character itself", language, key, found)
			}
		}
	}
}

// readSource reads a file from the repository for a test to assert against.
func readSource(t *testing.T, path string) string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}

	return string(raw)
}

// Words come from the language; conventions come from the locale.
//
// Two questions that look like one. Which dictionary to read is answered by a
// language this application ships words for - de or en, and nothing else would
// resolve. How to write a date is answered by the reader's own locale, which
// carries a region: there is one English dictionary and there is not one English
// date, so formatting an en-GB browser as plain "en" writes the twelfth of
// August as 08/12/2026.
//
// The two resolvers differ by one word at the call site, which is exactly how
// they get mixed up again. This pins each Intl constructor to the locale and the
// dictionary lookup to the language.
func TestFormattingFollowsTheLocaleAndWordsFollowTheLanguage(t *testing.T) {
	js := withoutScriptComments(pageScript(t))

	// Every Intl constructor and every toLocale* call decides how something is
	// written, so every one of them takes the locale.
	formatters := regexp.MustCompile(`(?:new Intl\.\w+|\.toLocale\w+)\(\s*activeLanguage\(\)`)
	if found := formatters.FindAllString(js, -1); len(found) > 0 {
		t.Errorf("%d formatter(s) are given the language rather than the locale, so a "+
			"reader whose browser has a region loses it: %v", len(found), found)
	}

	// toFixed writes a dot whatever the locale, and fixes the places as well: it
	// is the form fmtNumber and fmtShare exist to replace, and it kept coming back -
	// the users table wrote a target of 7.75 hours as "7.8" to a German reader.
	if found := regexp.MustCompile(`\.toFixed\(`).FindAllString(js, -1); len(found) > 0 {
		t.Errorf("%d figure(s) are written with toFixed, which ignores the reader's "+
			"locale; fmtNumber, fmtHours or fmtShare write them the reader's way", len(found))
	}

	// And the dictionary is not looked up by a locale, which would miss: the
	// table is keyed on "de", and "de-AT" is not a key in it.
	if strings.Contains(js, "dictionaries[activeLocale()]") || !strings.Contains(js, "dictionaries[activeLanguage()]") {
		t.Error("the dictionary is looked up by locale, so any browser with a region " +
			"falls through to the English fallback for every key")
	}

	// Both have to still exist and be used, or this passes by them being gone.
	for _, needed := range []string{"activeLocale()", "activeLanguage()"} {
		if !strings.Contains(js, needed) {
			t.Errorf("%s is not called anywhere; this test is no longer checking a "+
				"distinction the code makes", needed)
		}
	}

	if !regexp.MustCompile(`new Intl\.\w+\(\s*activeLocale\(\)`).MatchString(js) {
		t.Error("no formatter is given the locale, so nothing is actually formatted " +
			"the reader's way")
	}
}

// One word for an hour, everywhere it is written.
//
// The unit is looked up as unit.hours, and it was also spelled out inside half a
// dozen sentences - so German read "5,01 h gesamt" beside a table writing
// "5,01 Std.", because the sentence and the dictionary were two places to
// remember the same word and only one of them was updated.
//
// The sentences that could drop it did: their call sites pass a figure that
// already carries its unit. The two that cannot are the refusals whose numbers
// come from the server, where one of the interpolated values is a date rather
// than an amount - those keep the word, and this is what keeps it the same word.
func TestOneWordForAnHour(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("app.js has no German dictionary")
	}

	unit, ok := dict["unit.hours"]
	if !ok {
		t.Fatal("unit.hours is gone; the hour unit is no longer translated at all")
	}

	// A bare "h" used as a unit: after a placeholder, or after a figure, and
	// followed by the end, a bracket or a space. Deliberately narrow - "h" occurs
	// inside plenty of German words, and this is only looking for the unit.
	bare := regexp.MustCompile(`\{\d\}\s+h\b|\d\s+h\b`)

	for key, value := range dict {
		if key == "unit.hours" || !bare.MatchString(value) {
			continue
		}

		if strings.Contains(value, unit) {
			continue
		}

		t.Errorf("%s writes the hour unit as a bare \"h\" while unit.hours is %q, so "+
			"one screen says one and one says the other: %s", key, unit, value)
	}

	// And the code, which the dictionary cannot see: a figure dropped into a
	// template and followed by a literal "h" is the same disagreement, written
	// where no translation reaches it. The line saying what is in force did
	// exactly this - "max./Tag 10.5 h" beside every other "Std." on the screen.
	inCode := regexp.MustCompile("\\$\\{[^{}`]*\\}\\s+h\\b")

	for n, line := range strings.Split(withoutScriptComments(pageScript(t)), "\n") {
		if inCode.MatchString(line) {
			t.Errorf("app.js:%d writes the hour unit as a bare \"h\" after a figure; "+
				"fmtHours says it the way unit.hours does: %s", n+1, strings.TrimSpace(line))
		}
	}
}

// One word for a password, in every German sentence the application says.
//
// German said Passwort forty-one times and Kennwort twenty-five, on one screen
// as often as not: the form headed "Passwort ändern" was walked to by a bubble
// titled "Dein Kennwort", and the card about signing in through an organisation
// said Kennwort beside the passkey card's Passwort. Passwort is the one kept,
// because the forms, the fields and most sentences already said it. Read over
// the whole dictionary rather than the page's part, because the installer and
// the Android app say it too.
func TestOneWordForAPassword(t *testing.T) {
	for key, sentence := range i18n.Dictionary("de") {
		if strings.Contains(strings.ToLower(sentence), "kennw") {
			t.Errorf("%s says Kennwort, where every other German sentence says Passwort: %s", key, sentence)
		}
	}
}

// One word for the tour.
//
// German called it a Rundgang on the welcome screen and in every sentence about
// it, and a Tour on three labels: the card that starts it again was headed
// "Geführte Tour" above a sentence about "ein kurzer Rundgang" and a button reading
// "Tour anzeigen", and the bubble walking through it offered "Tour überspringen" to
// somebody who had just pressed "Rundgang starten". One thing under two names
// reads as two things.
func TestOneWordForTheTour(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("app.js has no German dictionary")
	}

	other := regexp.MustCompile(`\bTour\b`)
	agreed := 0

	for key, value := range dict {
		if strings.Contains(value, "Rundgang") {
			agreed++
		}

		if other.MatchString(value) {
			t.Errorf("%s calls the tour a Tour, where the rest of the screen calls it a "+
				"Rundgang: %s", key, value)
		}
	}

	if agreed == 0 {
		t.Fatal("no German string says Rundgang any more; this case is holding a word nobody uses")
	}
}

// German says du to its reader, everywhere.
//
// The tour, the welcome screen and most hints said du; fourteen entries said Sie
// - the refusals a reader meets when they reach for somebody else's hours, the
// hints on the project and token cards, a warning about the directory's
// deletion limit - so the same person was addressed two ways on one screen. Du
// was decided on 2026-10-17, as the form the screens read first already used.
//
// Three shapes are formal address: a capitalised pronoun inside a sentence, a
// capitalised possessive anywhere, and Sie opening a sentence before a plural
// verb. A Sie opening a sentence before a singular verb is the pronoun for a zone
// or a clock - "Sie bestimmt, auf welchen Kalendertag ..." - and is not counted.
func TestTheGermanSaysDu(t *testing.T) {
	// The whole of it, the installer's and the Android app's sentences
	// included: one product, one form of address.
	dict := i18n.Dictionary("de")

	inside := regexp.MustCompile(`[a-zäöüß0-9,;:–\-)] (Sie|Ihr|Ihre|Ihren|Ihrem|Ihrer|Ihres|Ihnen)\b`)
	possessive := regexp.MustCompile(`\b(Ihr|Ihre|Ihren|Ihrem|Ihrer|Ihres|Ihnen)\b`)
	opening := regexp.MustCompile(`(?:^|[.!?]\s+)Sie (dürfen|können|müssen|haben|sind|werden|sollten|möchten|wollen|brauchen|finden|sehen)\b`)
	du := regexp.MustCompile(`\b(du|dein|deine|deinen|deinem|deiner|deines|dir|dich)\b`)

	saysDu := 0

	var formal []string

	for key, said := range dict {
		if du.MatchString(said) {
			saysDu++
		}

		if inside.MatchString(said) || possessive.MatchString(said) || opening.MatchString(said) {
			formal = append(formal, key+": "+said)
		}
	}

	sort.Strings(formal)

	for _, entry := range formal {
		t.Errorf("this German entry says Sie, where the rest of the screen says du: %s", entry)
	}

	if saysDu == 0 {
		t.Fatal("no German entry says du; this case is holding a form of address nobody uses")
	}
}

// The installer's own refusals have their own translations.
//
// Its sentences are its own, under installer.* in the dictionaries the server
// writes into its page - it runs before there is a database, so nothing of the
// application is loaded - and a code it sends without an entry there is shown as
// the English the server wrote, on a screen that is otherwise translated.
func TestTheInstallerTranslatesItsOwnRefusals(t *testing.T) {
	// Every file of the installer's own, and not only installer.go: the refusals
	// of a backup live beside it in restore.go, and a code there was never asked
	// for a sentence.
	files, err := filepath.Glob(filepath.Join("..", "installer", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("listing the installer's files: %v", err)
	}

	files = slices.DeleteFunc(files, func(file string) bool { return strings.HasSuffix(file, "_test.go") })

	// And the refusals of the connection checks it calls, which reach its page
	// the same way. Reading only the installer missed them: the misreadings were
	// added to datasource.go, the refusal of a database the start could not use
	// to inspect.go, and nothing asked the page for a sentence for either.
	config := filepath.Join("..", "..", "infrastructure", "config")
	files = append(files, filepath.Join(config, "datasource.go"), filepath.Join(config, "inspect.go"))

	var source []byte

	for _, file := range files {
		read, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("reading %s: %v", file, err)
		}

		source = append(source, read...)
	}

	codes := regexp.MustCompile(`WithCode\("([^"]+)"`).FindAllSubmatch(source, -1)
	if len(codes) == 0 {
		t.Fatal("the installer sends no coded refusals; this test is reading nothing")
	}

	for _, language := range i18n.Languages()[1:] {
		words := i18n.Dictionary(language)

		for _, match := range codes {
			if key := "installer.err." + string(match[1]); words[key] == "" {
				t.Errorf("the installer sends %s and %s has no %s, so its reader is shown "+
					"the English sentence", match[1], language, key)
			}
		}

		// The fields it refuses, which is the other half and the half that was
		// reported: "invalid field(s): name" named the payload key rather than the
		// label above the box.
		for _, field := range []string{"name", "host", "port", "user"} {
			if words["installer.field."+field] == "" {
				t.Errorf("the installer can refuse %q and %s cannot name that field", field, language)
			}
		}
	}
}
