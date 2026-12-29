package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A change refused because somebody else kept the write lock for too long gives its
// connection back as it took it. One given back in the middle of a transaction would
// keep to itself whatever the next request writes over it, and everybody else out.
func TestAChangeRefusedTheWriteLockGivesItsConnectionBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db := migratedTestDB(t, "?_pragma=busy_timeout(50)")
	macros := sqldb.NewMacroRepository(db, sqldb.DialectSQLite)

	// One connection to hold the lock, and one for whatever is changed meanwhile.
	db.SetMaxOpenConns(2)

	holder, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("take a connection: %v", err)
	}

	defer func() { _ = holder.Close() }()

	if _, err := holder.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("take the write lock: %v", err)
	}

	if _, err := macros.Save(ctx, &model.Macro{Name: "Refused"}); err == nil {
		t.Fatal("a macro was saved while somebody else held the write lock")
	}

	if _, err := holder.ExecContext(ctx, "ROLLBACK"); err != nil {
		t.Fatalf("give the write lock back: %v", err)
	}

	if _, err := macros.Save(ctx, &model.Macro{Name: "Served"}); err != nil {
		t.Fatalf("saving a macro once the lock was given back: %v", err)
	}

	// Asked over the other connection, which sees only what was committed.
	var served, all int

	if err := holder.QueryRowContext(ctx, "SELECT COUNT(CASE WHEN name = 'Served' THEN 1 END), "+
		"COUNT(CASE WHEN name IN ('Served', 'Refused') THEN 1 END) FROM macros").Scan(&served, &all); err != nil {
		t.Fatalf("reading the macros: %v", err)
	}

	if served != 1 || all != 1 {
		t.Errorf("of the two macros %d are kept, %d of them the one served; want that one alone", all, served)
	}
}
