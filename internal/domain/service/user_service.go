package service

import (
	"context"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// UserDomainService holds the rules about what an account may be made: the
// built-in administrator keeps a role that can still administer and stays in
// use, nobody takes their own account out of use, and an account a contact
// signs in to the portal with is given no role that administers.
type UserDomainService struct {
	userRepository    repository.UserRepository
	roleRepository    repository.RoleRepository
	contactRepository repository.ContactRepository
}

// NewUserDomainService needs the roles to see what the one an account is moved
// to may do, and the contacts to see whether the account is one of theirs.
func NewUserDomainService(
	userRepo repository.UserRepository,
	roleRepo repository.RoleRepository,
	contactRepo repository.ContactRepository,
) *UserDomainService {
	return &UserDomainService{
		userRepository:    userRepo,
		roleRepository:    roleRepo,
		contactRepository: contactRepo,
	}
}

// RefuseAdministeringContact refuses a role holding rights over the
// installation for an account a contact signs in to the portal with.
//
// Such an account is reached from the customers' side: whoever keeps the
// contacts gives it its password, and so knows a password that opens it. That is
// harmless while the account can do nothing but follow the contact's tickets,
// and it is the installation once the account administers it. So the rights
// that amount to the installation are never handed to a contact's account, as
// they are never handed to the role every directory entry arrives with.
func RefuseAdministeringContact(
	ctx context.Context,
	contacts repository.ContactRepository,
	user *model.User,
	role *model.Role,
) error {
	if !role.Administers() {
		return nil
	}

	_, err := contacts.GetByUserID(ctx, user.ID)

	switch {
	case err == nil:
		return apperror.Conflictf("%q signs in to the portal as a contact and is not given %q, which "+
			"administers the installation", user.Email, role.Name).
			WithCode("portalAccountAdministers", user.Email, role.Name)
	case apperror.KindOf(err) == apperror.KindNotFound:
		return nil
	default:
		return err
	}
}

// AssignRoleToUser moves a user to the named role.
func (s *UserDomainService) AssignRoleToUser(
	ctx context.Context,
	userID uint,
	roleName string,
) (*model.User, error) {
	return s.AssignRolesToUser(ctx, userID, []string{roleName})
}

// AssignRolesToUser gives a user the named roles, the first its main one.
func (s *UserDomainService) AssignRolesToUser(ctx context.Context, userID uint, roleNames []string) (*model.User, error) {
	user, err := s.userRepository.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Held from finding the roles to writing the account, so none of them can
	// be deleted in between.
	release := s.roleRepository.Hold()
	defer release()

	roles, err := RolesNamed(ctx, s.roleRepository, roleNames)
	if err != nil {
		return nil, err
	}

	if err := RefuseRolesFor(ctx, s.contactRepository, user, roles); err != nil {
		return nil, err
	}

	user.HoldRoles(RoleIDsOf(roles))

	if err := s.userRepository.SetRole(ctx, user); err != nil {
		return nil, err
	}

	return s.userRepository.GetByID(ctx, userID)
}

// RolesNamed are the roles by these names, each once, in the order first named.
// An account holds a role, so no name at all is refused; a name no role has is
// the repository's answer, which the caller turns into its own.
func RolesNamed(ctx context.Context, roles repository.RoleRepository, names []string) ([]*model.Role, error) {
	if len(names) == 0 {
		return nil, apperror.InvalidFields("roles")
	}

	named := make([]*model.Role, 0, len(names))

	for _, name := range names {
		role, err := roles.GetByName(ctx, name)
		if err != nil {
			return nil, err
		}

		if !slices.ContainsFunc(named, func(held *model.Role) bool { return held.ID == role.ID }) {
			named = append(named, role)
		}
	}

	return named, nil
}

// RoleIDsOf are the roles' ids, in their order.
func RoleIDsOf(roles []*model.Role) []uint {
	ids := make([]uint, 0, len(roles))
	for _, role := range roles {
		ids = append(ids, role.ID)
	}

	return ids
}

// RefuseRolesFor refuses roles an account may not hold together. The built-in
// administrator keeps a role that can still administer among them, or an
// installation could lock itself out of its own user management - one beside
// its main role is enough, because what the roles grant adds up. And an account
// a contact signs in to the portal with is given none that administers.
func RefuseRolesFor(
	ctx context.Context,
	contacts repository.ContactRepository,
	user *model.User,
	roles []*model.Role,
) error {
	if user.IsSystem && !slices.ContainsFunc(roles, func(held *model.Role) bool { return held.Has(model.PermRoleWrite) }) {
		role := roles[0]

		return apperror.Conflictf(
			"the built-in administrator keeps a role that grants %[2]q, and %[1]q does not grant it",
			role.Name, model.PermRoleWrite).
			WithCode("adminRoleMustAdminister", role.Name, model.PermRoleWrite)
	}

	for _, role := range roles {
		if err := RefuseAdministeringContact(ctx, contacts, user, role); err != nil {
			return err
		}
	}

	return nil
}

// SetAccess decides whether an account may be used: in use, deactivated until
// somebody activates it again, or locked to the end of lastDay where the account
// keeps its days. Its hours stay either way, which is the point: before this,
// keeping somebody out meant deleting the account and everything recorded
// against it.
//
// Two accounts are refused. The built-in administrator is the guaranteed way
// back into an installation, and taking it out of use would leave none. And
// nobody changes their own here: an administrator who locked themselves out
// would need somebody else to let them back in, and there is no version of
// that anybody meant to do.
//
// actor is whoever asks, as an account rather than an id beside userID, which a
// transposed call would turn into locking the caller instead.
// instanceTimezone is the installation's, for an account that keeps no zone of
// its own.
func (s *UserDomainService) SetAccess(
	ctx context.Context,
	actor *model.User,
	userID uint,
	access model.Access,
	lastDay *time.Time,
	instanceTimezone string,
) (*model.User, error) {
	user, err := s.userRepository.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.IsSystem {
		return nil, apperror.Conflictf("the built-in administrator cannot be taken out of use").
			WithCode("cannotDeactivateBuiltInAdmin")
	}

	if actor != nil && actor.ID == user.ID {
		return nil, apperror.Conflictf("an account cannot take itself out of use").
			WithCode("cannotDeactivateOwnAccount")
	}

	// Whole seconds, which is what MySQL keeps: a moment it rounds on the way in
	// would read back as a different one.
	now := time.Now().Truncate(time.Second)

	switch access {
	case model.AccessActive:
		user.DeactivatedAt, user.LockedUntil = nil, nil
	case model.AccessDeactivated:
		takeOutOfUse(user, now)
		user.LockedUntil = nil
	case model.AccessLocked:
		if lastDay == nil {
			return nil, apperror.Invalidf("a lock needs the last day it lasts").WithCode("lockNeedsALastDay")
		}

		end := model.LockEnd(*lastDay, user.TimezoneOf(instanceTimezone))
		if !now.Before(end) {
			return nil, apperror.Invalidf("a lock cannot end before today").WithCode("lockEndsInThePast")
		}

		takeOutOfUse(user, now)
		user.LockedUntil = &end
	default:
		return nil, apperror.Invalidf("an account is active, deactivated or locked, not %q", access).
			WithCode("unknownAccess", string(access))
	}

	// An administrator's choice, whatever it is: an account they take out of use
	// is not put back by the directory switching it on, which only undoes what a
	// synchronisation did.
	user.DeactivatedByDirectory = false

	if err := s.userRepository.SetAccess(ctx, user); err != nil {
		return nil, err
	}

	return s.userRepository.GetByID(ctx, user.ID)
}

// takeOutOfUse dates an account's leaving use to now, unless it is already out
// of use: turning a deactivation into a lock, or a lock into a deactivation, is
// still the same absence, and the date says when it began.
func takeOutOfUse(user *model.User, now time.Time) {
	if user.AccessAt(now) == model.AccessActive {
		user.DeactivatedAt = &now
	}
}
