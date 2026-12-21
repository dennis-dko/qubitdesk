package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/query"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// UserService administers accounts. Deleting one leaves the tickets it owned
// without an owner.
type UserService interface {
	CreateUser(ctx context.Context, cmd command.CreateUserCommand) (*command.CreateUserCommandResult, error)
	GetUser(ctx context.Context, q query.GetUserQuery) (*query.GetUserQueryResult, error)
	ListUsers(ctx context.Context, q query.ListUsersQuery) (*query.ListUsersQueryResult, error)
	UpdateUser(ctx context.Context, cmd command.UpdateUserCommand) (*command.UpdateUserCommandResult, error)
	DeleteUser(ctx context.Context, cmd command.DeleteUserCommand) error
}

// OwnedTickets answers what an account would leave behind: how many tickets it
// owns that somebody still has to answer.
//
// Asked before an account is removed, by an administrator's deletion and by the
// directory synchronisation alike, so both say the same number about the same
// account.
type OwnedTickets interface {
	CountUnfinishedOwnedBy(ctx context.Context, userID uint) (int, error)
}

// UserApplicationService is the UserService the application runs with. An
// account the directory owns keeps the name and the address the directory
// gives it.
type UserApplicationService struct {
	userRepository repository.UserRepository
	roleRepository repository.RoleRepository

	// owned answers how many unfinished tickets an account owns, which is what
	// a deletion has to warn about.
	owned OwnedTickets

	// contacts says which accounts contacts sign in to the portal with, which
	// are given no role that administers.
	contacts repository.ContactRepository

	// purger removes an account together with everything that is its own.
	//
	// Deleting only the account row is not an option: the schema declares
	// foreign keys, so PostgreSQL refuses it outright, and SQLite and MySQL -
	// neither of which enforces them - accept it and leave tickets, sessions and
	// tokens behind pointing at nobody. Same request, two different wrong
	// answers, depending on a choice made in the installer.
	purger UserPurger

	// passkeys says whose accounts hold a passkey; nil leaves HasPasskeys false.
	passkeys repository.PasskeyRepository

	// edits lets one change of an account's name and address through at a time,
	// from the account as it stands to the write, so two changes sent with the
	// same version cannot both pass the check before either has written.
	edits accountGates
}

// WithPasskeys lets the account list say who holds a passkey, which is what the
// administrator removing a lost phone's ways in needs to know.
func (s *UserApplicationService) WithPasskeys(passkeys repository.PasskeyRepository) *UserApplicationService {
	s.passkeys = passkeys

	return s
}

// withPasskeys marks the results whose accounts hold a passkey.
func (s *UserApplicationService) withPasskeys(ctx context.Context, results []*common.UserResult) error {
	if s.passkeys == nil || len(results) == 0 {
		return nil
	}

	holders, err := s.passkeys.Holders(ctx)
	if err != nil {
		return err
	}

	for _, result := range results {
		result.HasPasskeys = holders[result.ID]
	}

	return nil
}

// NewUserApplicationService needs the tickets an account owns to say what
// deleting it would leave behind, the purger to remove it in one go, and the
// contacts to tell the accounts they sign in to the portal with.
func NewUserApplicationService(
	userRepo repository.UserRepository,
	roleRepo repository.RoleRepository,
	owned OwnedTickets,
	purger UserPurger,
	contacts repository.ContactRepository,
) *UserApplicationService {
	return &UserApplicationService{
		userRepository: userRepo,
		roleRepository: roleRepo,
		owned:          owned,
		purger:         purger,
		contacts:       contacts,
	}
}

var _ UserService = (*UserApplicationService)(nil)

// CreateUser processes the command to create a user
func (s *UserApplicationService) CreateUser(
	ctx context.Context,
	cmd command.CreateUserCommand,
) (*command.CreateUserCommandResult, error) {
	if err := validateUser(cmd.Name, cmd.Email); err != nil {
		return nil, err
	}

	// Held from finding the role to writing the account, so the role cannot be
	// deleted in between.
	release := s.roleRepository.Hold()
	defer release()

	roles, err := s.rolesFor(ctx, cmd.Role, cmd.Roles)
	if err != nil {
		return nil, err
	}

	// A user with no password cannot sign in, so a new account either gets the
	// password it was given or one that must be replaced on first use.
	password := cmd.Password
	mustChange := false

	if password == "" {
		password = SystemUserPassword
		mustChange = true
	}

	hash, err := security.HashPassword(password)
	if err != nil {
		return nil, passwordError(err)
	}

	account := &model.User{
		Name:               cmd.Name,
		Email:              normalizeEmail(cmd.Email),
		PasswordHash:       hash,
		MustChangePassword: mustChange,
	}
	account.HoldRoles(domainservice.RoleIDsOf(roles))

	createdUser, err := s.userRepository.Save(ctx, account)
	if err != nil {
		return nil, err
	}

	return &command.CreateUserCommandResult{
		Result: common.NewUserResultFromModel(createdUser)[0],
	}, nil
}

