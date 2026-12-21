package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// shippedFields reads the fields an installation ships, out of the migration
// that seeds them: each name with the English label it ships with, and each
// option it offers as name.key with the English it ships with.
func shippedFields(t *testing.T) (labels, options map[string]string) {
	t.Helper()

	list := seedList(t, "seedShippedDynamicFields")
	labels, options = map[string]string{}, map[string]string{}

	entry := regexp.MustCompile(`(?s)\{"([A-Za-z]+)", "([^"]+)", "[a-z]+", "[a-z]+", (.*?), (?:true|false)\}`)
	option := regexp.MustCompile(`"key":"([^"]+)","label":"([^"]+)"`)

	for _, match := range entry.FindAllSubmatch(list, -1) {
		name := string(match[1])
		labels[name] = string(match[2])

		for _, offered := range option.FindAllSubmatch(match[3], -1) {
			options[name+"."+string(offered[1])] = string(offered[2])
		}
	}

	if len(labels) == 0 {
		t.Fatal("read no fields out of seedShippedDynamicFields")
	}

	return labels, options
}

// shippedFieldWord reports whether key names a field that ships or an option
// one offers: the script looks those up as t(`fieldlabel.${name}`) and
// t(`fieldoption.${name}.${key}`) while a field keeps the words it shipped
// with, so no literal mentions them. TestEveryShippedFieldIsNamedInBothLanguages
// holds them to the migration that seeds them.
func shippedFieldWord(key string, labels, options map[string]string) bool {
	if name, isLabel := strings.CutPrefix(key, "fieldlabel."); isLabel {
		_, known := labels[name]

		return known
	}

	if option, isOption := strings.CutPrefix(key, "fieldoption."); isOption {
		_, known := options[option]

		return known
	}

	return false
}

// scriptWords reads one of the script's tables of English words as key and
// word, a nested table's keys joined to their table's by a dot.
func scriptWords(t *testing.T, table string) map[string]string {
	t.Helper()

	body := regexp.MustCompile(`(?s)const ` + table + ` = \{(.*?)\n\};`).FindStringSubmatch(asset(t, "/app.js"))
	if body == nil {
		t.Fatalf("app.js has no %s", table)
	}

	words := map[string]string{}
	pair := regexp.MustCompile(`(?m)^\s*(?:'([^']+)'|([A-Za-z-]+)): '([^']*)',`)
	nested := regexp.MustCompile(`(?s)([A-Za-z]+): \{(.*?)\n  \},`)

	inner := nested.FindAllStringSubmatch(body[1], -1)
	for _, group := range inner {
		for _, match := range pair.FindAllStringSubmatch(group[2], -1) {
			words[group[1]+"."+match[1]+match[2]] = match[3]
		}
	}

	if len(inner) == 0 {
		for _, match := range pair.FindAllStringSubmatch(body[1], -1) {
			words[match[1]+match[2]] = match[3]
		}
	}

	return words
}

// Every field that ships, and every option one offers, is named in German, and
// the script's English for it is the English the migration seeds: the screen
// translates a label only while it is the one shipped, so a word the script
// spells differently would never be translated, and one the script keeps for a
// field that no longer ships is a word nobody notices is wrong.
func TestEveryShippedFieldIsNamedInBothLanguages(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("there is no German dictionary")
	}

	labels, options := shippedFields(t)

	for table, want := range map[string]map[string]string{
		"SHIPPED_FIELD_LABELS":  labels,
		"SHIPPED_FIELD_OPTIONS": options,
	} {
		got := scriptWords(t, table)

		for key, english := range want {
			if got[key] != english {
				t.Errorf("%s says %q for %s; the migration ships %q", table, got[key], key, english)
			}
		}

		for key := range got {
			if _, ships := want[key]; !ships {
				t.Errorf("%s names %s, which does not ship", table, key)
			}
		}
	}

	for name := range labels {
		if dict["fieldlabel."+name] == "" {
			t.Errorf("the shipped field %s has no German label (fieldlabel.%s)", name, name)
		}
	}

	for option := range options {
		if dict["fieldoption."+option] == "" {
			t.Errorf("the shipped option %s has no German word (fieldoption.%s)", option, option)
		}
	}
}
