package i18n

import (
	"embed"
	"encoding/json"
	"io/fs"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// locales holds a dictionary for every language but English.
//
//go:embed locale/*.json
var locales embed.FS

// English is the language the application is written in, which has no
// dictionary.
const English = "en"

// Languages are the languages there is something to say in: English first, then
// one for each dictionary, in the order of their names.
func Languages() []string {
	languages := []string{English}

	entries, err := fs.ReadDir(locales, "locale")
	if err != nil {
		return languages
	}

	for _, entry := range entries {
		if language, ok := strings.CutSuffix(entry.Name(), ".json"); ok {
			languages = append(languages, language)
		}
	}

	slices.Sort(languages[1:])

	return languages
}

// File is a language's dictionary as it is stored, for a browser to read as it
// is; false for English, and for anything that names no dictionary - a request
// for one is somebody's address bar, so what it says is checked before it is
// looked for.
func File(language string) ([]byte, bool) {
	if language == English || language == "" || strings.Trim(language, "abcdefghijklmnopqrstuvwxyz-") != "" {
		return nil, false
	}

	body, err := fs.ReadFile(locales, "locale/"+language+".json")

	return body, err == nil
}

// dictionaries is every dictionary, each read out of its file once. They are
// compiled in, so a second reading can only find what the first did, and a
// reading is not free: the German one costs about a millisecond and some 700 KB
// in close to five thousand allocations, measured on 2026-12-17, and it is asked
// for again and again - for every state, priority or type a notification names
// in its recipient's language, among others. Nothing writes to what it holds -
// For and Name only read, and Dictionary hands out a copy - which is why it
// needs no lock.
var dictionaries = sync.OnceValue(func() map[string]map[string]string {
	all := map[string]map[string]string{}

	for _, language := range Languages()[1:] {
		words := map[string]string{}

		// A file that does not read is a broken build, which the tests stop
		// before it ships.
		if body, ok := File(language); ok {
			_ = json.Unmarshal(body, &words)
		}

		all[language] = words
	}

	return all
})

// Dictionary is a language's dictionary: empty for English and for a language
// there is none of, so a lookup in it falls back to the English it carries. It
// is the caller's own copy.
func Dictionary(language string) map[string]string {
	words := maps.Clone(dictionaries()[language])
	if words == nil {
		words = map[string]string{}
	}

	return words
}

// Name is what a language calls itself, which is what somebody looking for
// their own language looks for: its dictionary's language.name, and English for
// English.
func Name(language string) string {
	if language == English {
		return "English"
	}

	if name := dictionaries()[language]["language.name"]; name != "" {
		return name
	}

	return language
}

// englishFillers are English's fillers; every other language names its own as
// filler.words.
const englishFillers = "about above after again against all also and another any are because been before being below between " +
	"both but can cannot could did does doing during each few for from further get gets getting had has " +
	"have having hello her here hers him his how into its just may might more most must not now off once " +
	"only other our out over own please same she should since some such than thanks that the their them " +
	"then there these they this those through too under until very was were what when where which while " +
	"who whom why will with within without working works would you your yours"

var fillers = sync.OnceValue(func() map[string]bool {
	all := map[string]bool{}

	for _, language := range Languages() {
		for _, word := range strings.Fields(For(language).Text("filler.words", englishFillers)) {
			all[word] = true
		}
	}

	return all
})

// Filler says whether a word, in lower case, says nothing about what a text is
// about: the words that hold a sentence together - the, not, und - and those most
// tickets say whatever they are about, works among them. A word any language names
// is one, because a text does not say which language it is in.
func Filler(word string) bool {
	return fillers()[word]
}

// Fill puts values into a sentence where it says {0}, {1} ..., as the web
// interface's fillIn does; a place there is no value for is left as it stands.
func Fill(sentence string, values ...string) string {
	if len(values) == 0 {
		return sentence
	}

	var out strings.Builder

	for rest := sentence; rest != ""; {
		before, after, found := strings.Cut(rest, "{")
		out.WriteString(before)

		if !found {
			break
		}

		digits, tail, closed := strings.Cut(after, "}")

		at, err := strconv.Atoi(digits)
		if !closed || err != nil || at < 0 || at >= len(values) {
			out.WriteString("{")

			rest = after

			continue
		}

		out.WriteString(values[at])

		rest = tail
	}

	return out.String()
}

// Translator says things in one language.
type Translator struct {
	words map[string]string
}

// For is a Translator for a language. One there is no dictionary for says
// everything in English.
func For(language string) Translator {
	return Translator{words: dictionaries()[language]}
}

// Text is what a key says in this language, or english where the dictionary
// has nothing for it, with values put in where it says {0}, {1} ...
func (t Translator) Text(key, english string, values ...string) string {
	sentence, ok := t.words[key]
	if !ok {
		sentence = english
	}

	return Fill(sentence, values...)
}

// Number writes a figure to two places, the way the web interface writes one in
// this language: 1,234.50 in English and 1.234,50 in German - with the point
// and the grouping a dictionary names as number.point and number.group.
func (t Translator) Number(v float64) string {
	whole, fraction, _ := strings.Cut(strconv.FormatFloat(math.Abs(v), 'f', 2, 64), ".")

	sign := ""
	if v < 0 && (whole != "0" || fraction != "00") {
		sign = "-"
	}

	return sign + t.grouped(whole) + t.Text("number.point", ".") + fraction
}

// Count writes how many there are of something, grouped as Number groups a
// figure: 1,234 in English and 1.234 in German.
func (t Translator) Count(of uint) string {
	return t.grouped(strconv.FormatUint(uint64(of), 10))
}

// grouped puts what this language groups a figure with between every three of
// its digits.
func (t Translator) grouped(digits string) string {
	group := t.Text("number.group", ",")

	var out strings.Builder

	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteString(group)
		}

		out.WriteRune(digit)
	}

	return out.String()
}

// Day writes a calendar day the way this language writes one: 2026-08-27 in
// English and 27.08.2026 in German - in the Go layout a dictionary names as
// layout.day.
func (t Translator) Day(day time.Time) string {
	return day.Format(t.Text("layout.day", time.DateOnly))
}

// Moment writes a day and the time on it, for a line saying when something was
// made: the day as Day writes it, then the time in the layout a dictionary names
// as layout.time.
func (t Translator) Moment(at time.Time) string {
	return t.Day(at) + " " + at.Format(t.Text("layout.time", "15:04"))
}
