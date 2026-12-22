package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// namedPlaceholder is a placeholder as a document names it: written plainly, as
// a page escapes it, or as JSON escapes it.
var namedPlaceholder = regexp.MustCompile(`(?:<|&lt;|\\u003c)QBD_([A-Z]+)(?:_([A-Za-z0-9_]+))?(?:>|&gt;|\\u003e)`)

// TestEveryPlaceholderTheDocumentsNameIsFilled reads every placeholder the
// interface, the API's description and the dictionaries name, and those of
// what an installation is given - the shipped text modules, the usual
// notifications and the demo - and asks the family it belongs to for its word.
// A word the family does not know is written as a dash, and a family the code
// does not know leaves the placeholder in the text as it stands, to be sent to
// a customer - so an example naming either teaches somebody a placeholder that
// does not work, and a shipped text naming either sends it.
func TestEveryPlaceholderTheDocumentsNameIsFilled(t *testing.T) {
	families := map[string]map[string]string{
		"TICKET":  ticketSurroundings{ticket: &model.Ticket{}}.words(""),
		"CURRENT": writing{account: &model.User{}}.words(),
		"QUEUE":   queueWords(&model.Queue{}, model.MailAddress{}),
	}

	asset := filepath.Join("..", "..", "..", "interface", "web", "asset")
	documents := []string{
		filepath.Join(asset, "openapi.json"), filepath.Join(asset, "index.html"),
		filepath.Join("..", "..", "..", "infrastructure", "persistence", "migration", "migration.go"),
		"notification_usual.go", "demo_content.go",
	}

	for _, pattern := range []string{
		filepath.Join(asset, "*.js"), filepath.Join("..", "..", "..", "support", "i18n", "locale", "*.json"),
	} {
		found, err := filepath.Glob(pattern)
		if err != nil || len(found) == 0 {
			t.Fatalf("found %v as %s (%v)", found, pattern, err)
		}

		documents = append(documents, found...)
	}

	for _, document := range documents {
		text, err := os.ReadFile(document)
		if err != nil {
			t.Fatal(err)
		}

		for _, named := range namedPlaceholder.FindAllStringSubmatch(string(text), -1) {
			words, family := families[named[1]]
			key := strings.ToLower(named[2])

			_, known := words[key]
			if family && named[1] == "TICKET" && strings.HasPrefix(key, "dynamicfield_") {
				known = true
			}

			switch {
			case !family:
				t.Errorf("%s names %s, of a family nothing fills", filepath.Base(document), named[0])
			case !known:
				t.Errorf("%s names %s, which its family writes as a dash", filepath.Base(document), named[0])
			}
		}
	}
}
