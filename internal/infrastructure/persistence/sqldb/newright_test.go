package sqldb_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// The migration that hands the text modules' and the categories' rights to
// whoever held them under communication:write and faq:write.
const rightsHandedOn = 20261221160000

// A role an installation made before the text modules and the knowledge base's
// categories had rights of their own goes on doing what it did: holding
// communication:write it keeps the text modules, holding faq:write it keeps the
// categories, and a role holding neither is given nothing.
func TestARoleKeepsWhatItDidWhenTheRightsAreSplit(t *testing.T) {
	ctx := context.Background()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(tempdir.New(t), "rights-test.db")+"?_pragma=foreign_keys(1)")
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
			if (version < rightsHandedOn) != before {
				continue
			}

			if err := all[version].UP(gofrmigration.Datasource{SQL: db}); err != nil {
				t.Fatalf("migration %d: %v", version, err)
			}
		}
	}

	run(true)

	for name, rights := range map[string][]string{
		"communicator": {"communication:write"},
		"writer":       {"faq:write", "faq:read"},
		"reader":       {"faq:read"},
	} {
		result, err := db.ExecContext(ctx, "INSERT INTO roles (name, description, is_system) VALUES (?, '', 0)", name)
		if err != nil {
			t.Fatal(err)
		}

		id, _ := result.LastInsertId()

		for _, right := range rights {
			if _, err := db.ExecContext(ctx, "INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)", id, right); err != nil {
				t.Fatal(err)
			}
		}
	}

	run(false)

	holds := func(role string) []string {
		rows, err := db.QueryContext(ctx, "SELECT p.permission FROM role_permissions p JOIN roles r ON r.id = p.role_id "+
			"WHERE r.name = ? ORDER BY p.permission", role)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()

		var rights []string

		for rows.Next() {
			var right string
			if err := rows.Scan(&right); err != nil {
				t.Fatal(err)
			}

			rights = append(rights, right)
		}

		return rights
	}

	for role, want := range map[string][]string{
		"communicator": {"communication:write", "textmodules:write"},
		"writer":       {"faq:read", "faq:write", "faqcategories:write"},
		"reader":       {"faq:read"},
	} {
		if got := holds(role); !slices.Equal(got, want) {
			t.Errorf("the role %s holds %v; want %v", role, got, want)
		}
	}
}
