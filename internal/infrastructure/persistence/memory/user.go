package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// UserRepository is an in-memory repository.UserRepository.
type UserRepository struct {
	store *store[model.User]

	// roles resolves the role name on read. The SQL repository does this with
	// a join; without it here the two implementations would disagree and
	// tests against this one would give false confidence.
	roles *RoleRepository
}

// NewUserRepository creates an empty in-memory user repository.
func NewUserRepository() *UserRepository {
	return &UserRepository{store: newStore[model.User]("user")}
}

var _ repository.UserRepository = (*UserRepository)(nil)

// withNames fills in the display names the SQL repository joins in: the user's
// roles', and its substitute's.
func (r *UserRepository) withNames(user *model.User) *model.User {
	if user != nil && user.OutOfOffice != nil {
		// A copy, because what was read shares the period with what is kept.
		period := *user.OutOfOffice
		period.SubstituteName = ""

		if period.SubstituteID != nil {
			if substitute, err := r.store.get(*period.SubstituteID); err == nil {
				period.SubstituteName = substitute.Name
			}
		}

		user.OutOfOffice = &period
	}

	if user == nil || r.roles == nil || user.RoleID == 0 {
		return user
	}

	if role, err := r.roles.store.get(user.RoleID); err == nil {
		user.RoleName = role.Name
	}

	user.RoleNames = make([]string, 0, len(user.Roles()))
	for _, id := range user.Roles() {
		name := ""
		if role, err := r.roles.store.get(id); err == nil {
			name = role.Name
		}

		user.RoleNames = append(user.RoleNames, name)
	}

	return user
}

func (r *UserRepository) Save(_ context.Context, user *model.User) (*model.User, error) {
	if !user.RolesInOrder() {
		return nil, apperror.Internal(fmt.Errorf("the main role %d does not lead the roles %v", user.RoleID, user.Roles()))
	}

	r.store.mu.RLock()
	for _, existing := range r.store.items {
		if existing.Email == user.Email {
			r.store.mu.RUnlock()

			return nil, apperror.Conflictf("a user with email %q already exists", user.Email).
				WithCode("emailTaken", user.Email)
		}
	}
	r.store.mu.RUnlock()

	return r.withNames(r.store.add(user, func(u *model.User, id uint) {
		u.ID = id

		if u.ReadUntil.IsZero() {
			u.ReadUntil = time.Now()
		}
	})), nil
}

func (r *UserRepository) GetByID(_ context.Context, id uint) (*model.User, error) {
	user, err := r.store.get(id)
	if err != nil {
		return nil, err
	}

	return r.withNames(user), nil
}

func (r *UserRepository) GetByEmail(_ context.Context, email string) (*model.User, error) {
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()

	for _, user := range r.store.items {
		if strings.EqualFold(user.Email, email) {
			found := *user

			return r.withNames(&found), nil
		}
	}

	return nil, apperror.NotFound("user", email)
}

func (r *UserRepository) GetByExternalID(_ context.Context, externalID string) (*model.User, error) {
	if externalID == "" {
		return nil, apperror.NotFound("user", "")
	}

	r.store.mu.RLock()
	defer r.store.mu.RUnlock()

	for _, user := range r.store.items {
		if user.ExternalID == externalID {
			found := *user

			return r.withNames(&found), nil
		}
	}

	return nil, apperror.NotFound("user", externalID)
}

// ForgetExternalIDs clears every recorded identifier under one lock, as the SQL
// repository does in one statement.
func (r *UserRepository) ForgetExternalIDs(_ context.Context) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, user := range r.store.items {
		user.ExternalID = ""
	}

	return nil
}

func (r *UserRepository) GetAll(_ context.Context) ([]*model.User, error) {
	users := r.store.all()
	for _, user := range users {
		r.withNames(user)
	}

	return users, nil
}

// SetIdentity changes the stored account under the store's lock, as every
// writer below does, rather than storing back a changed copy. A copy read
// before another writer's change puts that change back, which is what the SQL
// repository's one-statement writers prevent - and the tests driving the
// services through this store would pass while that one lost it.
func (r *UserRepository) SetIdentity(_ context.Context, user *model.User) error {
	return r.store.change(user.ID, func(current *model.User) error {
		if r.emailTakenBy(user.ID, user.Email) {
			return emailTaken(user.Email)
		}

		current.Name, current.Email = user.Name, user.Email

		return nil
	})
}

