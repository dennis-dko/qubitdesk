package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// shippedAttributes reads what the class definitions that ship call their
// attributes, out of the migration that seeds them: by key, each name one has,
// because two of them are called something else in one class than in another.
func shippedAttributes(t *testing.T) map[string]map[string]bool {
	t.Helper()

	const seeds = "seedClassDefinitions"

	source := seedSource(t, seeds)
	names := map[string]map[string]bool{}
	add := func(key, name string) {
		if names[key] == nil {
			names[key] = map[string]bool{}
		}

		names[key][name] = true
	}

	written := regexp.MustCompile(`\bseed(?:Of\("\w+", |(?:Section|Text|Catalog|Reference)\()"(\w+)", "([^"]+)"`).
		FindAllSubmatch(source, -1)
	for _, match := range written {
		add(string(match[1]), string(match[2]))
	}

	// The network's interface is written once, with its name left to the class.
	interfaces := regexp.MustCompile(`\bnetwork\("([^"]+)", \d+\)`).FindAllSubmatch(source, -1)
	for _, match := range interfaces {
		add("NIC", string(match[1]))
	}

	// One written another way would be missing from what this holds without a word.
	calls := regexp.MustCompile(`\bseed(?:Of|Section|Text|Catalog|Reference)\(`).FindAll(source, -1)
	if len(interfaces) == 0 || len(written)+1 != len(calls) {
		t.Fatalf("read %d of the %d attributes %s writes, and %d names of the network's interface",
			len(written), len(calls), seeds, len(interfaces))
	}

	return names
}

// attributeWords is what the page translates of the attributes that ship: the
// English name by its word, which is the attribute's key, with a word of its own
// behind it for the second name of one.
func attributeWords(t *testing.T) map[string]string {
	t.Helper()

	return scriptWords(t, "SHIPPED_ATTRIBUTE_NAMES")
}

// Every attribute of the class definitions that ship is named in German, by each
// name it has in them, and the page keeps no word for one that does not ship. It
// translates a name only while that is the one the attribute shipped with, so a
// word it spelled differently would never be said.
func TestEveryShippedAttributeIsNamedInBothLanguages(t *testing.T) {
	dict, ok := dictionaries(t)["de"]
	if !ok {
		t.Fatal("there is no German dictionary")
	}

	names, said := shippedAttributes(t), map[string]bool{}

	for word, english := range attributeWords(t) {
		key, _, _ := strings.Cut(word, ".")
		if said[key+" "+english] || !names[key][english] {
			t.Errorf("SHIPPED_ATTRIBUTE_NAMES has %q for %s, which no definition calls it, or a second time", english, word)
		}

		said[key+" "+english] = true

		if dict["attribute."+word] == "" {
			t.Errorf("the shipped attribute %s has no German name (attribute.%s)", key, word)
		}
	}

	for key, called := range names {
		for english := range called {
			if !said[key+" "+english] {
				t.Errorf("SHIPPED_ATTRIBUTE_NAMES does not know that %s ships as %q", key, english)
			}
		}
	}
}