// GetUser processes the query to get a user
func (s *UserApplicationService) GetUser(
	ctx context.Context,
	q query.GetUserQuery,
) (*query.GetUserQueryResult, error) {
	if q.ID == 0 {
		return nil, apperror.InvalidFields("id")
	}

	user, err := s.userRepository.GetByID(ctx, q.ID)
	if err != nil {
		return nil, err
	}

	results := common.NewUserResultFromModel(user)
	if err := s.withPasskeys(ctx, results); err != nil {
		return nil, err
	}

	return &query.GetUserQueryResult{Result: results[0]}, nil
}

// ListUsers processes the query to get all users, applying optional paging.
func (s *UserApplicationService) ListUsers(
	ctx context.Context,
	q query.ListUsersQuery,
) (*query.ListUsersQueryResult, error) {
	allUsers, err := s.userRepository.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	// TotalCount reports the unpaged total so a client can size its pager.
	total := uint(len(allUsers))

	results := common.NewUserResultFromModel(paginate(allUsers, q.Page, q.Limit)...)
	if err := s.withPasskeys(ctx, results); err != nil {
		return nil, err
	}

	return &query.ListUsersQueryResult{Result: results, TotalCount: total}, nil
}

// UpdateUser processes the command to update a user
func (s *UserApplicationService) UpdateUser(
	ctx context.Context,
	cmd command.UpdateUserCommand,
) (*command.UpdateUserCommandResult, error) {
	if cmd.ID == 0 {
		return nil, apperror.InvalidFields("id")
	}

	leave, err := s.edits.enter(ctx, cmd.ID)
	if err != nil {
		return nil, err
	}

	defer leave()

	existingUser, err := s.userRepository.GetByID(ctx, cmd.ID)
	if err != nil {
		return nil, err
	}

	if err := common.RequireUnchanged(cmd.Version, common.AccountVersion(existingUser)); err != nil {
		return nil, err
	}

	// An account the directory owns is edited in the directory, with one
	// exception.
	//
	// The name and the address are copied from the entry on every
	// synchronisation, so changing them here lasts until the next run and then
	// silently reverts - which is worse than being refused, because it looks like
	// it worked. The role is the exception because the directory has no opinion
	// about it: it is decided here, for a person the directory only says exists.
	if existingUser.IsExternal {
		if cmd.Name != nil && *cmd.Name != existingUser.Name {
			return nil, apperror.Conflictf(
				"%q comes from the directory; the name is kept in step with the entry "+
					"there and changing it here would last until the next "+
					"synchronisation", existingUser.Email).
				WithCode("directoryAccountReadOnly", existingUser.Email)
		}

		if cmd.Email != nil && normalizeEmail(*cmd.Email) != existingUser.Email {
			return nil, apperror.Conflictf(
				"%q comes from the directory; the address is what the synchronisation "+
					"matches on and is not changed here", existingUser.Email).
				WithCode("directoryAccountReadOnly", existingUser.Email)
		}
	}

	if cmd.Name != nil {
		existingUser.Name = *cmd.Name
	}

	if cmd.Email != nil {
		existingUser.Email = normalizeEmail(*cmd.Email)
	}

	movesRoles := cmd.Role != nil || cmd.Roles != nil

	if movesRoles {
		// Held from finding the roles to writing the account, so none of them can
		// be deleted in between.
		release := s.roleRepository.Hold()
		defer release()

		var main string
		if cmd.Role != nil {
			main = *cmd.Role
		}

		roles, roleErr := s.rolesFor(ctx, main, cmd.Roles)
		if roleErr != nil {
			return nil, roleErr
		}

		// The same rules as the domain service's.
		if err := domainservice.RefuseRolesFor(ctx, s.contacts, existingUser, roles); err != nil {
			return nil, err
		}

		existingUser.HoldRoles(domainservice.RoleIDsOf(roles))
	}

	if err := validateUser(existingUser.Name, existingUser.Email); err != nil {
		return nil, err
	}

	if cmd.Name != nil || cmd.Email != nil {
		if err := s.userRepository.SetIdentity(ctx, existingUser); err != nil {
			return nil, err
		}
	}

	if movesRoles {
		if err := s.userRepository.SetRole(ctx, existingUser); err != nil {
			return nil, err
		}
	}

	updatedUser, err := s.userRepository.GetByID(ctx, existingUser.ID)
	if err != nil {
		return nil, err
	}

	return &command.UpdateUserCommandResult{
		Result: common.NewUserResultFromModel(updatedUser)[0],
	}, nil
}

