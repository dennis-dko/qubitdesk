package rest

import (
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A role says its description is as it shipped only while it is: a shipped
// role's untouched words are translated on screen, a shipped role's rewritten
// ones and a role of the installation's own are shown as written.
func TestARoleSaysWhetherItsDescriptionIsAsShipped(t *testing.T) {
	shipped, ok := model.ShippedDescription(model.RoleTicketAgentBase)
	if !ok || shipped == "" {
		t.Fatalf("%s ships no description", model.RoleTicketAgentBase)
	}

	for _, role := range []struct {
		role model.Role
		want bool
	}{
		{model.Role{Name: model.RoleTicketAgentBase, Description: shipped}, true},
		{model.Role{Name: model.RoleTicketAgentBase, Description: "Works the tickets of the second line"}, false},
		{model.Role{Name: "Desk Reviewer", Description: shipped}, false},
	} {
		if got := newRoleResponse(&role.role).DescriptionShipped; got != role.want {
			t.Errorf("%q described %q says its description is as shipped: %v, want %v",
				role.role.Name, role.role.Description, got, role.want)
		}
	}
}
