package config

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// chainForTest is a chain of three migrations, the first and the last of which
// the cases below record or go past.
var chainForTest = NewChain([]int64{20261001000000, 20260730120000, 20261202010000})

// sqliteHolding makes a SQLite database in a folder of its own holding what the
// statements put there, and answers the connection the card would name it by.
func sqliteHolding(t *testing.T, statements ...string) Datasource {
	t.Helper()

	name := filepath.Join(tempdir.New(t), "elsewhere")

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

	return Datasource{Dialect: "sqlite", Name: name}
}

// What a database holds is read the way the next start's migrations would meet
// it, because that start is where each kind ends differently: an earlier
// version's schema is brought up to this one, a later version's is left alone
// and used blind, another application's tables end the start on the first
// migration, and an empty database becomes a new installation.
func TestWhatADatabaseHoldsIsReadAgainstTheChain(t *testing.T) {
	const (
		migrations = "CREATE TABLE gofr_migrations (version BIGINT)"
		locks      = "CREATE TABLE gofr_migration_locks (lock_key TEXT)"
		accounts   = "CREATE TABLE users (id INTEGER)"
	)

	for _, c := range []struct {
		what       string
		statements []string
		want       Contents
	}{
		{"nothing at all", nil, ContentsEmpty},
		{"only GoFr's own bookkeeping", []string{migrations, locks}, ContentsEmpty},
		{"another application's table", []string{accounts}, ContentsForeign},
		{"another GoFr application's migrations", []string{
			migrations, "INSERT INTO gofr_migrations VALUES (20240101000000)", "CREATE TABLE orders (id INTEGER)",
		}, ContentsForeign},
		{"an earlier version", []string{
			migrations, "INSERT INTO gofr_migrations VALUES (20260730120000)", "INSERT INTO gofr_migrations VALUES (20261001000000)", accounts,
		}, ContentsOlder},
		{"this version", []string{
			migrations, "INSERT INTO gofr_migrations VALUES (20260730120000)", "INSERT INTO gofr_migrations VALUES (20261202010000)", accounts,
		}, ContentsCurrent},
		{"a later version", []string{
			migrations, "INSERT INTO gofr_migrations VALUES (20260730120000)", "INSERT INTO gofr_migrations VALUES (20270101000000)", accounts,
		}, ContentsNewer},
	} {
		t.Run(c.what, func(t *testing.T) {
			got, err := InspectDatasource(context.Background(), sqliteHolding(t, c.statements...), chainForTest)
			if err != nil || got != c.want {
				t.Errorf("a database holding %s reads as %q (%v), want %q", c.what, got, err, c.want)
			}
		})
	}
}

// A SQLite file that is not there is reported, not made.
//
// The probe opens a file the way the driver does, and the driver creates one that
// is missing - so a mistyped name passed every check, and the next start set up a
// new, empty installation in a file nobody meant to name. Measured before this:
// the probe answered nil and the file existed afterwards.
func TestASQLiteFileThatIsNotThereIsReportedAndNotMade(t *testing.T) {
	name := filepath.Join(tempdir.New(t), "typo")

	got, err := InspectDatasource(context.Background(), Datasource{Dialect: "sqlite", Name: name}, chainForTest)
	if err != nil || got != ContentsMissing {
		t.Errorf("a file that is not there reads as %q (%v), want %q", got, err, ContentsMissing)
	}

	if _, err := os.Stat(name + ".db"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("looking at the file made it (%v)", err)
	}
}

// A file in a folder that is not there cannot be made by the next start either,
// which ends on it - so it does not answer, rather than being a file to make.
func TestASQLiteFileInAFolderThatIsNotThereDoesNotAnswer(t *testing.T) {
	name := filepath.Join(tempdir.New(t), "no-such-folder", "qubitdesk")

	if got, err := InspectDatasource(context.Background(), Datasource{Dialect: "sqlite", Name: name}, chainForTest); err == nil {
		t.Errorf("a file in a folder that is not there reads as %q without an error", got)
	}
}
