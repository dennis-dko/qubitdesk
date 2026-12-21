package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// A row of the accounts' workbook names every role the account is to hold, its
// main one first and the rest after commas, as the export writes them: written,
// the account holds them all; read again, the row changes nothing; and a row
// naming a role there is not is refused for that role.
func TestAWorkbookRowGivesAnAccountEveryRoleItNames(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	reader, _ := f.roleRepo.Save(ctx, &model.Role{Name: "Desk Reader", Permissions: []string{model.PermTicketRead}})
	book := service.NewUserWorkbookService(f.userRepo, f.roleRepo, f.users)

	row := spreadsheet.UserRow{Number: 2, Email: "dennis@example.com", Roles: "Desk Reader, Ticket Agent Base Permission"}

	plan, err := book.PlanUsers(ctx, "", []spreadsheet.UserRow{row}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Rows) != 1 || plan.Rows[0].State != service.RowChanges {
		t.Fatalf("the row is planned as %+v; want it to change the account", plan.Rows)
	}

	if _, err := book.ApplyUsers(ctx, plan); err != nil {
		t.Fatal(err)
	}

	agent, _ := f.roleRepo.GetByName(ctx, model.RoleTicketAgentBase)

	if account, _ := f.userRepo.GetByID(ctx, f.userID); !slices.Equal(account.Roles(), []uint{reader.ID, agent.ID}) {
		t.Errorf("written, the account holds %v; want the Desk Reader first, then the agent role", account.Roles())
	}

	again, err := book.PlanUsers(ctx, "", []spreadsheet.UserRow{row}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if again.Rows[0].State != service.RowUnchanged {
		t.Errorf("read again, the row is planned as %q; want it to change nothing", again.Rows[0].State)
	}

	row.Roles = "Desk Reader, Nobody's Role"

	refused, err := book.PlanUsers(ctx, "", []spreadsheet.UserRow{row}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if refused.Rows[0].Code != "noSuchRole" || !slices.Contains(refused.Rows[0].Values, any("Nobody's Role")) {
		t.Errorf("a row naming a role there is not is planned as %+v; want it refused for that role", refused.Rows[0])
	}
}
