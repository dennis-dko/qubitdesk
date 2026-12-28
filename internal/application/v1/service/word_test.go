package service_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
)

// What the services say themselves they say in every language. Under substitute. and
// print. are the words nobody else says, so a language has none there that no service
// writes any more; the rest they borrow from the page, whose English
// TestOneKeySaysOneThing holds them to.
func TestEveryWordTheServicesSayIsInEveryDictionary(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	said := map[string]bool{}
	lookup := regexp.MustCompile(`\.Text\("([^"]+)"`)

	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		source, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}

		for _, match := range lookup.FindAllStringSubmatch(string(source), -1) {
			said[match[1]] = true
		}
	}

	for _, language := range i18n.Languages()[1:] {
		words := i18n.Dictionary(language)

		for key := range said {
			if words[key] == "" {
				t.Errorf("the services say something by %s and %s has no words for it", key, language)
			}
		}

		for _, own := range []string{"substitute.", "print."} {
			found := 0

			for key := range words {
				if strings.HasPrefix(key, own) {
					found++

					if !said[key] {
						t.Errorf("%s has %s, which no service says any more", language, key)
					}
				}
			}

			if found == 0 {
				t.Errorf("%s has nothing under %s; this case is reading the wrong place", language, own)
			}
		}
	}
}
