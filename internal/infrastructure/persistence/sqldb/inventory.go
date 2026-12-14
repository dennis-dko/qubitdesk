package sqldb

import (
	"context"
	"fmt"
)

// Tables is every table the database holds where a connection to it works -
// the schema a start's migrations would create their tables in.
//
// PostgreSQL asks current_schema rather than naming public, because that is the
// schema an unqualified CREATE TABLE lands in for the account connecting - the
// first one in its search path - and it need not be public.
func Tables(ctx context.Context, db DB, dialect string) ([]string, error) {
	var query string

	switch dialect {
	case DialectSQLite:
		query = "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'"
	case DialectPostgres:
		query = "SELECT table_name FROM information_schema.tables " +
			"WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'"
	case DialectMySQL:
		query = "SELECT table_name FROM information_schema.tables " +
			"WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE'"
	default:
		return nil, fmt.Errorf("list the tables: unsupported dialect %q", dialect)
	}

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list the tables: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var tables []string

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("list the tables: %w", err)
		}

		tables = append(tables, name)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list the tables: %w", err)
	}

	return tables, nil
}

// FirstMigration is the oldest migration recorded in the database, or zero where
// none is. Every QubitDesk database records the chain's first one, so a
// different first is another application's chain in the same table.
func FirstMigration(ctx context.Context, db DB) (int64, error) {
	var version sql64

	if err := db.QueryRowContext(ctx, "SELECT MIN(version) FROM gofr_migrations").Scan(&version); err != nil {
		return 0, fmt.Errorf("read the first migration: %w", err)
	}

	return int64(version), nil
}
