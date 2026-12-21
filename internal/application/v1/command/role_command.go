package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// CreateRoleCommand makes a role. Every field left at its zero value grants
// less rather than more: no usage context is the agents', no reach into the
// teams is none beyond what each team gives the role, and no permission at all
// is refused.
type CreateRoleCommand struct {
	Name        string
	Description string

	// UsageContext is where the role is used; empty is the agents'.
	UsageContext model.UsageContext

	// AllTeams is how far the role reaches into every team, beyond what each
	// team's own access gives it; empty is not at all.
	AllTeams model.AccessLevel

	// AllClasses is how far the role reaches into every asset class, and
	// Classes the classes it reaches one by one; nothing is no class at all.
	AllClasses model.AccessLevel
	Classes    []model.ClassAccess

	Permissions []string
}

// UpdateRoleCommand corrects a role. A nil field is left as it is, so the
// reach into every team says its third state with a pointer to the empty
// level: not at all.
type UpdateRoleCommand struct {
	ID uint

	Name        *string
	Description *string

	UsageContext *model.UsageContext
	AllTeams     *model.AccessLevel
	AllClasses   *model.AccessLevel

	// Classes are every class the role is to reach one by one; nil leaves them,
	// and an empty list reaches none.
	Classes []model.ClassAccess

	// Permissions are every right the role is to grant; nil leaves them.
	Permissions []string

	// Version is the role's common.RoleVersion as the editor read it, empty to
	// change it whatever it says now.
	Version string
}
