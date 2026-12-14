//go:build integration

package integration

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/test/harness"
)

// The first start writes down every step of the chain, on every dialect.
//
// GoFr records a migration only in the datasources it touched, and a step that
// is nothing on one dialect touches none: widenTOTPSecret has no width to widen
// on SQLite, so it ran, committed and was never written down. Every later start
// then reported it at ERROR - below the last applied version, never run, will
// not run - on every SQLite installation made since, about a step that had
// nothing to do. Whoever reads that log is told the schema lacks a migration,
// which it does not, and nothing they can do makes the line go away.
func TestTheFirstStartRecordsEveryStepOfTheChain(t *testing.T) {
	t.Parallel()

	app := harness.Start(t)

	rows, err := app.DB(t).Query("SELECT version FROM gofr_migrations")
	if err != nil {
		t.Fatalf("reading what the first start recorded: %v", err)
	}

	defer func() { _ = rows.Close() }()

	recorded := map[int64]bool{}

	for rows.Next() {
		var version int64
		if err := rows.Scan(&version); err != nil {
			t.Fatalf("reading a recorded version: %v", err)
		}

		recorded[version] = true
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("reading what the first start recorded: %v", err)
	}

	var missing []int64

	for _, version := range migration.Versions() {
		if !recorded[version] {
			missing = append(missing, version)
		}
	}

	if len(missing) > 0 {
		t.Errorf("a fresh %s installation ran the %d steps of the chain and recorded "+
			"all but %v, so every later start reports them as migrations that will "+
			"never run", app.Dialect(), len(migration.Versions()), missing)
	}
}
