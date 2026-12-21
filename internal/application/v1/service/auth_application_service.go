package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// Credentials of the built-in administrator created on first start. The
// password is intentionally well known; the account is flagged
// MustChangePassword so both the API and the UI keep demanding a change.
const (
	SystemUserEmail    = "admin@local"
	SystemUserName     = "System Administrator"
	SystemUserPassword = "changeme123"
)

// Principal is an authenticated user together with the permissions their roles
// currently grant.
type Principal struct {
	User *model.User

	// Role is the account's main role; Roles are all it holds, the main one
	// first, and Permissions what all of them grant together.
	Role        *model.Role
	Roles       []*model.Role
	Permissions []string

	// SignedInAt is when the session this principal was resolved from was
	// opened - the moment its owner signed in - and zero for a caller no sign-in
	// brought: a personal token, authentication switched off, or the application
	// itself. Read back from the database, so on MySQL it is whole seconds.
	SignedInAt time.Time

	// System marks the application itself acting - the automation running a
	// job - which holds every right on the staff side, reaches every queue and
	// is written into a ticket's history and articles as the system rather than
	// as an account. It is made in this package, by theApplication, and never
	// from a request.
	System bool
}

// theApplication is the principal the automation acts as.
func theApplication() *Principal {
	return &Principal{Permissions: model.AdminPermissions(), System: true}
}

// Can reports whether the principal holds the permission.
func (p *Principal) Can(permission string) bool {
	return slices.Contains(p.Permissions, permission)
}

// AuthService authenticates users and resolves what they may do.
type AuthService struct {
	users repository.UserRepository
	roles repository.RoleRepository

	// timezone names the installation's zone, which an account keeping none of
	// its own reads its days in - among them the day a lock is said to last to.
	timezone func(context.Context) (string, error)
}

// WithInstanceTimezone says where to read the installation's zone. Without it a
// lock's last day is read in UTC, which is what an installation that never
// chose a zone keeps.
func (s *AuthService) WithInstanceTimezone(timezone func(context.Context) (string, error)) *AuthService {
	s.timezone = timezone

	return s
}

func (s *AuthService) instanceTimezone(ctx context.Context) string {
	if s.timezone == nil {
		return model.DefaultTimezone
	}

	name, err := s.timezone(ctx)
	if err != nil {
		return model.DefaultTimezone
	}

	return name
}

// refuseOutOfUse refuses an account an administrator has taken out of use, and
// says how it stands: deactivated, or locked to the end of a day read where the
// account keeps its days.
//
// Every way into an account asks this only once whoever asks has proved who
// they are - a password that matched, a passkey, a ticket, a token - so saying
// how the account stands tells nobody who is guessing anything, and tells the
// person who is not why their password no longer works. The maintainer's choice
// on 2026-12-06, over the silence a directory gives an account it has switched
// off.
func (s *AuthService) refuseOutOfUse(ctx context.Context, user *model.User) error {
	switch user.AccessAt(time.Now()) {
	case model.AccessDeactivated:
		return apperror.Conflictf("this account has been deactivated").WithCode("accountDeactivated")
	case model.AccessLocked:
		lastDay := model.LastLockedDay(*user.LockedUntil, user.TimezoneOf(s.instanceTimezone(ctx)))

		return apperror.Conflictf("this account is locked to the end of %s", lastDay.Format(time.DateOnly)).
			WithCode("accountLocked", lastDay.Format(time.DateOnly))
	default:
		return nil
	}
}

// OutOfUse reports whether err is refuseOutOfUse's refusal: the account has been
// taken out of use, which is how it stands rather than a failure of whoever
// asked - a sign-in tells the person so, and a reminder has nothing to say.
func OutOfUse(err error) bool {
	detail, coded := apperror.Detail(err)

	return coded && (detail.Code == "accountDeactivated" || detail.Code == "accountLocked")
}

// NewAuthService keeps nothing between calls: every answer is read from the
// accounts and roles as they stand, which is what refuses a withdrawn right on
// the very next request.
func NewAuthService(users repository.UserRepository, roles repository.RoleRepository) *AuthService {
	return &AuthService{users: users, roles: roles}
}

// PrincipalByID resolves what an account may do right now, from the account
// alone.
//
// Deliberately not SessionService.Resolve, which answers the same question for a
// request and does one more thing on the way: it records the session as used.
// That is right for a request somebody made and wrong for a background check -
// the idle timeout exists to end a session nobody is using, and a check asking
// on behalf of a tab that is merely open would be the thing that stops it ever
// firing.
//
// So this reads the account and its role and nothing else. It says what the
// rights are, never that the session is still good; whoever calls it already
// knows which account it is asking about.
func (s *AuthService) PrincipalByID(ctx context.Context, id uint) (*Principal, error) {
	user, err := s.users.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	return s.principalFor(ctx, user)
}

// principalFor is what an account may do, and the one place every way of acting
// as an account passes through - a session, a token, the address of its
// calendar, a notification, the event stream - so an account out of use is
// refused here once rather than by each of them.
func (s *AuthService) principalFor(ctx context.Context, user *model.User) (*Principal, error) {
	if err := s.refuseOutOfUse(ctx, user); err != nil {
		return nil, err
	}

	// A role that has gone grants nothing rather than refusing the account, so
	// the rest of the system still treats it as a valid account with what its
	// other roles give it.
	held, err := rolesOf(ctx, s.roles, user)
	if err != nil {
		return nil, err
	}

	return principalOf(user, held), nil
}

