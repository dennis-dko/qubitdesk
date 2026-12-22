package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Every account is made on a contact, in the transaction that makes it: a new
// one under the account's name, divided, and address - or the contact nobody
// signs in as yet that has the address, which is the same person written down
// before they had an account, and which then takes the account's name. An
// address the contact of another account has is left off a new contact.
func TestEveryAccountIsMadeOnAContact(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)
	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatal(err)
	}

	account := func(name, email string) *model.User {
		t.Helper()

		made, err := users.Save(ctx, &model.User{Name: name, Email: email, RoleID: role.ID, PasswordHash: "x"})
		if err != nil {
			t.Fatalf("make %s: %v", name, err)
		}

		return made
	}

	contactOf := func(account *model.User) *model.Contact {
		t.Helper()

		contact, err := contacts.GetByAccountID(ctx, account.ID)
		if err != nil {
			t.Fatalf("%s hangs on no contact: %v", account.Name, err)
		}

		return contact
	}

	grace := contactOf(account("Grace Brewster Hopper", "grace@example.com"))
	if grace.FirstName != "Grace Brewster" || grace.LastName != "Hopper" || grace.Email != "grace@example.com" {
		t.Errorf("Grace's account hangs on %+v", grace)
	}

	known, err := contacts.Save(ctx, &model.Contact{
		LastName: "Krüger", Name: "J. Krüger", Email: "jana@example.com",
		OtherEmails: []string{"shared@example.com"}, Valid: true, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	jana := contactOf(account("Jana Krüger", "jana@example.com"))
	if jana.ID != known.ID || jana.Name != "Jana Krüger" || jana.FirstName != "Jana" {
		t.Errorf("Jana's account hangs on %+v; want the contact her address had, named as she signs in", jana)
	}

	other := contactOf(account("Somebody Else", "shared@example.com"))
	if other.ID == known.ID || other.Email != "" {
		t.Errorf("an account with an address Jana's contact has hangs on %+v; want a contact of its own, without it", other)
	}
}

// The contact an account hangs on follows the account's name and address, in
// the transaction that writes them. A contact whose parts somebody gave keeps
// them while it is called what the account is, and an address another contact
// has is refused with nothing written.
func TestTheContactFollowsItsAccount(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)
	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatal(err)
	}

	ana, err := users.Save(ctx, &model.User{Name: "Ana Maria da Silva", Email: "ana@example.com", RoleID: role.ID, PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}

	contact, err := contacts.GetByAccountID(ctx, ana.ID)
	if err != nil {
		t.Fatal(err)
	}

	contact.FirstName, contact.LastName = "Ana Maria", "da Silva"

	if _, err := contacts.Update(ctx, contact); err != nil {
		t.Fatal(err)
	}

	ana.Email = "ana.silva@example.com"
	if err := users.SetIdentity(ctx, ana); err != nil {
		t.Fatal(err)
	}

	moved, err := contacts.GetByAccountID(ctx, ana.ID)
	if err != nil || moved.Email != "ana.silva@example.com" || moved.FirstName != "Ana Maria" || moved.LastName != "da Silva" {
		t.Errorf("Ana's contact, her address changed, is %+v, %v; want the new address and her parts kept", moved, err)
	}

	ana.Name = "Ana Maria Souza"
	if err := users.SetIdentity(ctx, ana); err != nil {
		t.Fatal(err)
	}

	renamed, err := contacts.GetByAccountID(ctx, ana.ID)
	if err != nil || renamed.Name != "Ana Maria Souza" || renamed.LastName != "Souza" {
		t.Errorf("Ana's contact, her name changed, is %+v, %v", renamed, err)
	}

	if _, err := contacts.Save(ctx, &model.Contact{
		LastName: "Taken", Name: "Taken", Email: "taken@example.com", Valid: true, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	ana.Email = "taken@example.com"
	if detail, ok := apperror.Detail(users.SetIdentity(ctx, ana)); !ok || detail.Code != "contactEmailTaken" {
		t.Errorf("taking another contact's address was answered %+v, want contactEmailTaken", detail)
	}

	if kept, err := users.GetByID(ctx, ana.ID); err != nil || kept.Email != "ana.silva@example.com" {
		t.Errorf("the refused address was written onto the account: %+v, %v", kept, err)
	}
}

// The migration that hangs every account an installation has on a contact.
const accountsOnContacts = 20261222200000

// Every account an installation had is hung on a contact by the chain: the one
// nobody signed in as that had its address, or a new one under its name,
// divided, and its address - without the address where another contact has it.
func TestEveryAccountIsHungOnAContactByTheChain(t *testing.T) {
	ctx := context.Background()

	db, before, after := splitChain(t, accountsOnContacts)

	before()

	exec := func(statement string, args ...any) {
		t.Helper()

		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	exec("INSERT INTO contacts (first_name, last_name, name, email, created_at) VALUES ('', 'Krüger', 'J. Krüger', 'jana@example.com', ?)",
		time.Now().UTC())
	exec("INSERT INTO contact_emails (contact_id, position, email) SELECT id, 0, email FROM contacts WHERE email = 'jana@example.com'")
	exec("INSERT INTO contact_emails (contact_id, position, email) SELECT id, 1, 'shared@example.com' FROM contacts " +
		"WHERE email = 'jana@example.com'")

	for _, account := range [][2]string{
		{"Ada King Lovelace", "ada@example.com"}, {"Jana Krüger", "jana@example.com"}, {"Somebody Else", "shared@example.com"},
	} {
		exec("INSERT INTO users (name, email, role_id, password_hash) SELECT ?, ?, id, 'x' FROM roles WHERE name = ?",
			account[0], account[1], model.RoleTicketAgentBase)
	}

	after()

	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)
	contacts := sqldb.NewContactRepository(db, sqldb.DialectSQLite)

	for email, want := range map[string][2]string{
		"ada@example.com":    {"Ada King Lovelace", "ada@example.com"},
		"jana@example.com":   {"J. Krüger", "jana@example.com"},
		"shared@example.com": {"Somebody Else", ""},
	} {
		account, err := users.GetByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}

		contact, err := contacts.GetByAccountID(ctx, account.ID)
		if err != nil || contact.Name != want[0] || contact.Email != want[1] {
			t.Errorf("%s came through the chain on %+v, %v; want %q at %q", email, contact, err, want[0], want[1])
		}
	}
}
