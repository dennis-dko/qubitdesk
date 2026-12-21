package sqldb_test

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// chainTemplate is a database the whole migration chain has run on, made once
// for the test binary, which a case is given a copy of rather than running the
// chain again. Run for every case, the chain was most of this package's time -
// some seven seconds a case, which took the package past the ten minutes a
// package is given under the race detector.
var chainTemplate struct {
	once sync.Once
	dir  string
	path string
	err  error
}

// copyMigrated writes a copy of the migrated template to path, migrating the
// template first if no case has asked for one yet.
func copyMigrated(path string) error {
	chainTemplate.once.Do(func() {
		chainTemplate.dir, chainTemplate.err = os.MkdirTemp("", "qubitdesk-chain-")
		if chainTemplate.err != nil {
			return
		}

		chainTemplate.path = filepath.Join(chainTemplate.dir, "chain.db")
		chainTemplate.err = migrateNew(chainTemplate.path)
	})

	if chainTemplate.err != nil {
		return chainTemplate.err
	}

	body, err := os.ReadFile(chainTemplate.path)
	if err != nil {
		return err
	}

	return os.WriteFile(path, body, 0o600)
}

// migrateNew runs the whole chain, in its declared order, on a new database at
// path. Foreign keys are enforced while it runs, which holds the chain to the
// stricter of the two ways a case opens its copy.
func migrateNew(path string) error {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}

	all := migration.All(sqldb.DialectSQLite)

	for _, version := range slices.Sorted(maps.Keys(all)) {
		if err := all[version].UP(gofrmigration.Datasource{SQL: db}); err != nil {
			_ = db.Close()

			return fmt.Errorf("migration %d: %w", version, err)
		}
	}

	return db.Close()
}

// removeChainTemplate deletes the template once every case is done with it.
func removeChainTemplate() {
	if chainTemplate.dir != "" {
		_ = os.RemoveAll(chainTemplate.dir)
	}
}
