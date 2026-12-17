//go:build browser

package browser

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/chromedp/chromedp"
)

// Pointing the database card at a SQLite file that is not there asks before it
// keeps it, and says so beforehand when the connection is tested.
//
// The next start would set up a new, empty installation in that file, and a
// mistyped name looks exactly like one to be made - so the maintainer chose on
// 2026-12-03 for this to be confirmed. Declined, nothing is kept; confirmed, the
// connection is kept and the file is still left for the next start to make,
// because until this the card's own probe made it.
func TestTheDatabaseCardAsksBeforeItKeepsANewInstallation(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))

	// The card is filled from the server after it is on screen, and that answer
	// overwrites every field; see TestAFailedConnectionSaysSoInGermanAndKeepsTheDetail.
	p.waitForFilled("#datasource-active")

	// Typed the way a person types, so that the form counts as being edited and a
	// late refill leaves the name alone - and the refill forced, so that this does
	// not depend on whether it lands before or after.
	p.run("name a file that is not there", chromedp.Evaluate(`(() => {
		const name = document.querySelector('#form-datasource').elements.name;

		name.value = 'elsewhere';
		name.dispatchEvent(new Event('input', { bubbles: true }));
	})()`, nil))
	p.run("reload the card underneath it", chromedp.Evaluate(`loadAdmin()`, nil, awaitPromise))

	p.run("test it", p.click("#datasource-test"))
	p.waitForText("#datasource-test-result", "The file does not exist yet")

	stored := func() (bool, string) {
		var shown struct {
			Stored bool   `json:"stored"`
			Name   string `json:"name"`
		}

		var raw string

		p.run("read the stored connection", chromedp.Evaluate(
			`(async () => JSON.stringify(await api('/settings/datasource')))()`, &raw, awaitPromise))

		if err := json.Unmarshal([]byte(raw), &shown); err != nil {
			t.Fatalf("reading the stored connection: %v; %s", err, raw)
		}

		return shown.Stored, shown.Name
	}

	p.run("save it", p.click(`#form-datasource button[type="submit"]`))
	p.waitForText(".confirm-card h2", "Set up a new installation?")
	p.waitForText(".confirm-card", "elsewhere.db")
	p.run("decline", p.click(".confirm-card .confirm-actions .secondary"))
	p.waitGone(".confirm-card")

	if kept, name := stored(); kept {
		t.Errorf("declining kept the connection to %q anyway", name)
	}

	p.run("save it again", p.click(`#form-datasource button[type="submit"]`))
	p.run("confirm", p.click(".confirm-card .confirm-proceed"))
	p.waitGone(".confirm-card")

	p.waitFor("the connection to be kept", func() bool {
		kept, name := stored()

		return kept && name == "elsewhere"
	})

	if _, err := os.Stat(filepath.Join(p.app.Dir(), "elsewhere.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the card made the file instead of leaving it to the next start (%v)", err)
	}
}
