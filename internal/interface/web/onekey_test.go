package web_test

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// A translation key says one thing.
//
// One translation serves every place a key is used, so a key written over two
// different Englishes is translated as one of them in both. Three had drifted that
// way: the spreadsheet cards' "cancel" borrowed the forms' "cancel editing", and a
// German import card offered "Bearbeiten abbrechen" with nothing being edited; a
// passkey that was not created and one that was not used shared a sentence, so a
// German reader who stopped adding one was told it "wurde nicht verwendet"; and the
// passkeys table took the add form's "Name for this device", which German renders
// as "Name für dieses Gerät" above every device's name.
//
// The English is read where it is written: an element's own text for data-i18n, the
// text of an element the script builds with a data-i18n of its own, and the text
// beside a key wherever the script writes the two together - a t('key', '...')
// lookup, a swapTheLabel, a table t() is asked from later. Read from the lookups
// alone, the team form went on offering "Add a queue" and the reports "Queue" when
// the markup had long said "team". What the services say themselves - on paper, in a
// notification - borrows the page's words and is read with them.
func TestOneKeySaysOneThing(t *testing.T) {
	said := map[string]map[string]bool{}

	note := func(key, english string) {
		english = strings.Join(strings.Fields(html.UnescapeString(english)), " ")
		if english == "" {
			return
		}

		if said[key] == nil {
			said[key] = map[string]bool{}
		}

		said[key][english] = true
	}

	for _, m := range regexp.MustCompile(`data-i18n="([^"]+)"[^>]*>([^<]*)`).FindAllStringSubmatch(asset(t, "/"), -1) {
		note(m[1], m[2])
	}

	code := withoutScriptComments(pageScript(t))

	for _, pattern := range []string{
		`'([a-z]\w*(?:\.[\w-]+)+)'\s*,\s*'((?:[^'\\]|\\.)*)'`,
		`'data-i18n':\s*'([^']+)'[^}]*?\btext:\s*'((?:[^'\\]|\\.)*)'`,
	} {
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(code, -1) {
			// What follows a key among an element's attributes is the next one's name.
			if !strings.HasPrefix(m[2], "data-i18n") {
				note(m[1], strings.ReplaceAll(m[2], `\'`, `'`))
			}
		}
	}

	if len(said) < 100 {
		t.Fatalf("read the English of only %d keys; this case is no longer reading the assets", len(said))
	}

	for channel, words := range scriptWords(t, "CHANNEL_TITLES") {
		note("channel."+channel, words)
	}

	for key, englishes := range saidByTheServices(t) {
		for _, english := range englishes {
			note(key, english)
		}
	}

	var keys []string

	for key, englishes := range said {
		if len(englishes) > 1 {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)

	for _, key := range keys {
		var versions []string

		for english := range said[key] {
			versions = append(versions, strconv.Quote(english))
		}

		sort.Strings(versions)

		t.Errorf("%s is written over %d different Englishes, and translated as one of them "+
			"in all: %s", key, len(versions), strings.Join(versions, ", "))
	}
}

// saidByTheServices is the English of every key the services say something by, in all
// the places they say it: on paper, and in what a notification adds to its text.
func saidByTheServices(t *testing.T) map[string][]string {
	t.Helper()

	sources, err := filepath.Glob(filepath.Join("..", "..", "application", "v1", "service", "*.go"))
	if err != nil {
		t.Fatal(err)
	}

	said := map[string][]string{}
	lookup := regexp.MustCompile(`\.Text\("([a-z]\w*(?:\.[\w-]+)+)",\s*("(?:[^"\\]|\\.)*")`)

	for _, source := range sources {
		written, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}

		for _, m := range lookup.FindAllStringSubmatch(string(written), -1) {
			english, err := strconv.Unquote(m[2])
			if err != nil {
				t.Fatal(err)
			}

			said[m[1]] = append(said[m[1]], english)
		}
	}

	if len(said) < 30 {
		t.Fatalf("read only %d keys the services say something by; this case is no longer reading them", len(said))
	}

	return said
}
