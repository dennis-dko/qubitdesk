//go:build browser

package browser

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// The installer says in its reader's language what a database holds: why
// another application's database is refused, and that a file which does not
// exist yet becomes a new installation once saved.
//
// Both come out of the page's own dictionary, looked up by what the server
// answered - a refusal by its code, a working connection by what the test found
// - so a key the page has no entry for is said in English on a screen that is
// otherwise German, and a field the page reads under the wrong name says nothing
// at all, which no translation test can see.
func TestTheInstallerSaysInGermanWhatTheDatabaseHolds(t *testing.T) {
	t.Parallel()

	app := harness.StartUnconfigured(t)

	foreign := harness.AnotherDatabase(t)
	if _, err := foreign.DB.Exec("CREATE TABLE ledger (id INTEGER)"); err != nil {
		t.Fatal(err)
	}

	foreignName, _ := foreign.Card["name"].(string)
	missingName := filepath.Join(tempdir.New(t), "fresh")

	ctx, done := installerInGerman(t, app)
	defer done()

	tested := func(name string) string {
		t.Helper()

		quoted, _ := json.Marshal(filepath.ToSlash(name))

		var said string

		if err := chromedp.Run(ctx,
			chromedp.Evaluate(
				`document.querySelector('#token').value = '`+setupToken(t, app)+`';`+
					`document.querySelector('#name').value = `+string(quoted), nil),
			whatTheInstallerSays("#test", &said),
		); err != nil {
			t.Fatalf("testing %s in the installer: %v", name, err)
		}

		return said
	}

	if said := tested(foreignName); !strings.Contains(said, "Tabellen, die nicht zu QubitDesk gehören") {
		t.Errorf("another application's database is refused as %q, which does not say in German why", said)
	}

	if said := tested(missingName); !strings.Contains(said, "Die Verbindung funktioniert.") ||
		!strings.Contains(said, "Die Datei gibt es noch nicht") {
		t.Errorf("a file that does not exist yet is tested as %q, which does not say in German "+
			"that saving makes a new installation of it", said)
	}
}
