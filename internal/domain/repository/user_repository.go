package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// UserRepository repository functions for user
type UserRepository interface {
	// Save stores a new account. One given no ReadUntil has read everything
	// written before the moment it is stored.
	Save(ctx context.Context, user *model.User) (*model.User, error)

	GetByID(ctx context.Context, id uint) (*model.User, error)

	// GetByEmail resolves the login identifier used for authentication.
	GetByEmail(ctx context.Context, email string) (*model.User, error)

	// GetByExternalID resolves a directory-backed account by the identifier
	// the directory assigned it. That identifier outlives a rename, which the
	// mail address does not.
	GetByExternalID(ctx context.Context, externalID string) (*model.User, error)

	// ForgetExternalIDs clears the identifier every account recorded from the
	// directory, in one write, so each is matched by its address again until its
	// owner next signs in and records the identifier the directory gives now.
	ForgetExternalIDs(ctx context.Context) error

	GetAll(ctx context.Context) ([]*model.User, error)

	// Every writer below writes the columns it names and nothing else, and there
	// is no writer of the whole row. Read the row, change one field, write it all
	// back, and whatever somebody changed in between is gone - which is not
	// theoretical: recording the guided tour as seen erased a two-factor secret
	// issued a moment earlier, and a password changed while an administrator moved
	// the account to another role put the old role back, because each had read
	// the same row. Each writer takes the account rather than its fields where two
	// of those share a type, so they cannot be transposed without a word.

	// SetIdentity writes the account's name and address.
	SetIdentity(ctx context.Context, user *model.User) error

	// SetRole writes the account's role. Whoever calls it holds RoleRepository.Hold
	// from finding the role to this write, so the role cannot be deleted in
	// between; TestEveryWriteOfAnAccountsRoleHoldsTheRoles says so of every caller.
	SetRole(ctx context.Context, user *model.User) error

	// SetPassword writes the password's hash and whether it must be replaced at the
	// next sign-in - one fact, so one statement.
	SetPassword(ctx context.Context, id uint, hash string, mustChange bool) error

	// SetDirectoryEntry writes what the directory decides about an account: its
	// name and address, whether the directory owns it and the identifier it gave
	// it, and the local password, which an account the directory takes over gives
	// up.
	SetDirectoryEntry(ctx context.Context, user *model.User) error

	// RestoreSystemUser makes the account the built-in administrator again and
	// the installation's own rather than the directory's.
	RestoreSystemUser(ctx context.Context, id uint) error

	// SetPreference writes one of the settings a person changes in passing.
	//
	// The field is named by the enum rather than by a column name, so a caller
	// cannot reach a column this was not meant to touch.
	SetPreference(ctx context.Context, id uint, field Preference, value string) error

	// SetTOTP writes the second factor's secret and whether it is in force, and
	// nothing else.
	//
	// Both columns in one statement, because they are one fact: a secret with the
	// flag off is a pending enrolment, and the flag on without a secret is an
	// account nobody can sign in to. Two statements could be interleaved into
	// either of those.
	SetTOTP(ctx context.Context, id uint, secret string, enabled bool) error

	// SetAccess writes whether the account may be used - its DeactivatedAt,
	// LockedUntil and DeactivatedByDirectory, in one statement - and nothing else.
	// It is their only writer, so a change made from a row read before the account
	// was taken out of use cannot put it back into use. The account rather than
	// the two moments, which would be transposed without a word.
	SetAccess(ctx context.Context, user *model.User) error

	// SetOutOfOffice writes when the account is away and who covers for it, or
	// with nil that it is not away - its three columns in one statement - and
	// nothing else, for the reason SetAccess is the only writer of its own.
	SetOutOfOffice(ctx context.Context, id uint, period *model.OutOfOffice) error

	Delete(ctx context.Context, id uint) error
}

// Preference names a single-field setting SetPreference may write.
//
// A closed set rather than a column name, so nothing can be reached that was not
// intended - and so the compiler, not a string, decides what is valid.
type Preference uint8

const (
	// PreferenceTourSeen records that the introduction has been offered.
	PreferenceTourSeen Preference = iota

	// PreferenceLanguage is the language the interface is shown in.
	PreferenceLanguage

	// PreferenceTimezone is the zone a moment is written in for this person,
	// empty meaning they follow the instance.
	PreferenceTimezone

	// PreferenceTheme is light or dark, empty meaning the time of day decides.
	PreferenceTheme

	// PreferenceDashboard is the order of the tiles on this person's overview,
	// the tiles' names separated by commas, empty meaning the order the screen
	// ships with.
	PreferenceDashboard
)

// ExportedPart is one part of an account's export: what it is called and its rows,
// each as column and value.
type ExportedPart struct {
	Name string
	Rows []map[string]any
}

// AccountExporter reads everything held about an account, for handing it to the
// person it is about.
//
// An interface of its own rather than a method on UserRepository, because only a
// database can answer it honestly: what it hands over is what the tables hold, and
// a repository kept in memory for tests holds no tables.
type AccountExporter interface {
	ExportUser(ctx context.Context, userID uint) ([]ExportedPart, error)
}
