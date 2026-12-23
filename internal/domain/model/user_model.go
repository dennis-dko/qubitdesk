package model

import (
	"slices"
	"strings"
	"time"
)

// User is an account: somebody on the staff side who works on tickets or
// administers the installation, or a customer who reaches the portal. Which of
// them it is follows from its role and from nothing stored here.
type User struct {
	ID    uint
	Name  string
	Email string

	// RoleID is the account's main role: the one its badge names and whose
	// dashboard it starts with. RoleName is filled in when reading for display
	// and is never written back.
	RoleID   uint
	RoleName string

	// RoleIDs are every role the account holds, the main one first: what each
	// grants adds up, and so does how far each reaches into a team, as the help
	// desk QubitDesk follows hands out its roles. Empty means the main role
	// alone - see Roles.
	RoleIDs []uint

	// RoleNames are the names of RoleIDs, in their order, as they were read.
	RoleNames []string

	// PasswordHash is a bcrypt hash. It is never included in an API response.
	PasswordHash string

	// MustChangePassword marks a still-unchanged initial password.
	MustChangePassword bool

	// IsSystem marks the built-in administrator, which cannot be deleted or
	// locked out of its role.
	IsSystem bool

	// TOTPSecret is set while enrolling; TOTPEnabled only becomes true once
	// the user has proven they can generate a code, so a half-finished setup
	// never locks anyone out.
	TOTPSecret  string
	TOTPEnabled bool

	// Language is the interface language; empty means the default.
	Language string

	// Theme is light or dark, or empty for following the time of day.
	//
	// On the account rather than on the device, which is where it used to be.
	// A device is shared and an account is not: the next person to sit down at a
	// machine got the last one's dark mode, on a screen with nothing else of
	// theirs on it. Empty is the honest default for somebody who has never
	// chosen, and is what a signed-out screen always uses.
	Theme string

	// TourSeen records that this person has been shown the guided tour. Per
	// user rather than per device: it answers "has this person been introduced
	// to the application", which does not become false again on a new laptop.
	TourSeen bool

	// Dashboard is the order this person's tiles stand in on the welcome screen,
	// by the tiles' names; empty is the order the screen ships with. On the
	// account for the reason Theme is: the phone should show the order chosen at
	// the desk.
	Dashboard []string

	// Timezone is an IANA name such as "Europe/Berlin". Empty means "use the
	// instance setting", which is the common case: only someone working from
	// another country needs their own.
	//
	// It decides how a moment is written for this person - when a ticket arrived,
	// when a deadline falls - and never which moment it is.
	Timezone string

	// IsExternal marks an account whose password lives in LDAP, so the local
	// password fields are not used for it.
	IsExternal bool

	// ExternalID is the directory-side identifier that never changes. It is
	// what the synchronisation matches on: matching by mail address would read
	// a renamed mailbox as a departure and remove the person's account.
	ExternalID string

	// DeactivatedAt is when an administrator took the account out of use, nil
	// for an account in use, and LockedUntil when that ends by itself, nil for
	// until somebody activates it again - see AccessAt. Written only by
	// UserRepository.SetAccess, so that no other change to the account can put
	// somebody back in by writing the row it read before they were taken out.
	DeactivatedAt *time.Time
	LockedUntil   *time.Time

	// DeactivatedByDirectory marks an account a synchronisation took out of use
	// because Active Directory switched it off, which the directory may put back
	// by switching it on again. Taken out of use by an administrator, it stays
	// out until an administrator puts it back. Written with the two above.
	DeactivatedByDirectory bool

	// OutOfOffice is when the account is away and who covers for it, nil where
	// it has said nothing; see OutOfOfficeAt for what an ended one means. Written
	// only by UserRepository.SetOutOfOffice, for the reason DeactivatedAt is.
	OutOfOffice *OutOfOffice

	// ReadUntil is the moment before which everything written in tickets counts
	// as read by this account: the one it was made at, unless said otherwise, so
	// that somebody new does not find years of tickets unread.
	ReadUntil time.Time
}