// heldRoles are every role the caller holds: Roles, or its main role alone where
// a principal was made from one.
func (p *Principal) heldRoles() []*model.Role {
	if len(p.Roles) > 0 {
		return p.Roles
	}

	if p.Role != nil {
		return []*model.Role{p.Role}
	}

	return nil
}

// holdsRole reports whether the caller holds the role, whichever of its roles
// it is.
func (p *Principal) holdsRole(id uint) bool {
	if p.Role != nil && p.Role.ID == id {
		return true
	}

	return slices.ContainsFunc(p.Roles, func(role *model.Role) bool { return role.ID == id })
}

// EnsureSystemUser creates the built-in administrator if it is missing.
//
// It runs on every start rather than in a migration so an account that was
// deleted directly in the database is restored, and so the password is hashed
// by the same code that verifies it.
func (s *AuthService) EnsureSystemUser(ctx context.Context) (created bool, err error) {
	if existing, err := s.users.GetByEmail(ctx, SystemUserEmail); err == nil {
		return false, s.repairSystemUser(ctx, existing)
	}

	adminRole, err := s.roles.GetByName(ctx, model.RoleSuperuser)
	if err != nil {
		return false, err
	}

	hash, err := security.HashPassword(SystemUserPassword)
	if err != nil {
		return false, apperror.Internal(err)
	}

	_, err = s.users.Save(ctx, &model.User{
		Name:               SystemUserName,
		Email:              SystemUserEmail,
		RoleID:             adminRole.ID,
		PasswordHash:       hash,
		MustChangePassword: true,
		IsSystem:           true,
	})
	if err != nil {
		return false, err
	}

	return true, nil
}

// repairSystemUser restores the two properties the built-in administrator is
// defined by, in case a directory sync, a migration or a hand-edited database
// row ever took them away.
//
// It runs on every start because this account is the guaranteed way back into
// an installation, and an account the directory owns would not be that.
func (s *AuthService) repairSystemUser(ctx context.Context, user *model.User) error {
	if user.IsSystem && !user.IsExternal && user.ExternalID == "" {
		return nil
	}

	return s.users.RestoreSystemUser(ctx, user.ID)
}

// SystemUserOpensWithInitialPassword reports whether the built-in administrator
// still signs in with the password the README documents - which, until somebody
// changes it, lets anybody who can reach the installation sign in as it.
func (s *AuthService) SystemUserOpensWithInitialPassword(ctx context.Context) (bool, error) {
	user, err := s.users.GetByEmail(ctx, SystemUserEmail)
	if err != nil {
		return false, err
	}

	return security.VerifyPassword(user.PasswordHash, SystemUserPassword), nil
}

// ChangePassword sets a new password for the user, clearing the
// must-change flag.
func (s *AuthService) ChangePassword(ctx context.Context, userID uint, current, next string) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if !security.VerifyPassword(user.PasswordHash, current) {
		return apperror.Invalidf("the current password is not correct").WithCode("wrongCurrentPassword")
	}

	if current == next {
		return apperror.Invalidf("the new password must differ from the current one").
			WithCode("passwordUnchanged")
	}

	hash, err := security.HashPassword(next)
	if err != nil {
		return passwordError(err)
	}

	return s.users.SetPassword(ctx, user.ID, hash, false)
}

// SetPassword gives an account a password without asking for the one it had.
//
// For an administrator letting somebody back in who has forgotten theirs. That
// was impossible: a password is set at creation and changed by its owner through
// ChangePassword, which asks for the current one, so the only remaining move was
// to delete the account - taking every hour recorded in it - and make it again.
// The choice was somebody's time or somebody's access.
//
// The account is flagged to change it, exactly as a new one is, so what the
// administrator typed does not stay standing as a password a second person once
// knew. Note what that flag does and does not do: it stops the account using the
// application, and it deliberately does not stop signing in or setting a new
// password - it cannot, or nobody could ever get out of it.
//
// Refused for a directory account. The password of one lives in the directory
// and is checked against it; the local hash is only consulted for an account
// that is not external, so writing one here would store something that can never
// be used and report success for a reset that did not happen.
//
// Whether the caller may do this at all, and whether it is their own account, is
// the interface's question rather than this one's - this is handed a user id and
// a password and says whether the account can take one.
func (s *AuthService) SetPassword(ctx context.Context, userID uint, next string) error {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.IsExternal {
		return apperror.Conflictf(
			"%q comes from the directory; its password is kept there and is checked "+
				"against it, so one set here would never be used", user.Email).
			WithCode("directoryAccountReadOnly", user.Email)
	}

	hash, err := security.HashPassword(next)
	if err != nil {
		return passwordError(err)
	}

	return s.users.SetPassword(ctx, user.ID, hash, true)
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// passwordError names the one failure hashing a password reports that the person
// typing it can act on.
//
// It reached them as bare prose from a package that knows nothing about who is
// reading - "password must be at least 12 characters", in English, whatever
// language they had chosen. Everything else out of bcrypt is a fault rather than
// an instruction, and stays as it was.
func passwordError(err error) *apperror.Error {
	if errors.Is(err, security.ErrPasswordTooShort) {
		return apperror.Invalidf("%v", err).
			WithCode("passwordTooShort", security.MinPasswordLength)
	}

	// The other end, and the one that used to escape as bcrypt's own sentence.
	// The limit is in bytes, so the message says characters and the translation
	// says why a German passphrase reaches it sooner.
	if errors.Is(err, security.ErrPasswordTooLong) {
		return apperror.Invalidf("%v", err).
			WithCode("passwordTooLong", security.MaxPasswordLength)
	}

	return apperror.Invalidf("%v", err)
}
