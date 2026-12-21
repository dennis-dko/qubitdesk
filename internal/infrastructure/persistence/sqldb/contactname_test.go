package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The migration that divides the names contacts were kept under whole.
const namesDivided = 20261222100000

// A contact an installation kept under a name written whole has it divided by
// the chain at its last space, a name without a space being a last name alone
// and a run of spaces going; the name a listing sorts by is the two joined.
func TestAContactsNameWrittenWholeIsDividedByTheChain(t *testing.T) {
	ctx := context.Background()

	db, before, after := splitChain(t, namesDivided)

	before()

	ids := map[string]uint{}

	for _, name := range []string{"Ada King Lovelace", "Madonna", "  Grace   Hopper ", "jana@example.com"} {
		result, err := db.ExecContext(ctx, "INSERT INTO contacts (name, created_at) VALUES (?, ?)", name, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}

		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}

		ids[name] = uint(id)
	}

	after()

	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	for name, want := range map[string][3]string{
		"Ada King Lovelace": {"Ada King", "Lovelace", "Ada King Lovelace"},
		"Madonna":           {"", "Madonna", "Madonna"},
		"  Grace   Hopper ": {"Grace", "Hopper", "Grace Hopper"},
		"jana@example.com":  {"", "jana@example.com", "jana@example.com"},
	} {
		contact, err := contacts.GetByID(ctx, ids[name])
		if err != nil {
			t.Fatal(err)
		}

		if got := [3]string{contact.FirstName, contact.LastName, contact.Name}; got != want {
			t.Errorf("%q came through the chain as %q, want %q", name, got, want)
		}
	}
}
