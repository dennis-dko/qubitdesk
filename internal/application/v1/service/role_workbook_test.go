package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// TestAFileOfRolesChangesNoShippedRole holds the check of a file of roles to what
// writing it would refuse. None of the three roles the application ships with
// can be changed - not its rights, not what it says about itself - and the check
// refused only the administrator's rights. A file giving the agent role another
// right was shown as a change, and writing it stopped at that row with the rows
// before it already written: half a file, from a check that had said all of it
// would go.
func TestAFileOfRolesChangesNoShippedRole(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	sheets := service.NewRoleWorkbookService(f.roleRepo, f.roles)

	shipped := map[string]*model.Role{}

	for _, name := range []string{model.RoleSuperuser, model.RoleAgentUser, model.RoleCustomer} {
		role, err := f.roleRepo.GetByName(ctx, name)
		if err != nil {
			t.Fatalf("reading the shipped role %s: %v", name, err)
		}

		shipped[name] = role
	}

	agent, customer, admin := shipped[model.RoleAgentUser], shipped[model.RoleCustomer], shipped[model.RoleSuperuser]

	check := func(what string, rows []spreadsheet.RoleRow, want map[int]string) {
		t.Helper()

		plan, err := sheets.PlanRoles(ctx, "en", rows, nil)
		if err != nil {
			t.Fatalf("checking %s: %v", what, err)
		}

		for _, row := range plan.Rows {
			got := row.State
			if row.Code != "" {
				got = row.Code
			}

			if got != want[row.Number] {
				t.Errorf("%s: row %d is %q, want %q (%s)", what, row.Number, got, want[row.Number], row.Problem)
			}
		}

		if len(plan.Rows) != len(want) {
			t.Errorf("%s: the check has %d rows, want %d", what, len(plan.Rows), len(want))
		}
	}

	check("a file changing them", []spreadsheet.RoleRow{
		{Number: 2, Name: "Auditor", Description: "Reads the tickets", Granted: []string{model.PermTicketRead}},
		{Number: 3, Name: agent.Name, Description: agent.Description,
			Granted: append([]string{model.PermSettingsManage}, agent.Permissions...)},
		{Number: 4, Name: customer.Name, Description: "Somebody we answer", Granted: customer.Permissions},
		{Number: 5, Name: admin.Name, Description: "Runs the place", Granted: admin.Permissions},
	}, map[int]string{2: service.RowNew, 3: "systemRole", 4: "systemRole", 5: "systemRole"})

	// And an exported file brought back untouched still goes, shipped roles and all.
	check("a file leaving them as they are", []spreadsheet.RoleRow{
		{Number: 2, Name: agent.Name, Description: agent.Description, Granted: agent.Permissions},
		{Number: 3, Name: customer.Name, Description: customer.Description, Granted: customer.Permissions},
		{Number: 4, Name: admin.Name, Description: admin.Description, Granted: admin.Permissions},
	}, map[int]string{2: service.RowUnchanged, 3: service.RowUnchanged, 4: service.RowUnchanged})
}
