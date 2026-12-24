//go:build integration

package integration

import (
	"database/sql"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// preparedFile is a SQLite file in which the statements given have run before any start
// sees it. The server dialects meet the same refusals through the same code.
func preparedFile(t *testing.T, statements ...string) (string, *sql.DB) {
	t.Helper()

	if os.Getenv(harness.DSNEnv) != "" {
		t.Skip("prepares a SQLite file; the server dialects meet the same refusal through the same code")
	}

	shared := harness.SharedDatabase(t)

	db, err := sql.Open("sqlite", "file:"+shared+".db")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("preparing the database: %v", err)
		}
	}

	return shared, db
}

// A migration that fails says so where whoever runs the installation will look.
//
// GoFr stops the process when one fails - it rolls it back and calls Fatal - and
// a Fatal goes through the pipe the log viewer reads, so the reason can be gone
// before anything passed it on: measured, one of the first two runs of this case
// exited 1 with an empty log. That is the one message an installation whose
// upgrade did not apply needs, and the migration is the application's own, so
// the application says why itself, past the pipe, before GoFr ends the process.
// A database already holding a table of the same name - another application's,
// a dump restored into the wrong place - is the plainest way to meet it.
func TestAMigrationThatFailsSaysWhyBeforeTheProcessEnds(t *testing.T) {
	t.Parallel()

	shared, _ := preparedFile(t, "CREATE TABLE users (id INTEGER PRIMARY KEY, nickname TEXT)")

	code, log := harness.StartExpectingExit(t, "DB_NAME="+shared)

	if code == 0 {
		t.Errorf("a start whose migration failed exited 0")
	}

	// The migration that creates users, which meets the table already there.
	if !strings.Contains(log, "migration 20261112010300 could not be applied") {
		t.Errorf("the start ended without saying which migration could not be applied:\n%s",
			truncate(log, 2000))
	}
}

// What ends the migrations before the first of them runs is said as well: GoFr makes a
// table of its own to keep them in, and where it may not, it ends the process with a Fatal
// that is lost like the one above - four of six starts on a PostgreSQL account without the
// right to create tables, which is every account but the owner's since PostgreSQL 15,
// exited 1 without a word. An index under that table's name refuses it here.
func TestAStartThatCannotKeepItsMigrationsSaysWhy(t *testing.T) {
	t.Parallel()

	shared, _ := preparedFile(t, "CREATE TABLE archive (version INTEGER)", "CREATE INDEX gofr_migrations ON archive (version)")

	code, log := harness.StartExpectingExit(t, "DB_NAME="+shared)

	if code != 1 || !strings.Contains(log, "cannot start: failed to create gofr_migration table") ||
		!strings.Contains(log, "already an index named gofr_migrations") {
		t.Errorf("the start exited %d without saying what kept it from its own table:\n%s", code, truncate(log, 2000))
	}
}

// A port taken while the application starts is said like one that was taken before. The
// first question is asked before GoFr has a connection, and GoFr asks its own once the
// first route is registered, when the migrations have run: two copies started at once both
// pass the first, and the second one's end was a Fatal lost in four of six runs.
func TestAPortTakenDuringTheStartIsSaid(t *testing.T) {
	t.Parallel()

	shared, db := preparedFile(t)
	port := harness.FreePort(t)
	taken := make(chan error, 1)

	go func() {
		// GoFr's own table is what the migrations begin with, after the first question.
		for made, until := 0, time.Now().Add(harness.StartupTimeout); made == 0 && time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
			_ = db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'gofr_migrations'").Scan(&made)
		}

		listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err == nil {
			t.Cleanup(func() { _ = listener.Close() })
		}

		taken <- err
	}()

	code, log := harness.StartExpectingExit(t, "DB_NAME="+shared, fmt.Sprintf("HTTP_PORT=%d", port))

	if err := <-taken; err != nil {
		t.Fatalf("taking the port while the application starts: %v", err)
	}

	if want := fmt.Sprintf("port %d, where the application is served, is already in use", port); code != 1 || !strings.Contains(log, want) {
		t.Errorf("the start exited %d without saying %q:\n%s", code, want, truncate(log, 2000))
	}
}
