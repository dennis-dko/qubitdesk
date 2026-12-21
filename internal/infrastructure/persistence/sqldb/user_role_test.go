package sqldb_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// An account keeps every role it holds over the real tables: it reads back with
// all of them, the main one first; changing its roles replaces them; a role an
// account holds beside its main one is not deleted; and erasing the account
// takes its roles with it.
func TestAnAccountKeepsEveryRoleItHolds(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)
	roles := sqldb.NewRoleRepository(db, sqldb.DialectSQLite)

	reader, err := roles.Save(ctx, &model.Role{Name: "Desk Reader", Permissions: []string{model.PermTicketRead}})
	if err != nil {
		t.Fatal(err)
	}

	faq, err := roles.Save(ctx, &model.Role{Name: "Desk Librarian", Permissions: []string{model.PermFAQRead}})
	if err != nil {
		t.Fatal(err)
	}

	account, err := users.Save(ctx, &model.User{
		Name: "Agnes", Email: "agnes@example.com", RoleID: reader.ID, RoleIDs: []uint{reader.ID, faq.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(account.Roles(), []uint{reader.ID, faq.ID}) {
		t.Errorf("the account reads back holding %v; want the Desk Reader and the Desk Librarian, in that order",
			account.Roles())
	}

	if assigned, err := roles.DeleteUnassigned(ctx, faq.ID); err != nil || assigned != 1 {
		t.Errorf("deleting a role the account holds beside its main one answered %d, %v; want it refused", assigned, err)
	}

	account.RoleID, account.RoleIDs = faq.ID, []uint{faq.ID}
	if err := users.SetRole(ctx, account); err != nil {
		t.Fatal(err)
	}

	if read, err := users.GetByID(ctx, account.ID); err != nil || !slices.Equal(read.Roles(), []uint{faq.ID}) {
		t.Errorf("after the change the account holds %v, %v; want the Desk Librarian alone", read.Roles(), err)
	}

	account.RoleID = reader.ID
	if err := users.SetRole(ctx, account); err == nil {
		t.Error("a change that moved the main role and kept the roles as read was written; want it refused")
	}

	if read, err := users.GetByID(ctx, account.ID); err != nil || read.RoleID != faq.ID {
		t.Errorf("after the refused change the account's main role is %d, %v; want the Desk Librarian's %d",
			read.RoleID, err, faq.ID)
	}

	if err := users.PurgeUser(ctx, account.ID); err != nil {
		t.Fatal(err)
	}

	var left int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_roles WHERE user_id = ?", account.ID).Scan(&left); err != nil {
		t.Fatal(err)
	}

	if left != 0 {
		t.Errorf("the erased account still holds %d role(s)", left)
	}
}
