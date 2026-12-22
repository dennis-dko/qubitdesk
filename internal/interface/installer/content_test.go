package installer

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// contentChain is the chain the cases measure against: QubitDesk's first
// migration, one in between and the newest.
var contentChain = appconfig.NewChain([]int64{20260730120000, 20261001000000, 20261202010000})

// installerOn is an installer that writes what it accepts into a folder of the
// case's own and reads what a database holds against contentChain.
func installerOn(t *testing.T) *server {
	t.Helper()

	return &server{
		cfg: Config{
			Token: "the-token", DatasourceFile: filepath.Join(tempdir.New(t), "datasource.json"),
			Chain: contentChain, Logf: t.Logf,
		},
		done: make(chan handover, 1),
	}
}

// sqliteHolding is the answer naming a SQLite file that holds what the
// statements put there, or one that does not exist where there are none.
func sqliteHolding(t *testing.T, statements ...string) (answer, file string) {
	t.Helper()

	name := filepath.ToSlash(filepath.Join(tempdir.New(t), "elsewhere"))
	answer = `{"dialect":"sqlite","name":"` + name + `"}`

	if len(statements) == 0 {
		return answer, name + ".db"
	}

	db, err := sql.Open("sqlite", "file:"+name+".db")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	return answer, name + ".db"
}

// emptyFile is a statement that leaves a SQLite file existing and empty.
const emptyFile = "VACUUM"

// sent is what the installer answered to body at path.
func sent(t *testing.T, s *server, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	handler := map[string]http.HandlerFunc{"/install/test": s.test, "/install/save": s.save}[path]

	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("X-Setup-Token", "the-token")

	rec := httptest.NewRecorder()
	handler(rec, req)

	return rec
}

// A database the start could not use is refused by the installer, on its test
// and on its save, with a code its page has a sentence for.
//
// The installer probed a connection and nothing more, so it accepted another
// application's database - whose tables end the start on its first migration,
// GoFr rolling it back and ending the process - and a later version's schema,
// which this version runs against blind because GoFr finds nothing above the
// newest migration applied. Either way the process it hands over to does not
// serve this screen again: the connection is written down, and every start opens
// it.
func TestTheInstallerRefusesADatabaseTheStartCouldNotUse(t *testing.T) {
	foreign, _ := sqliteHolding(t, "CREATE TABLE ledger (id INTEGER)")
	newer, _ := sqliteHolding(t,
		"CREATE TABLE gofr_migrations (version BIGINT)",
		"INSERT INTO gofr_migrations (version) VALUES (20260730120000)",
		"INSERT INTO gofr_migrations (version) VALUES (99991231235959)",
		"CREATE TABLE users (id INTEGER)")

	s := installerOn(t)

	for _, c := range []struct{ what, body, code string }{
		{"another application's database", foreign, "datasourceForeign"},
		{"a later version's database", newer, "datasourceNewerSchema"},
	} {
		for _, path := range []string{"/install/test", "/install/save"} {
			rec := sent(t, s, path, c.body)

			if answer := refusalOf(t, rec); rec.Code != http.StatusBadRequest || answer.Code != c.code {
				t.Errorf("%s: %s answered %d %q, want %d %s: %s",
					c.what, path, rec.Code, answer.Code, http.StatusBadRequest, c.code, rec.Body)
			}
		}
	}

	if _, err := os.Stat(s.cfg.DatasourceFile); !errors.Is(err, os.ErrNotExist) || s.saved {
		t.Errorf("a refused database was written down for the start to open (%v)", err)
	}
}

// What a database holds is said by the installer's test, and a database the
// start can use is accepted whatever it holds: an installation of this version
// or an earlier one is taken over as it is - which is how a binary that lost its
// connection file finds its installation again - and an empty database or a file
// that does not exist yet becomes a new one, which is what this screen is for and
// is not asked about.
//
// The test reads a missing file without making it: the probe it replaced opened
// it the way the driver does, which creates it, so the screen left an empty file
// behind for every name somebody tried.
func TestTheInstallerSaysWhatTheDatabaseHolds(t *testing.T) {
	for _, c := range []struct {
		what       string
		statements []string
		contents   string
	}{
		{"an installation of this version", []string{
			"CREATE TABLE gofr_migrations (version BIGINT)",
			"INSERT INTO gofr_migrations (version) VALUES (20260730120000)",
			"INSERT INTO gofr_migrations (version) VALUES (20261202010000)",
			"CREATE TABLE users (id INTEGER)",
		}, "current"},
		{"an earlier version's installation", []string{
			"CREATE TABLE gofr_migrations (version BIGINT)",
			"INSERT INTO gofr_migrations (version) VALUES (20260730120000)",
			"CREATE TABLE users (id INTEGER)",
		}, "older"},
		{"an empty database", []string{emptyFile}, "empty"},
		{"a file that does not exist yet", nil, "missing"},
	} {
		body, file := sqliteHolding(t, c.statements...)
		s := installerOn(t)

		rec := sent(t, s, "/install/test", body)

		var tested struct {
			OK       bool   `json:"ok"`
			Contents string `json:"contents"`
		}

		if err := json.Unmarshal(rec.Body.Bytes(), &tested); err != nil || rec.Code != http.StatusOK ||
			!tested.OK || tested.Contents != c.contents {
			t.Errorf("%s: the test answered %d %s, want ok and contents %q",
				c.what, rec.Code, rec.Body, c.contents)
		}

		if _, err := os.Stat(file); c.statements == nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the test made the file it was asked about (%v)", c.what, err)
		}

		if rec := sent(t, s, "/install/save", body); rec.Code != http.StatusOK {
			t.Errorf("%s: the save answered %d %s, want it accepted", c.what, rec.Code, rec.Body)
		}
	}
}
