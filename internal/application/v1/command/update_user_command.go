package command

import "github.com/dennis-dko/qubitdesk/internal/application/v1/common"

// UpdateUserCommand command to update existing user
type UpdateUserCommand struct {
	ID    uint
	Name  *string
	Email *string

	// Role is the role name to move the user to.
	Role *string

	// Roles are every role the account is to hold, by name, its main one first.
	// Nil leaves them; an empty list is refused, because an account holds a role.
	Roles []string

	// Version is the account's common.AccountVersion as the editor read it, empty
	// to change it whatever it says now.
	Version string
}

// UpdateUserCommandResult command to get update result of existing user
type UpdateUserCommandResult struct {
	Result *common.UserResult
}