// Supported interface languages.
const (
	LanguageEnglish = "en"
	LanguageGerman  = "de"

	// DefaultLanguage is what an account without a stored choice gets, and what
	// an unrecognised choice falls back to. English, because that is the
	// language the interface itself is written in: every other language is a
	// translation layered over it, so a gap in one still reads.
	DefaultLanguage = LanguageEnglish
)

// The appearances an account may choose. Empty is the third and is not listed:
// it is the absence of a choice rather than one of them.
const (
	ThemeLight = "light"
	ThemeDark  = "dark"
)

// IsSupportedTheme reports whether this is an appearance the interface can show.
//
// Empty passes, because clearing the choice is how somebody goes back to
// following the time of day - the same shape as an empty timezone meaning
// "follow the instance".
func IsSupportedTheme(theme string) bool {
	return theme == "" || theme == ThemeLight || theme == ThemeDark
}

// DashboardOf reads an arrangement as it is kept - the tiles' names separated by
// commas - and nothing for an empty column, which is the order the screen ships
// with.
func DashboardOf(kept string) []string {
	if kept == "" {
		return nil
	}

	return strings.Split(kept, ",")
}

// MaxDashboardTiles is how many tiles an arrangement may name: every tile the
// screen has and room for the ones a later release adds, and a bound on what a
// request can make the column hold.
const MaxDashboardTiles = 24

// IsValidDashboard reports whether order can be kept as an arrangement of tiles:
// names of lower-case letters, none twice, no more than MaxDashboardTiles, and
// fitting the column of 255 characters they are kept in, separated by commas.
//
// A name with a "-" before it is a tile its owner put away. It stays in the
// arrangement in its place, so it comes back where it stood, and it is still the
// one tile: named twice, once put away and once not, is refused like any name
// twice.
//
// Which names exist is the screen's to know, because it keeps the tiles: a name
// it no longer has is passed over there rather than refused here, which is what
// lets an arrangement outlive a release that takes a tile away or adds one.
func IsValidDashboard(order []string) bool {
	if len(order) > MaxDashboardTiles || len(strings.Join(order, ",")) > 255 {
		return false
	}

	seen := map[string]bool{}

	for _, entry := range order {
		name := strings.TrimPrefix(entry, "-")

		if name == "" || seen[name] || strings.IndexFunc(name, func(r rune) bool { return r < 'a' || r > 'z' }) >= 0 {
			return false
		}

		seen[name] = true
	}

	return true
}

// SupportedLanguages lists the languages the interface ships translations for,
// the fallback first.
func SupportedLanguages() []string {
	return []string{LanguageEnglish, LanguageGerman}
}

// IsSupportedLanguage reports whether the interface has translations for it.
func IsSupportedLanguage(language string) bool {
	return slices.Contains(SupportedLanguages(), language)
}

// EffectiveLanguage returns the user's language, falling back to the default.
func (u *User) EffectiveLanguage() string {
	if !IsSupportedLanguage(u.Language) {
		return DefaultLanguage
	}

	return u.Language
}

// Roles are the roles the account holds, its main role first. An account
// written before it could hold several holds its main role alone.
func (u *User) Roles() []uint {
	if len(u.RoleIDs) == 0 {
		return []uint{u.RoleID}
	}

	return u.RoleIDs
}

// HoldOnly makes the role the account's one role, and so its main one.
func (u *User) HoldOnly(roleID uint) {
	u.HoldRoles([]uint{roleID})
}

// HoldRoles makes these the account's roles, the first its main one.
func (u *User) HoldRoles(roleIDs []uint) {
	u.RoleID, u.RoleIDs, u.RoleNames = roleIDs[0], append([]uint(nil), roleIDs...), nil
}

// RolesInOrder reports whether the main role leads the roles the account holds,
// which a writer asks before it keeps them: an account is read holding its
// roles, and a change that moved RoleID and kept RoleIDs as it read them would
// keep the old role, and every right it grants.
func (u *User) RolesInOrder() bool {
	return u.Roles()[0] == u.RoleID
}

// HoldsAnyOf reports whether the account holds one of the roles the set marks.
func (u *User) HoldsAnyOf(roles map[uint]bool) bool {
	for _, id := range u.Roles() {
		if roles[id] {
			return true
		}
	}

	return false
}
