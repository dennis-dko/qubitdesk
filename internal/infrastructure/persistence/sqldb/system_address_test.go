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

// The migration that made the system addresses, the first of the three that
// moved a queue's own address into one.
const systemAddressesMade = 20261220050000

// A queue kept with an address of its own before system addresses existed
// sends from a system address of that address afterwards, under the queue's
// name and taking mail into the queue - which is what the address did - and a
// queue that had none sends from none. The column the address was kept in is
// emptied, so nothing reads a copy that no longer changes.
func TestAQueuesOwnAddressBecomesASystemAddress(t *testing.T) {
	ctx := context.Background()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(tempdir.New(t), "address-test.db")+"?_pragma=foreign_keys(1)")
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
			if (version < systemAddressesMade) != before {
				continue
			}

			if err := all[version].UP(gofrmigration.Datasource{SQL: db}); err != nil {
				t.Fatalf("migration %d: %v", version, err)
			}
		}
	}

	run(true)

	for _, queue := range []struct{ name, email any }{{"Billing", "billing@example.com"}, {"Quiet", nil}} {
		if _, err := db.ExecContext(ctx, "INSERT INTO queues (name, email, signature, auto_reply, follow_up) "+
			"VALUES (?, ?, '', '', 'reopen')", queue.name, queue.email); err != nil {
			t.Fatal(err)
		}
	}

	run(false)

	queues, err := sqldb.NewQueueRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	addresses, err := sqldb.NewSystemAddressRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	sent := map[string]*uint{}
	for _, queue := range queues {
		sent[queue.Name] = queue.SystemAddressID
	}

	billing := slices.IndexFunc(queues, func(queue *model.Queue) bool { return queue.Name == "Billing" })

	if len(addresses) != 1 || addresses[0].Address != "billing@example.com" || addresses[0].DisplayName != "Billing" ||
		!addresses[0].Valid || addresses[0].QueueID == nil || *addresses[0].QueueID != queues[billing].ID {
		t.Fatalf("the system addresses after the move are %+v; want billing's address, under its name, into it",
			addresses)
	}

	if sent["Billing"] == nil || *sent["Billing"] != addresses[0].ID || sent["Quiet"] != nil {
		t.Errorf("Billing sends from %v and Quiet from %v; want billing's address and none", sent["Billing"], sent["Quiet"])
	}

	var left int

	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM queues WHERE email IS NOT NULL").Scan(&left); err != nil {
		t.Fatal(err)
	}

	if left != 0 {
		t.Errorf("%d queue(s) still keep an address of their own", left)
	}
}
