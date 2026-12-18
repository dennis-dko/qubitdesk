package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// RoleRepository repository functions for roles
type RoleRepository interface {
	Save(ctx context.Context, role *model.Role) (*model.Role, error)

	GetByID(ctx context.Context, id uint) (*model.Role, error)

	GetByName(ctx context.Context, name string) (*model.Role, error)

	GetAll(ctx context.Context) ([]*model.Role, error)

	Update(ctx context.Context, role *model.Role) (*model.Role, error)

	// Hold keeps every role from being deleted until release is called, and is
	// held by whatever gives an account a role, from finding the role to writing
	// the account. Any number of holds at once; DeleteUnassigned waits for all of
	// them. A holder must not ask for a second hold, which a deletion waiting
	// between the two would never let through.
	Hold() (release func())

	// DeleteUnassigned deletes a role that no account holds and reports zero, or
	// deletes nothing and reports how many accounts hold it. The count and the
	// deletion happen while nobody holds the roles, so an account moved to the
	// role in between cannot be counted as nobody - which left it pointing at a
	// role that was gone, with no rights at all, wherever the database did not
	// refuse the delete for the key.
	DeleteUnassigned(ctx context.Context, id uint) (assigned int, err error)
}
