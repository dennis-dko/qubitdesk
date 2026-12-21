package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// Moving an account to another role leaves it nothing of the one it held. An
// account is read holding its roles, so a change that moved the main role and
// kept the roles as it read them would go on granting the old role's rights.
func TestMovingAnAccountToAnotherRoleLeavesItNothingOfTheOld(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	writer, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Ticket Writer", Permissions: []string{model.PermTicketWrite}})
	reader, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Ticket Reader", Permissions: []string{model.PermTicketRead}})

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
		t.Errorf("moved to the Ticket Reader, the account holds %v; want the Ticket Reader alone", read.Roles())
	}

	caller, err := f.auth.PrincipalByID(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}

	if caller.Can(model.PermTicketWrite) {
		t.Error("moved to the Ticket Reader, the account still writes tickets; want the old role's rights gone")
	}
}

// An account holds several roles, and what each grants adds up: the rights of
// all of them, and in a team the furthest any of them reaches - a role that
// reads a team and one that works in it work in it together.
func TestAnAccountHoldsTheRightsOfEveryRoleItHolds(t *testing.T) {
	ctx := context.Background()
	users := memory.NewUserRepository()
	roles := memory.NewRoleRepository(users)

	reader, _ := roles.Save(ctx, &model.Role{Name: "Ticket Reader", Permissions: []string{model.PermTicketRead}})
	faq, _ := roles.Save(ctx, &model.Role{Name: "FAQ Reader", Permissions: []string{model.PermFAQRead}})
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
		t.Errorf("the principal holds %v as its main role and %d roles; want the Ticket Reader first of three",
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
