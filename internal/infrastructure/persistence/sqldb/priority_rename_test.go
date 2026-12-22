package sqldb_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// The migration that gives the shipped priorities their rank in front.
const prioritiesRenamed = 20261221040000

// An installation seeded before the priorities carried their rank finds them
// under the names they ship with now, because the screen and the code find a
// shipped priority by its name - and a priority the installation renamed keeps
// the name it was given.
func TestTheShippedPrioritiesTakeTheirRankInFront(t *testing.T) {
	ctx := context.Background()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(tempdir.New(t), "priority-test.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	all := migration.All(sqldb.DialectSQLite)

	versions := make([]int64, 0, len(all))
	for version := range all {
		versions = append(versions, version)
	}

	slices.Sort(versions)

	run := func(before bool) {
		for _, version := range versions {
			if (version < prioritiesRenamed) != before {
				continue
			}

			if err := all[version].UP(gofrmigration.Datasource{SQL: db}); err != nil {
				t.Fatalf("migration %d: %v", version, err)
			}
		}
	}

	run(true)

	for _, seeded := range [][2]string{
		{"1-very-high", "very-high"}, {"2-high", "high"}, {"3-normal", "normal"}, {"4-low", "minor"}, {"5-very-low", "very-low"},
	} {
		if _, err := db.ExecContext(ctx, "UPDATE ticket_priorities SET name = ? WHERE name = ?", seeded[1], seeded[0]); err != nil {
			t.Fatal(err)
		}
	}

	run(false)

	rows, err := db.QueryContext(ctx, "SELECT name FROM ticket_priorities ORDER BY level")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = rows.Close() }()

	var names []string

	for rows.Next() {
		var name string

		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}

		names = append(names, name)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if want := []string{"1-very-high", "2-high", model.PriorityNormal, "minor", "5-very-low"}; !slices.Equal(names, want) {
		t.Errorf("the priorities are named %q after the rename; want %q", names, want)
	}
}
