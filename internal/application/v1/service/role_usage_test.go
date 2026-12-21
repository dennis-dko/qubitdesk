package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A role says where it is used: by the agents on the staff side, by customers
// in the portal, or by both. Nothing said is the agents'; a context there is
// not is refused; a correction that says nothing of it keeps it; and a fixed
// role keeps the context it ships with - Customer the customers', the others
// the agents'.
func TestARoleSaysWhereItIsUsed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	portal, err := f.roles.CreateRole(ctx, command.CreateRoleCommand{Name: "Portal plus", UsageContext: model.UsageCustomer, Permissions: []string{model.PermPortalUse}})
	if err != nil {
		t.Fatal(err)
	}

	if portal.UsageContext != model.UsageCustomer {
		t.Errorf("a role made for the customers is used by %q", portal.UsageContext)
	}

	plain, err := f.roles.CreateRole(ctx, command.CreateRoleCommand{Name: "Plain", Permissions: []string{model.PermTicketRead}})
	if err != nil {
		t.Fatal(err)
	}

	if plain.UsageContext != model.UsageAgent {
		t.Errorf("a role made saying nothing of its context is used by %q, want the agents", plain.UsageContext)
	}

	_, err = f.roles.CreateRole(ctx, command.CreateRoleCommand{Name: "Nowhere", UsageContext: "nowhere", Permissions: []string{model.PermTicketRead}})
	requireKind(t, err, apperror.KindInvalid)

	both := model.UsageBoth

	if changed, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: plain.ID, UsageContext: &both}); err != nil || changed.UsageContext != both {
		t.Fatalf("given both contexts, the role is used by %v, %v", changed, err)
	}

	description := "Reads the tickets"

	if kept, err := f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: plain.ID, Description: &description}); err != nil || kept.UsageContext != both {
		t.Errorf("a correction saying nothing of the context left it %v, %v; want both kept", kept, err)
	}

	for name, want := range map[string]model.UsageContext{
		model.RoleSuperuser: model.UsageAgent, model.RoleSystemAdmin: model.UsageAgent,
		model.RoleAgentUser: model.UsageAgent, model.RoleCustomer: model.UsageCustomer,
	} {
		shipped, err := f.roleRepo.GetByName(ctx, name)
		if err != nil {
			t.Fatal(err)
		}

		if shipped.UsageContext != want {
			t.Errorf("the shipped role %s is used by %q, want %q", name, shipped.UsageContext, want)
		}

		_, err = f.roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: shipped.ID, UsageContext: &both})
		requireKind(t, err, apperror.KindConflict)
	}
}

// What makes an account one of the staff is a role the agents use, not what
// the role is called: a ticket is given to nobody whose roles are all the
// customers', a role of an installation's own included.
func TestATicketIsGivenToNobodyWhoseRolesAreTheCustomers(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	portal, err := f.roles.Save(ctx, &model.Role{
		Name: "Portal plus", UsageContext: model.UsageCustomer, Permissions: []string{model.PermPortalUse},
	})
	if err != nil {
		t.Fatal(err)
	}

	customer, err := f.users.Save(ctx, &model.User{Name: "Petra Portal", Email: "petra@example.com", RoleID: portal.ID})
	if err != nil {
		t.Fatal(err)
	}

	ticket := f.open(t, f.agent, f.desk, "Slow network")

	_, err = f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{OwnerID: &customer.ID})
	invalidFields(t, err, "ownerId")
}
