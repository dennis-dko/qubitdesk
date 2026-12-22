package sqldb_test

import (
	"database/sql"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// splitChain is a fresh SQLite database and the migration chain divided at a
// version: before runs every migration under it and after the rest, so that a
// case can fill the database the way an installation was filled before that
// version arrived, and then let it arrive.
func splitChain(t *testing.T, version int64) (db *sql.DB, before, after func()) {
	t.Helper()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(tempdir.New(t), "chain-test.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	all := migration.All(sqldb.DialectSQLite)
	versions := slices.Sorted(maps.Keys(all))

	run := func(below bool) {
		t.Helper()

		for _, each := range versions {
			if (each < version) != below {
				continue
			}

			if err := all[each].UP(gofrmigration.Datasource{SQL: db}); err != nil {
				t.Fatalf("migration %d: %v", each, err)
			}
		}
	}

	return db, func() { run(true) }, func() { run(false) }
}
