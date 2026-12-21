package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The migration that keeps every organisation a contact belongs to.
const organisationsKept = 20261222130000

// The organisation every contact belonged to is kept among the organisations it
// belongs to by the chain, as its primary; a contact that belonged to none
// belongs to none.
func TestTheOrganisationContactsBelongedToIsKeptAmongTheirOrganisations(t *testing.T) {
	ctx := context.Background()

	db, before, after := splitChain(t, organisationsKept)

	before()

	result, err := db.ExecContext(ctx, "INSERT INTO organisations (name, created_at) VALUES (?, ?)", "Acme", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}

	acme, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	ids := map[string]uint{}

	for name, organisation := range map[string]any{"Ann": acme, "Nobody": nil} {
		made, err := db.ExecContext(ctx, "INSERT INTO contacts (name, last_name, organisation_id, created_at) VALUES (?, ?, ?, ?)",
			name, name, organisation, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}

		id, err := made.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}

		ids[name] = uint(id)
	}

	after()

	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	ann, err := contacts.GetByID(ctx, ids["Ann"])
	if err != nil || ann.OrganisationID == nil || !slices.Equal(ann.OrganisationIDs, []uint{uint(acme)}) {
		t.Errorf("Ann came through the chain as %+v, %v; want her one organisation kept", ann, err)
	}

	nobody, err := contacts.GetByID(ctx, ids["Nobody"])
	if err != nil || len(nobody.OrganisationIDs) != 0 {
		t.Errorf("a contact of no organisation came through the chain as %+v, %v", nobody, err)
	}

	var kept int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM contact_organisations").Scan(&kept); err != nil || kept != 1 {
		t.Errorf("%d organisations were kept for contacts, want Ann's one (%v)", kept, err)
	}
}
