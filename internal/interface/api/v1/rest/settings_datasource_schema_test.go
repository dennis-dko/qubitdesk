package rest

import (
	"database/sql"
	"errors"
	"net/http"
	"os"
	"testing"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// schemaChain is the chain the cases measure against: QubitDesk's first
// migration, one in between and the newest.
var schemaChain = appconfig.NewChain([]int64{20260730120000, 20261001000000, 20261202010000})

// schemaHandler is the settings handler running on a database of its own in the
// working directory, which every case changes into a folder of its own first.
func schemaHandler() *SettingsHandler {
	return NewSettingsHandler(nil, NewAuthorizer(false), nil, "sqlite", appconfig.Telemetry{}, "test", nil, nil).
		WithRunningConnection(appconfig.Datasource{Dialect: "sqlite", Name: "qubitdesk.db"}).
		WithMigrationChain(schemaChain)
}

// sqliteWith makes the SQLite file name.db holding what the statements put there.
func sqliteWith(t *testing.T, name string, statements ...string) {
	t.Helper()

	db, err := sql.Open("sqlite", "file:"+name+".db")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}

	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// refusedWith asks that err is a refusal with the status and the code given.
func refusedWith(t *testing.T, err error, status int, code string) {
	t.Helper()

	var coded interface {
		StatusCode() int
		Response() map[string]any
	}

	if !errors.As(err, &coded) {
		t.Fatalf("answered %v, want %d %s", err, status, code)
	}

	if got := coded.Response()["code"]; got != code || coded.StatusCode() != status {
		t.Errorf("answered %d %v, want %d %s", coded.StatusCode(), got, status, code)
	}
}

// nothingStored asks that no connection was written for the next start.
func nothingStored(t *testing.T) {
	t.Helper()

	if _, err := os.Stat(appconfig.DatasourceFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refused connection was written to %s anyway (%v)", appconfig.DatasourceFile, err)
	}
}

// A database the next start could not use is not saved, though it answers.
//
// A later version's schema is used blind: GoFr runs only the migrations above the
// newest one applied, so the start runs nothing and meets tables this version was
// not written for. Another application's tables end the start on the first
// migration, which creates a table under a name already taken - and an
// installation that does not come back cannot be put right from a browser.
//
// Not parallel, because the stored connection is written to the working
// directory.
func TestADatabaseTheNextStartCouldNotUseIsNotSaved(t *testing.T) {
	t.Chdir(tempdir.New(t))

	sqliteWith(t, "foreign", "CREATE TABLE users (id INTEGER)")
	sqliteWith(t, "newer",
		"CREATE TABLE gofr_migrations (version BIGINT)",
		"INSERT INTO gofr_migrations VALUES (20260730120000)",
		"INSERT INTO gofr_migrations VALUES (20270101000000)",
		"CREATE TABLE users (id INTEGER)")

	h := schemaHandler()

	_, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"foreign"}`))
	refusedWith(t, err, http.StatusConflict, "datasourceForeign")

	_, err = h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"newer"}`))
	refusedWith(t, err, http.StatusConflict, "datasourceNewerSchema")

	// A confirmation is about an empty database and confirms nothing else.
	_, err = h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"foreign","confirmEmpty":true}`))
	refusedWith(t, err, http.StatusConflict, "datasourceForeign")

	nothingStored(t)
}

// An empty database is kept only once somebody has said so, because the next
// start sets up a new, empty installation there: none of the accounts, tickets
// or customers of the one in use, and the built-in administrator back on its
// documented password. The maintainer chose on 2026-12-03 for this to be
// confirmed rather than only said.
func TestAnEmptyDatabaseIsKeptOnlyOnceSomebodySaidSo(t *testing.T) {
	t.Chdir(tempdir.New(t))

	sqliteWith(t, "empty")

	h := schemaHandler()

	_, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"empty"}`))
	refusedWith(t, err, http.StatusConflict, "datasourceEmpty")
	nothingStored(t)

	saved, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"empty","confirmEmpty":true}`))
	if err != nil {
		t.Fatalf("saving an empty database once confirmed was refused: %v", err)
	}

	if contents := saved.(map[string]any)["contents"]; contents != appconfig.ContentsEmpty {
		t.Errorf("the save says the database holds %v, want %q", contents, appconfig.ContentsEmpty)
	}

	if _, err := os.Stat(appconfig.DatasourceFile); err != nil {
		t.Errorf("the confirmed connection was not written: %v", err)
	}
}

// A SQLite file that is not there is asked about like an empty database, and is
// not made by asking. A mistyped name looks exactly like a file to be made, and
// until this the card's own probe made it.
func TestASQLiteFileThatIsNotThereIsAskedAboutAndNotMade(t *testing.T) {
	t.Chdir(tempdir.New(t))

	h := schemaHandler()

	_, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"typo"}`))
	refusedWith(t, err, http.StatusConflict, "datasourceFileMissing")
	nothingStored(t)

	if _, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"typo","confirmEmpty":true}`)); err != nil {
		t.Fatalf("saving a file to be made once confirmed was refused: %v", err)
	}

	if _, err := os.Stat("typo.db"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the card made the file instead of leaving it to the next start (%v)", err)
	}
}

// An earlier version's database is saved and says so, because the next start
// brings it up to this version - after which the earlier one cannot use it.
func TestAnEarlierVersionsDatabaseIsSavedAndSaysSo(t *testing.T) {
	t.Chdir(tempdir.New(t))

	sqliteWith(t, "older",
		"CREATE TABLE gofr_migrations (version BIGINT)",
		"INSERT INTO gofr_migrations VALUES (20260730120000)",
		"CREATE TABLE users (id INTEGER)")

	saved, err := schemaHandler().SaveDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"older"}`))
	if err != nil {
		t.Fatalf("saving an earlier version's database was refused: %v", err)
	}

	if contents := saved.(map[string]any)["contents"]; contents != appconfig.ContentsOlder {
		t.Errorf("the save says the database holds %v, want %q", contents, appconfig.ContentsOlder)
	}
}

// Test connection says what the database holds, so that it is known before the
// card is saved: a database the next start could not use comes back as a failure
// with its reason, the others as a success that names what was found.
func TestTheTestButtonSaysWhatTheDatabaseHolds(t *testing.T) {
	t.Chdir(tempdir.New(t))

	sqliteWith(t, "empty")
	sqliteWith(t, "foreign", "CREATE TABLE users (id INTEGER)")

	h := schemaHandler()

	for _, c := range []struct {
		name     string
		ok       bool
		contents appconfig.Contents
		code     string
	}{
		{"empty", true, appconfig.ContentsEmpty, ""},
		{"typo", true, appconfig.ContentsMissing, ""},
		{"foreign", false, "", "datasourceForeign"},
	} {
		answer, err := h.TestDatasource(datasourceRequest(t, `{"dialect":"sqlite","name":"`+c.name+`"}`))
		if err != nil {
			t.Fatalf("testing %s answered an error: %v", c.name, err)
		}

		got := answer.(map[string]any)

		if got["ok"] != c.ok {
			t.Errorf("testing %s answered ok=%v, want %v", c.name, got["ok"], c.ok)
		}

		if c.ok && got["contents"] != c.contents {
			t.Errorf("testing %s says it holds %v, want %q", c.name, got["contents"], c.contents)
		}

		if !c.ok {
			if refusal, _ := got["error"].(map[string]any); refusal["code"] != c.code {
				t.Errorf("testing %s failed with %v, want the code %s", c.name, got["error"], c.code)
			}
		}
	}

	if _, err := os.Stat("typo.db"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("testing a file that is not there made it (%v)", err)
	}
}
