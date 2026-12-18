//go:build integration

package integration

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// holding puts what the statements create into a database.
func holding(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()

	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// recordingTheFirstMigration is the statement recording the migration every
// QubitDesk database records first, which is what tells one from another
// application's.
func recordingTheFirstMigration() string {
	return fmt.Sprintf("INSERT INTO gofr_migrations (version) VALUES (%d)", slices.Min(migration.Versions()))
}

// confirmed is the card with the confirmation of an empty database added.
func confirmed(card map[string]any) map[string]any {
	with := maps.Clone(card)
	with["confirmEmpty"] = true

	return with
}

// The settings card reads what a database holds before it keeps a connection to
// it, on every dialect the suite runs on. The tables are listed by a statement of
// each dialect's own, and one nobody ran against a server has not been tested.
//
// A database the next start could not use is refused: a later version's schema,
// which this version would use blind, and another application's tables, which end
// the start on its first migration. An empty one becomes a new installation at
// that start, so it is kept only once confirmed - the maintainer's choice of
// 2026-12-03 - and an earlier version's is kept with word that the start brings
// it up to this one.
func TestTheSettingsCardReadsWhatTheDatabaseHolds(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	refused := func(what string, card map[string]any, code string) {
		t.Helper()

		saved := admin.api(http.MethodPut, "/settings/datasource", card)

		if got := refusalOf(t, saved); saved.Status != http.StatusConflict || got.Code != code {
			t.Errorf("saving %s answered %d %q, want %d %s: %s",
				what, saved.Status, got.Code, http.StatusConflict, code, saved.Body)
		}
	}

	keptAs := func(what string, card map[string]any, want string) {
		t.Helper()

		var saved struct {
			Contents string `json:"contents"`
		}

		admin.must(admin.api(http.MethodPut, "/settings/datasource", card), http.StatusOK).Data(t, &saved)

		if saved.Contents != want {
			t.Errorf("saving %s says it holds %q, want %q", what, saved.Contents, want)
		}
	}

	testedAs := func(what string, card map[string]any, contents, code string) {
		t.Helper()

		var probed struct {
			OK       bool    `json:"ok"`
			Contents string  `json:"contents"`
			Error    refusal `json:"error"`
		}

		admin.must(admin.api(http.MethodPost, "/settings/datasource/test", card),
			http.StatusOK, http.StatusCreated).Data(t, &probed)

		if probed.Contents != contents || probed.Error.Code != code || probed.OK != (code == "") {
			t.Errorf("testing %s answered ok=%v contents=%q code=%q, want contents=%q code=%q",
				what, probed.OK, probed.Contents, probed.Error.Code, contents, code)
		}
	}

	foreign := harness.AnotherDatabase(t)
	holding(t, foreign.DB, "CREATE TABLE ledger (id INTEGER)")

	newer := harness.AnotherDatabase(t)
	holding(t, newer.DB,
		"CREATE TABLE gofr_migrations (version BIGINT)",
		recordingTheFirstMigration(),
		"INSERT INTO gofr_migrations (version) VALUES (99991231235959)",
		"CREATE TABLE users (id INTEGER)")

	older := harness.AnotherDatabase(t)
	holding(t, older.DB,
		"CREATE TABLE gofr_migrations (version BIGINT)",
		recordingTheFirstMigration(),
		"CREATE TABLE users (id INTEGER)")

	empty := harness.AnotherDatabase(t)

	refused("another application's database", foreign.Card, "datasourceForeign")
	refused("a later version's database", newer.Card, "datasourceNewerSchema")
	refused("a later version's database, confirmed", confirmed(newer.Card), "datasourceNewerSchema")
	refused("an empty database", empty.Card, "datasourceEmpty")

	testedAs("another application's database", foreign.Card, "", "datasourceForeign")
	testedAs("an empty database", empty.Card, "empty", "")
	testedAs("an earlier version's database", older.Card, "older", "")

	var shown struct {
		Stored bool `json:"stored"`
	}

	admin.must(admin.api(http.MethodGet, "/settings/datasource", nil), http.StatusOK).Data(t, &shown)

	if shown.Stored {
		t.Error("a refused connection was written for the next start to open")
	}

	keptAs("an empty database, confirmed", confirmed(empty.Card), "empty")
	keptAs("an earlier version's database", older.Card, "older")
}

// A SQLite file that is not there is asked about, and neither the card's test
// nor its save makes it: until this the probe opened it the way the driver does,
// which creates a missing file, so a mistyped name passed every check and the
// next start set up a new, empty installation in a file nobody meant to name.
func TestASQLiteFileThatIsNotThereIsAskedAboutAndNotMade(t *testing.T) {
	t.Parallel()

	a := start(t)
	if a.Dialect() != "sqlite" {
		t.Skip("a file is SQLite's; the servers' missing database does not answer")
	}

	admin := a.signInAsAdmin("a-much-better-password")

	name := filepath.Join(tempdir.New(t), "typo")
	card := map[string]any{"dialect": "sqlite", "name": name}

	var probed struct {
		OK       bool   `json:"ok"`
		Contents string `json:"contents"`
	}

	admin.must(admin.api(http.MethodPost, "/settings/datasource/test", card),
		http.StatusOK, http.StatusCreated).Data(t, &probed)

	if !probed.OK || probed.Contents != "missing" {
		t.Errorf("testing a file that is not there answered ok=%v contents=%q, want ok and missing",
			probed.OK, probed.Contents)
	}

	saved := admin.api(http.MethodPut, "/settings/datasource", card)

	if got := refusalOf(t, saved); saved.Status != http.StatusConflict || got.Code != "datasourceFileMissing" {
		t.Errorf("saving a file that is not there answered %d %q, want %d datasourceFileMissing",
			saved.Status, got.Code, http.StatusConflict)
	}

	admin.must(admin.api(http.MethodPut, "/settings/datasource", confirmed(card)), http.StatusOK)

	if _, err := os.Stat(name + ".db"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the card made the file instead of leaving it to the next start (%v)", err)
	}
}

// The installer reads what a database holds before it accepts one, on every
// dialect the suite runs on, against the chain main hands it - which only a case
// on the binary sees, and without which every QubitDesk database reads as another
// application's.
//
// Another application's database and a later version's are refused, on the test
// and on the save: the start can only end on either, and once the connection is
// written down no start serves this screen again to put it right. An installation
// in use is read as this version's, because a binary that has lost its
// connection file finds its installation again through this screen.
func TestTheInstallerReadsWhatTheDatabaseHolds(t *testing.T) {
	t.Parallel()

	env, inUse := harness.SharedDatasource(t)
	start(t, env...)

	foreign := harness.AnotherDatabase(t)
	holding(t, foreign.DB, "CREATE TABLE ledger (id INTEGER)")

	newer := harness.AnotherDatabase(t)
	holding(t, newer.DB,
		"CREATE TABLE gofr_migrations (version BIGINT)",
		recordingTheFirstMigration(),
		"INSERT INTO gofr_migrations (version) VALUES (99991231235959)",
		"CREATE TABLE users (id INTEGER)")

	c := openInstaller(t)

	for _, refused := range []struct {
		what   string
		answer map[string]any
		code   string
	}{
		{"another application's database", foreign.Card, "datasourceForeign"},
		{"a later version's database", newer.Card, "datasourceNewerSchema"},
	} {
		for _, path := range []string{"/install/test", "/install/save"} {
			status, body := c.post(path, c.token, refused.answer)

			if code, _ := body["code"].(string); status != http.StatusBadRequest || code != refused.code {
				t.Errorf("%s: %s answered %d %v, want %d %s",
					refused.what, path, status, body, http.StatusBadRequest, refused.code)
			}
		}
	}

	status, body := c.post("/install/test", c.token, inUse)

	if contents, _ := body["contents"].(string); status != http.StatusOK || contents != "current" {
		t.Errorf("testing an installation in use answered %d %v, want it read as this version's", status, body)
	}

	if _, err := os.Stat(filepath.Join(c.app.Dir(), "configs", "datasource.json")); err == nil {
		t.Error("a refused database was written down for the start to open")
	}
}
