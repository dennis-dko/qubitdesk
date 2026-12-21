package service

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// rolesOf are the roles an account holds, its main role first. A role that has
// gone is left out, because it grants nothing; any other failure to read one is
// an error, because a check that read it as "no rights" would let through what
// it was asked to stop.
func rolesOf(ctx context.Context, roles repository.RoleRepository, user *model.User) ([]*model.Role, error) {
	held := make([]*model.Role, 0, len(user.Roles()))

	for _, id := range user.Roles() {
		role, err := roles.GetByID(ctx, id)
		if apperror.KindOf(err) == apperror.KindNotFound {
			continue
		}

		if err != nil {
			return nil, err
		}

		held = append(held, role)
	}

	return held, nil
}

// combinedRole is one role standing for every role an account holds: the main
// role's id and name, and what all of them grant together - so a check asking
// whether "the account's role" has a right asks it of all of them. None where
// the account holds no role there is.
func combinedRole(held []*model.Role) *model.Role {
	if len(held) == 0 {
		return nil
	}

	combined := *held[0]
	combined.Permissions = nil
	granted := map[string]bool{}

	for _, role := range held {
		for _, permission := range role.Permissions {
			if !granted[permission] {
				granted[permission] = true
				combined.Permissions = append(combined.Permissions, permission)
			}
		}
	}

	return &combined
}

// accountRole reads the roles an account holds and combines them, as
// combinedRole says.
func accountRole(ctx context.Context, roles repository.RoleRepository, user *model.User) (*model.Role, error) {
	held, err := rolesOf(ctx, roles, user)
	if err != nil {
		return nil, err
	}

	return combinedRole(held), nil
}

// principalOf is what an account may do, from roles read already: every one it
// holds, its main one as Role.
func principalOf(user *model.User, held []*model.Role) *Principal {
	caller := &Principal{User: user, Roles: held}

	for _, role := range held {
		if role.ID == user.RoleID {
			caller.Role = role
		}
	}

	if combined := combinedRole(held); combined != nil {
		caller.Permissions = combined.Permissions
	}

	return caller
}