// DeleteUser processes the command to delete a user
func (s *UserApplicationService) DeleteUser(ctx context.Context, cmd command.DeleteUserCommand) error {
	if cmd.ID == 0 {
		return apperror.InvalidFields("id")
	}

	user, err := s.userRepository.GetByID(ctx, cmd.ID)
	if err != nil {
		return err
	}

	// Deleting the built-in administrator would leave an installation with no
	// guaranteed way back in.
	if user.IsSystem {
		return apperror.Conflictf("the built-in administrator cannot be deleted").
			WithCode("adminUndeletable")
	}

	// An account the directory owns is removed by removing the entry there.
	//
	// Deleting it here removes a person, and the next synchronisation creates the
	// account again from the entry that is still in the directory - as a new
	// account, which owns none of the tickets the old one did. So the tickets
	// have lost their owner, the person is back, and nothing about the directory
	// has changed. Whoever meant to remove this person did not mean that.
	if user.IsExternal {
		return apperror.Conflictf(
			"%q comes from the directory; remove the entry there and the next "+
				"synchronisation removes this account", user.Email).
			WithCode("directoryAccountUndeletable", user.Email)
	}

	// How many tickets are about to be left without an owner. Counted rather
	// than loaded: the refusal needs the number and nothing else.
	unfinished, err := s.owned.CountUnfinishedOwnedBy(ctx, cmd.ID)
	if err != nil {
		return err
	}

	if unfinished > 0 && !cmd.Confirmed {
		return apperror.Conflictf(
			"%q owns %d tickets that are not finished, which would be left without an "+
				"owner; confirm to proceed",
			user.Email, unfinished).
			WithCode("deletionNeedsConfirming", user.Email, unfinished)
	}

	return s.purger.PurgeUser(ctx, cmd.ID)
}

// rolesFor are the roles a command names: Roles where it names any, Role among
// them made the main one, or else Role alone - the roles a new account is given
// where that is empty too. A name no role has is refused as the field that
// named it.
func (s *UserApplicationService) rolesFor(ctx context.Context, main string, names []string) ([]*model.Role, error) {
	if names == nil && strings.TrimSpace(main) == "" {
		return rolesStillThere(ctx, s.roleRepository, model.NewAccountRoles())
	}

	if names == nil {
		role, err := s.resolveRole(ctx, main)
		if err != nil {
			return nil, err
		}

		return []*model.Role{role}, nil
	}

	roles, err := domainservice.RolesNamed(ctx, s.roleRepository, names)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, apperror.InvalidFields("roles")
	}

	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(main) == "" {
		return roles, nil
	}

	first, err := s.resolveRole(ctx, main)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(roles, func(role *model.Role) bool { return role.ID == first.ID })
	if at < 0 {
		return nil, apperror.InvalidFields("role")
	}

	return append([]*model.Role{roles[at]}, slices.Delete(slices.Clone(roles), at, at+1)...), nil
}

// resolveRole is the role by a name a request gave, refused as the field that
// named it where no role has the name.
func (s *UserApplicationService) resolveRole(ctx context.Context, name string) (*model.Role, error) {
	role, err := s.roleRepository.GetByName(ctx, strings.TrimSpace(name))
	if err != nil {
		return nil, apperror.InvalidFields("role")
	}

	return role, nil
}

func validateUser(name, email string) error {
	var invalid []string

	// Empty and too long are both "not a name", and both have to be caught
	// here: the column enforces the second only on PostgreSQL and MySQL, so on
	// SQLite it is stored and everywhere else it is a driver error the caller
	// reads as a broken application.
	if strings.TrimSpace(name) == "" || model.TooLong(name, model.MaxNameLength) {
		invalid = append(invalid, "name")
	}

	if !validEmail(email) || model.TooLong(email, model.MaxEmailLength) {
		invalid = append(invalid, "email")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}
