package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Moving an account to another role leaves it nothing of the one it held. An
// account is read holding its roles, so a change that moved the main role and
// kept the roles as it read them would go on granting the old role's rights.
func TestMovingAnAccountToAnotherRoleLeavesItNothingOfTheOld(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	writer, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Desk Writer", Permissions: []string{model.PermTicketWrite}})
	reader, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Desk Reader", Permissions: []string{model.PermTicketRead}})

	account, err := f.userRepo.Save(ctx, &model.User{
		Name: "Agnes", Email: "agnes@example.com", RoleID: writer.ID, RoleIDs: []uint{writer.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: account.ID, Role: &reader.Name}); err != nil {
		t.Fatal(err)
	}

	if read, _ := f.userRepo.GetByID(ctx, account.ID); !slices.Equal(read.Roles(), []uint{reader.ID}) {
		t.Errorf("moved to the Desk Reader, the account holds %v; want the Desk Reader alone", read.Roles())
	}

	caller, err := f.auth.PrincipalByID(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}

	if caller.Can(model.PermTicketWrite) {
		t.Error("moved to the Desk Reader, the account still writes tickets; want the old role's rights gone")
	}
}

// An account holds several roles, and what each grants adds up: the rights of
// all of them, and in a team the furthest any of them reaches - a role that
// reads a team and one that works in it work in it together.
func TestAnAccountHoldsTheRightsOfEveryRoleItHolds(t *testing.T) {
	ctx := context.Background()
	users := memory.NewUserRepository()
	roles := memory.NewRoleRepository(users)

	reader, _ := roles.Save(ctx, &model.Role{Name: "Desk Reader", Permissions: []string{model.PermTicketRead}})
	faq, _ := roles.Save(ctx, &model.Role{Name: "Desk Librarian", Permissions: []string{model.PermFAQRead}})
	agent, _ := roles.Save(ctx, &model.Role{Name: "Servicedesk", Permissions: []string{model.PermTicketWrite}})

	account, err := users.Save(ctx, &model.User{
		Name: "Agnes", Email: "agnes@example.com", RoleID: reader.ID, RoleIDs: []uint{reader.ID, faq.ID, agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	caller, err := service.NewAuthService(users, roles).PrincipalByID(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, right := range []string{model.PermTicketRead, model.PermFAQRead, model.PermTicketWrite} {
		if !caller.Can(right) {
			t.Errorf("an account holding three roles cannot %s; want every role's rights", right)
		}
	}

	if caller.Role == nil || caller.Role.ID != reader.ID || len(caller.Roles) != 3 {
		t.Errorf("the principal holds %v as its main role and %d roles; want the Desk Reader first of three",
			caller.Role, len(caller.Roles))
	}

	desk := &model.Queue{Name: "Service Desk", Access: []model.QueueAccess{
		{RoleID: reader.ID, Level: model.AccessRead}, {RoleID: agent.ID, Level: model.AccessWrite},
	}}
	if level, reached := service.Reach(caller, desk); !reached || level != model.AccessWrite {
		t.Errorf("the Service Desk is reached at %q, %v; want the work of the role that works in it", level, reached)
	}

	board := &model.Queue{Name: "Board", Access: []model.QueueAccess{{RoleID: faq.ID, Level: model.AccessRead}}}
	if level, reached := service.Reach(caller, board); !reached || level != model.AccessRead {
		t.Errorf("the Board is reached at %q, %v; want the reading the FAQ role is given there", level, reached)
	}

	if read, _ := users.GetByID(ctx, account.ID); !slices.Equal(read.Roles(), []uint{reader.ID, faq.ID, agent.ID}) {
		t.Errorf("the account reads back holding %v; want its three roles, the main one first", read.Roles())
	}
}

// An account is given every role it is given, its main one first, each once;
// an account holds a role, so an empty list is refused, and so is a name no
// role has. The built-in administrator keeps a role that can still
// administer among all it holds, and a role beside it that does is enough.
func TestAnAccountIsGivenEveryRoleItIsGiven(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	reader, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Desk Reader", Permissions: []string{model.PermTicketRead}})
	faq, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Desk Librarian", Permissions: []string{model.PermFAQRead}})
	keeper, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Role Keeper", Permissions: []string{model.PermRoleWrite}})

	created, err := f.users.CreateUser(ctx, command.CreateUserCommand{
		Name: "Agnes", Email: "agnes@example.com", Role: reader.Name, Roles: []string{faq.Name, reader.Name, faq.Name},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := created.Result.Roles; !slices.Equal(got, []string{reader.Name, faq.Name}) {
		t.Errorf("created holding %v; want the Desk Reader, named as the main role, and the Desk Librarian once", got)
	}

	id := created.Result.ID

	updated, err := f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: id, Roles: []string{faq.Name}})
	if err != nil {
		t.Fatal(err)
	}

	if got := updated.Result.Roles; !slices.Equal(got, []string{faq.Name}) || updated.Result.Role != faq.Name {
		t.Errorf("given the Desk Librarian alone, the account holds %v with %q as its main role", got, updated.Result.Role)
	}

	_, err = f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: id, Roles: []string{}})
	requireKind(t, err, apperror.KindInvalid)

	_, err = f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: id, Roles: []string{faq.Name, "Nobody's Role"}})
	requireKind(t, err, apperror.KindInvalid)

	if _, err := f.auth.EnsureSystemUser(ctx); err != nil {
		t.Fatal(err)
	}

	admin, err := f.userRepo.GetByEmail(ctx, service.SystemUserEmail)
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.users.UpdateUser(ctx, command.UpdateUserCommand{ID: admin.ID, Roles: []string{model.RoleTicketAgentBase}})
	requireKind(t, err, apperror.KindConflict)

	if _, err := f.users.UpdateUser(ctx, command.UpdateUserCommand{
		ID: admin.ID, Roles: []string{model.RoleTicketAgentBase, keeper.Name},
	}); err != nil {
		t.Errorf("the built-in administrator given the agent role and one that keeps the roles was refused: %v", err)
	}

	assigned, err := f.userDomain.AssignRolesToUser(ctx, id, []string{reader.Name, faq.Name})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(assigned.Roles(), []uint{reader.ID, faq.ID}) {
		t.Errorf("assigned two roles, the account holds %v; want both, the first its main one", assigned.Roles())
	}
}
