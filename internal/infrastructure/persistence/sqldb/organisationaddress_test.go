package sqldb_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The migration that keeps an organisation's address in parts.
const organisationAddressParted = 20261222150000

// The address every organisation had, written as one line, is kept by the chain
// as its street - where somebody can divide it, since a line of free text
// cannot be taken apart without guessing - and cut to the street's width.
func TestAnOrganisationsOneLineAddressIsKeptAsItsStreet(t *testing.T) {
	ctx := context.Background()

	db, before, after := splitChain(t, organisationAddressParted)

	before()

	ids := map[string]uint{}

	for name, address := range map[string]string{
		"Acme": "Am Hafen 4\n20457 Hamburg", "Long": strings.Repeat("a", 300), "Nowhere": "",
	} {
		made, err := db.ExecContext(ctx, "INSERT INTO organisations (name, address, created_at) VALUES (?, ?, ?)",
			name, address, time.Now().UTC())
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

	organisations := sqldb.NewOrganisationRepository(db, sqldb.DialectSQLite)

	for name, want := range map[string]string{
		"Acme": "Am Hafen 4\n20457 Hamburg", "Long": strings.Repeat("a", 255), "Nowhere": "",
	} {
		organisation, err := organisations.GetByID(ctx, ids[name])
		if err != nil || organisation.Street != want || organisation.City != "" {
			t.Errorf("%s came through the chain as %+v, %v; want its address as its street", name, organisation, err)
		}
	}
}
