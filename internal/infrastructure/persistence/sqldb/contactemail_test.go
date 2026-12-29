package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Every address a contact is found by - its own and its others - is unique
// across every contact, by the one index the table keeps: another contact can
// take none of them, either as its own or as another. Any of them finds the
// contact, in a search too; two contacts can trade theirs in one change, and a
// contact deleted takes its addresses with it.
func TestAContactsAddressesAreUniqueAcrossEveryContact(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	jana, err := contacts.Save(ctx, &model.Contact{
		LastName: "Krüger", Name: "Krüger", Email: "jana@example.com",
		OtherEmails: []string{"j.krueger@example.org", "jk@example.net"}, Valid: true, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(jana.OtherEmails, []string{"j.krueger@example.org", "jk@example.net"}) {
		t.Errorf("Jana's other addresses read as %q", jana.OtherEmails)
	}

	for _, other := range []*model.Contact{
		{LastName: "Else", Name: "Else", Email: "j.krueger@example.org", Valid: true, CreatedAt: time.Now().UTC()},
		{LastName: "Else", Name: "Else", Email: "else@example.com", OtherEmails: []string{"jana@example.com"},
			Valid: true, CreatedAt: time.Now().UTC()},
	} {
		_, err := contacts.Save(ctx, other)
		if detail, ok := apperror.Detail(err); !ok || detail.Code != "contactEmailTaken" {
			t.Errorf("a contact taking one of Jana's addresses was answered %v, want contactEmailTaken", err)
		}
	}

	if found, err := contacts.GetByEmail(ctx, "JK@example.net"); err != nil || found.ID != jana.ID ||
		!slices.Equal(found.OtherEmails, jana.OtherEmails) {
		t.Errorf("her other address finds %+v, %v; want Jana with her addresses", found, err)
	}

	page, total, err := contacts.List(ctx, repository.CustomerFilter{Words: []string{"example.net"}, Limit: 10})
	if err != nil || total != 1 || page[0].ID != jana.ID {
		t.Errorf("a search for her other address found %d: %v", total, err)
	}

	jana.Email, jana.OtherEmails = "jk@example.net", []string{"jana@example.com"}

	traded, err := contacts.Update(ctx, jana)
	if err != nil || traded.Email != "jk@example.net" || !slices.Equal(traded.OtherEmails, []string{"jana@example.com"}) {
		t.Fatalf("trading her own address for another answered %+v, %v", traded, err)
	}

	if err := contacts.Delete(ctx, jana.ID); err != nil {
		t.Fatalf("deleting Jana: %v", err)
	}

	var left int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM contact_emails").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d addresses are left of a deleted contact (%v)", left, err)
	}
}

// The migration that moves the addresses contacts had among their addresses.
const addressesKept = 20261222110000

// The address every contact had is kept among its addresses by the chain, as
// its own, and finds it; a contact without one keeps none.
func TestTheAddressContactsHadIsKeptAmongTheirAddresses(t *testing.T) {
	ctx := context.Background()

	db, before, after := splitChain(t, addressesKept)

	before()

	for _, email := range []any{"ann@example.com", nil} {
		if _, err := db.ExecContext(ctx, "INSERT INTO contacts (name, last_name, email, created_at) VALUES (?, ?, ?, ?)",
			"Ann", "Ann", email, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}

	after()

	ann, err := sqldb.NewContactRepository(db, sqldb.DialectSQLite).GetByEmail(ctx, "ann@example.com")
	if err != nil || ann.Email != "ann@example.com" || len(ann.OtherEmails) != 0 {
		t.Errorf("the address Ann had finds %+v, %v; want Ann, with it as her own", ann, err)
	}

	var kept int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM contact_emails WHERE position = 0").Scan(&kept); err != nil ||
		kept != 1 {
		t.Errorf("%d addresses were kept, want the one a contact had (%v)", kept, err)
	}
}
