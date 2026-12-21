package command

import "github.com/dennis-dko/qubitdesk/internal/application/v1/common"

// CreateUserCommand command to create new user
type CreateUserCommand struct {
	Name  string
	Email string

	// Role is the role name. Empty falls back to the least privileged role.
	Role string

	// Roles are every role the account holds, by name, its main one first;
	// left empty it holds Role alone. Role, where both are given, is one of
	// them and becomes the main one.
	Roles []string

	// Password may be empty, in which case the account is created with the
	// initial password and must change it on first use.
	Password string
}

// CreateUserCommandResult command to get create result of new user
type CreateUserCommandResult struct {
	Result *common.UserResult
}
