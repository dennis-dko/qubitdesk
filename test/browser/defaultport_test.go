//go:build browser

package browser

import (
	"context"
	"fmt"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"

	"github.com/dennis-dko/timepulse/test/harness"
)

// A port filled in for the type of database chosen before is that type's.
//
// Both screens that describe a connection fill in the port of the type chosen,
// so that it does not have to be looked up - and filled it only into an empty
// box. Somebody who chose PostgreSQL first and then MySQL was left with 5432, a
// value nobody had typed, beside a type it does not belong to; the test of the
// connection then answered with a refusal from a port the page had picked. A
// port somebody typed is theirs, and stays.
func TestTheDefaultPortFollowsTheTypeOfDatabaseOnTheInstaller(t *testing.T) {
	t.Parallel()

	app := harness.StartUnconfigured(t)

	ctx, done := installerInGerman(t, app)
	defer done()

	portAfterChoosing(ctx, t, "#dialect", "#port")
}

func TestTheDefaultPortFollowsTheTypeOfDatabaseOnTheSettingsCard(t *testing.T) {
	t.Parallel()

	p := open(t)
	p.readyAdmin()

	p.run("open Settings", p.openFromTheAccount("admin"),
		p.click(`#admin-tabs [data-card-tab="data"]`),
		chromedp.WaitVisible("#form-datasource", chromedp.ByID))

	p.waitForFilled("#datasource-active")

	portAfterChoosing(p.ctx, t, `#form-datasource [name="dialect"]`, `#form-datasource [name="port"]`)
}

// portAfterChoosing picks types with the arrow keys, which is a person choosing -
// the settings card tells that apart from a value a script sets - and reads the
// port after each. Arrows rather than letters: a select reads letters typed
// within a second of each other as one word to search for.
func portAfterChoosing(ctx context.Context, t *testing.T, dialect, port string) {
	t.Helper()

	choose := func(want, wantPort string) {
		t.Helper()

		var at int

		if err := chromedp.Run(ctx,
			chromedp.Evaluate(fmt.Sprintf(`[...document.querySelector(%q).options].map((o) => o.value).indexOf(%q) - `+
				`document.querySelector(%q).selectedIndex`, dialect, want, dialect), &at),
			chromedp.Focus(dialect, chromedp.ByQuery),
		); err != nil {
			t.Fatalf("finding %s: %v", want, err)
		}

		key := kb.ArrowDown
		if at < 0 {
			key, at = kb.ArrowUp, -at
		}

		for range at {
			if err := chromedp.Run(ctx, chromedp.KeyEvent(key)); err != nil {
				t.Fatalf("choosing %s: %v", want, err)
			}
		}

		var chosen, got string

		if err := chromedp.Run(ctx,
			chromedp.Value(dialect, &chosen, chromedp.ByQuery),
			chromedp.Value(port, &got, chromedp.ByQuery),
		); err != nil {
			t.Fatalf("reading after choosing %s: %v", want, err)
		}

		if chosen != want {
			t.Fatalf("the keys chose %q, not %q", chosen, want)
		}

		if got != wantPort {
			t.Errorf("with %s chosen the port reads %q, want %q", chosen, got, wantPort)
		}
	}

	choose("postgres", "5432")
	choose("mysql", "3306")
	choose("sqlite", "") // a file has no port, and the server type's goes with it
	choose("postgres", "5432")

	if err := chromedp.Run(ctx,
		chromedp.Evaluate(fmt.Sprintf(`document.querySelector(%q).value = ''`, port), nil),
		chromedp.Focus(port, chromedp.ByQuery),
		chromedp.SendKeys(port, "15432", chromedp.ByQuery),
	); err != nil {
		t.Fatalf("typing a port: %v", err)
	}

	choose("mysql", "15432")
}