func (r *UserRepository) SetRole(_ context.Context, user *model.User) error {
	if !user.RolesInOrder() {
		return apperror.Internal(fmt.Errorf("the main role %d does not lead the roles %v", user.RoleID, user.Roles()))
	}

	return r.store.change(user.ID, func(current *model.User) error {
		current.RoleID, current.RoleIDs = user.RoleID, append([]uint(nil), user.Roles()...)

		return nil
	})
}

func (r *UserRepository) SetPassword(_ context.Context, id uint, hash string, mustChange bool) error {
	return r.store.change(id, func(current *model.User) error {
		current.PasswordHash, current.MustChangePassword = hash, mustChange

		return nil
	})
}

func (r *UserRepository) SetDirectoryEntry(_ context.Context, user *model.User) error {
	return r.store.change(user.ID, func(current *model.User) error {
		if r.emailTakenBy(user.ID, user.Email) {
			return emailTaken(user.Email)
		}

		current.Name, current.Email = user.Name, user.Email
		current.IsExternal, current.ExternalID = user.IsExternal, user.ExternalID
		current.PasswordHash, current.MustChangePassword = user.PasswordHash, user.MustChangePassword

		return nil
	})
}

func (r *UserRepository) RestoreSystemUser(_ context.Context, id uint) error {
	return r.store.change(id, func(current *model.User) error {
		current.IsSystem, current.IsExternal, current.ExternalID = true, false, ""

		return nil
	})
}

// emailTakenBy reports whether an account other than id has the address, which
// the SQL column's UNIQUE refuses. The caller holds the store's lock.
func (r *UserRepository) emailTakenBy(id uint, email string) bool {
	for otherID, other := range r.store.items {
		if otherID != id && other.Email == email {
			return true
		}
	}

	return false
}

func emailTaken(email string) error {
	return apperror.Conflictf("a user with email %q already exists", email).WithCode("emailTaken", email)
}

func (r *UserRepository) SetAccess(_ context.Context, user *model.User) error {
	return r.store.change(user.ID, func(current *model.User) error {
		current.DeactivatedAt, current.LockedUntil = copyOf(user.DeactivatedAt), copyOf(user.LockedUntil)
		current.DeactivatedByDirectory = user.DeactivatedByDirectory

		return nil
	})
}

func (r *UserRepository) SetOutOfOffice(_ context.Context, id uint, period *model.OutOfOffice) error {
	return r.store.change(id, func(current *model.User) error {
		current.OutOfOffice = nil

		if period != nil {
			kept := model.OutOfOffice{Start: period.Start, End: period.End, SubstituteID: copyOf(period.SubstituteID)}
			current.OutOfOffice = &kept
		}

		return nil
	})
}

func (r *UserRepository) SetPreference(
	_ context.Context,
	id uint,
	field repository.Preference,
	value string,
) error {
	return r.store.change(id, func(current *model.User) error {
		switch field {
		case repository.PreferenceTourSeen:
			current.TourSeen = value == "true"
		case repository.PreferenceLanguage:
			current.Language = value
		case repository.PreferenceTimezone:
			current.Timezone = value
		case repository.PreferenceTheme:
			current.Theme = value
		case repository.PreferenceDashboard:
			current.Dashboard = model.DashboardOf(value)
		default:
			return fmt.Errorf("unknown user preference %d", field)
		}

		return nil
	})
}

func (r *UserRepository) SetTOTP(_ context.Context, id uint, secret string, enabled bool) error {
	return r.store.change(id, func(current *model.User) error {
		current.TOTPSecret, current.TOTPEnabled = secret, enabled

		return nil
	})
}

// copyOf is a pointer to a copy, so a caller changing the value it passed in later
// does not reach into what was stored - which no SQL database would let it do.
func copyOf[T any](value *T) *T {
	if value == nil {
		return nil
	}

	kept := *value

	return &kept
}

func (r *UserRepository) Delete(_ context.Context, id uint) error {
	return r.store.delete(id)
}
