package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An account nobody chose roles for is given the roles a new account starts
// with, Ticket Agent its main one; a shipped role among them an installation
// deleted is left out, and where every one is gone the account holds Agent
// User, which nothing deletes - an account always holds a role.
func TestANewAccountIsGivenTheRolesANewAccountStartsWith(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	made, err := f.users.CreateUser(ctx, command.CreateUserCommand{Name: "Agnes", Email: "agnes@example.com"})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(made.Result.Roles, model.NewAccountRoles()) || made.Result.Role != model.RoleTicketAgent {
		t.Errorf("a new account holds %v with %q as its main role; want every new account's role, Ticket Agent first",
			made.Result.Roles, made.Result.Role)
	}

	// A fresh installation, where nobody holds Change Reader yet and it can go.
	fresh := newFixture(t)

	changes, err := fresh.roleRepo.GetByName(ctx, model.RoleChangeReader)
	if err != nil {
		t.Fatal(err)
	}

	if held, err := fresh.roleRepo.DeleteUnassigned(ctx, changes.ID); err != nil || held != 0 {
		t.Fatalf("deleting Change Reader answered %d, %v", held, err)
	}

	without, err := fresh.users.CreateUser(ctx, command.CreateUserCommand{Name: "Bea", Email: "bea@example.com"})
	if err != nil {
		t.Fatal(err)
	}

	if slices.Contains(without.Result.Roles, model.RoleChangeReader) || len(without.Result.Roles) != len(model.NewAccountRoles())-1 {
		t.Errorf("with Change Reader deleted, a new account holds %v; want the others", without.Result.Roles)
	}
}
