package service

import (
	"context"
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// rolesForArrival are the roles an account the directory brings in starts with.
//
// One function for both ways an account arrives, a first sign-in and a
// synchronisation, because each used to decide this for itself and both decided
// it the same wrong way: the everyday role fixed at start-up, whatever the
// directory settings said.
//
// The directory's default role where it names a role that exists and holds none
// of the built-in administrator's rights; the fallback's roles otherwise - the
// roles a new account is given - each that is still there, and Agent User,
// which nothing deletes, where none is. A role that has gone since it was
// chosen is not a reason to turn somebody away at the door, and a role that
// administers is never handed out this way - sign-in refuses to let the
// directory claim an administering account, and a default that administers
// would give every entry anybody writes to the directory the accounts, the
// roles or the installation itself. The settings refuse to store one; this
// catches a role given one of those rights afterwards.
func rolesForArrival(
	ctx context.Context,
	roles repository.RoleRepository,
	configured string,
	fallback []string,
) ([]*model.Role, error) {
	if configured != "" {
		role, err := roles.GetByName(ctx, configured)

		switch {
		case err == nil && !role.Administers():
			return []*model.Role{role}, nil
		case err != nil && apperror.KindOf(err) != apperror.KindNotFound:
			return nil, err
		}
	}

	return rolesStillThere(ctx, roles, fallback)
}

// rolesStillThere are the roles by these names that are still there, in their
// order, and Agent User, which nothing deletes, where none is: the roles a new
// account is given are shipped roles an installation may have deleted.
func rolesStillThere(ctx context.Context, roles repository.RoleRepository, names []string) ([]*model.Role, error) {
	held := make([]*model.Role, 0, len(names))

	for _, name := range names {
		role, err := roles.GetByName(ctx, name)

		switch {
		case err == nil && !slices.ContainsFunc(held, func(kept *model.Role) bool { return kept.ID == role.ID }):
			held = append(held, role)
		case err != nil && apperror.KindOf(err) != apperror.KindNotFound:
			return nil, err
		}
	}

	if len(held) > 0 {
		return held, nil
	}

	role, err := roles.GetByName(ctx, model.RoleAgentUser)
	if err != nil {
		return nil, err
	}

	return []*model.Role{role}, nil
}

// roleReachesOthers reports whether a role holds a right beyond an agent's own
// work: one of the administration's, or one that sets up how every ticket is
// sorted, worked on or acted on - the queues and their access, the automation,
// the mailboxes and notifications, the catalog and the inventory. A local
// account holding one is never taken over by a directory entry naming its
// address.
//
// Wider than what keeps the directory's default role in check, on purpose, and
// decided by the maintainer on 2026-12-03 for the time recording this was
// cloned from, whose manager reached the accounts assigned to it: taking such an
// account over hands what it reaches to whoever wrote the entry. Here a macro
// acts on every ticket it is given, deleting included, and a mailbox's password
// opens somebody's mail. An agent is adopted as it always was.
func roleReachesOthers(role *model.Role) bool {
	return slices.ContainsFunc(role.Permissions, func(right string) bool {
		return !slices.Contains(model.AgentPermissions(), right)
	})
}
