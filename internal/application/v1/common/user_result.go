package common

import (
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// UserResult result model. It deliberately carries no password material, so a
// hash cannot leak by being passed outwards.
type UserResult struct {
	ID     uint
	Name   string
	Email  string
	RoleID uint
	Role   string

	// Roles are the names of every role the account holds, its main one first.
	Roles []string

	IsSystem           bool
	MustChangePassword bool

	// IsExternal marks an account backed by the directory. The staff list is
	// where an administrator decides who to edit or remove, and a directory
	// account shown as local invites both - the password cannot be changed here
	// and a deletion is undone by the next synchronisation.
	IsExternal bool

	TOTPEnabled bool

	// HasPasskeys says the account holds a passkey, so the account list offers
	// to remove a lost phone's ways in only where there are some. False where
	// the list was made without asking.
	HasPasskeys bool

	// Language is the choice as stored, empty for an account that never made
	// one; EffectiveLanguage is what actually applies once the fallback has been
	// worked out. Both travel for the same reason the timezone does: a resolved
	// value alone cannot be told apart from a deliberate "English", and the
	// interface adopts the browser's language exactly once - on a first sign-in,
	// which is precisely the case that used to arrive here already flattened to
	// "en" and so never happened at all.
	Language          string
	EffectiveLanguage string

	Timezone string

	// Theme is the appearance this account reads in; empty follows the clock.
	Theme    string
	TourSeen bool

	// Dashboard is the order of this account's tiles on the overview; empty is
	// the order the screen ships with.
	Dashboard []string

	// Access is how the account stood when the result was built, and LockedUntil
	// when a lock ends; see model.User.AccessAt. DeactivatedByDirectory says a
	// run took it out of use because Active Directory switched it off.
	Access                 model.Access
	LockedUntil            *time.Time
	DeactivatedByDirectory bool

	// OutOfOffice is the account's absence as it is kept; whether it still stands
	// depends on the day it is read on, which the caller decides.
	OutOfOffice *model.OutOfOffice

	// Version is what the account form sends back; see Version.
	Version string
}

func NewUserResultFromModel(userModels ...*model.User) []*UserResult {
	if userModels == nil {
		return nil
	}

	userResult := make([]*UserResult, 0, len(userModels))
	now := time.Now()

	for _, userModel := range userModels {
		userResult = append(userResult, &UserResult{
			ID:                 userModel.ID,
			Name:               userModel.Name,
			Email:              userModel.Email,
			RoleID:             userModel.RoleID,
			Role:               userModel.RoleName,
			Roles:              RoleNamesOf(userModel),
			IsSystem:           userModel.IsSystem,
			MustChangePassword: userModel.MustChangePassword,
			IsExternal:         userModel.IsExternal,
			TOTPEnabled:        userModel.TOTPEnabled,
			Language:           userModel.Language,
			EffectiveLanguage:  userModel.EffectiveLanguage(),
			Timezone:           userModel.Timezone,
			Theme:              userModel.Theme,
			TourSeen:           userModel.TourSeen,
			Dashboard:          userModel.Dashboard,
			Access:             userModel.AccessAt(now),
			LockedUntil:        userModel.LockedUntil,

			DeactivatedByDirectory: userModel.DeactivatedByDirectory,
			OutOfOffice:            userModel.OutOfOffice,
			Version:                AccountVersion(userModel),
		})
	}

	return userResult
}

// RoleNamesOf are the names of every role the account holds, its main one
// first: its main role's alone where nothing read the others.
func RoleNamesOf(user *model.User) []string {
	if len(user.RoleNames) == 0 {
		if user.RoleName == "" {
			return []string{}
		}

		return []string{user.RoleName}
	}

	return append([]string{}, user.RoleNames...)
}
