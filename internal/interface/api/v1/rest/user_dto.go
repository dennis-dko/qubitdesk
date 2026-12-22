package rest

import (
	"context"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// UserResponse is the wire representation of a user. It carries no password
// material of any kind.
type UserResponse struct {
	ID     uint   `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	RoleID uint   `json:"roleId"`
	Role   string `json:"role"`

	// Roles are the names of every role the account holds, Role first.
	Roles []string `json:"roles"`

	IsSystem           bool `json:"isSystem"`
	MustChangePassword bool `json:"mustChangePassword"`

	TOTPEnabled bool `json:"totpEnabled"`

	// HasPasskeys says the account holds a passkey. Sent in the account list,
	// where an administrator removes a lost phone's ways in; false in answers
	// that do not ask.
	HasPasskeys bool `json:"hasPasskeys"`

	// Language is this user's own choice; empty means they have never made one.
	// The emptiness is the whole point: the interface adopts the browser's
	// language on a first sign-in, and it can only know it is a first sign-in
	// from a language that is not there. This used to be sent resolved, so every
	// account looked like it had chosen English and the browser was never asked.
	Language string `json:"language"`

	// EffectiveLanguage is what to render in once the fallback has been worked
	// out, so nothing that only wants "which language" has to repeat the rule.
	EffectiveLanguage string `json:"effectiveLanguage"`

	IsExternal bool `json:"isExternal"`

	// Timezone is this user's own choice; empty means they follow the
	// instance-wide setting. The UI needs the difference so its picker can show
	// "follow the instance" rather than pretending the inherited zone was
	// chosen deliberately.
	Timezone string `json:"timezone"`

	// Theme is the appearance this account reads in - light, dark, or empty for
	// following the time of day. On the account rather than on the device: a
	// device is shared and an account is not.
	Theme string `json:"theme"`

	// TourSeen tells the interface whether to offer the guided tour. It is on
	// the user rather than in the browser, so someone who has been introduced
	// to the application is not introduced again on their next device.
	TourSeen bool `json:"tourSeen"`

	// Dashboard is the order of this account's tiles on the welcome screen, by
	// the tiles' names; empty is the order the screen ships with. Always a list,
	// never null, so the screen reads one shape.
	Dashboard []string `json:"dashboard"`

	// EffectiveTimezone is what actually applies once the fallback has been
	// worked out. Every date the client computes - which day "today" is, how a
	// deadline is written - has to use this, not the browser's own zone.
	EffectiveTimezone string `json:"effectiveTimezone"`

	// InstanceTimezone is the zone this account would follow if it chose none.
	//
	// Not the same question as EffectiveTimezone, and the difference is the
	// whole reason this exists: once somebody has picked a zone of their own,
	// what applies to them is that zone, and the instance's is no longer
	// derivable from anything the client holds. The picker names it in its
	// "follow the instance setting" line - which was showing the effective one,
	// so after choosing Africa/Abidjan the option to stop choosing read "follow
	// the instance setting (Africa/Abidjan)". It offered to change nothing.
	InstanceTimezone string `json:"instanceTimezone"`

	// Access is whether the account may be used - active, deactivated, or locked
	// - as it stands when the answer is written, so a lock whose day is over
	// reads active without anybody having lifted it.
	Access string `json:"access"`

	// LockedUntil is the last day of a lock, read where the account keeps its
	// days; null unless the account is locked.
	LockedUntil *Date `json:"lockedUntil"`

	// DeactivatedByDirectory says the account is out of use because Active
	// Directory switched it off, and comes back when the directory switches it
	// on again - where one an administrator deactivated waits for them.
	DeactivatedByDirectory bool `json:"deactivatedByDirectory"`

	// OutOfOffice is when the account is away and who covers for it, while that
	// has not ended where the account keeps its days; null otherwise.
	OutOfOffice *OutOfOfficeResponse `json:"outOfOffice"`

	// Version is what the account form sends back to be refused, as
	// changedMeanwhile, if the name or the address has changed since.
	Version string `json:"version"`
}

// lockedUntilOf is the last day of a lock ending at end, read in location, and
// nothing for an account that is not locked.
func lockedUntilOf(access model.Access, end *time.Time, location *time.Location) *Date {
	if access != model.AccessLocked || end == nil {
		return nil
	}

	day := model.LastLockedDay(*end, location)

	return optionalDate(&day)
}

// optionalDate is a day that may be absent, as the wire carries one: null rather
// than the zero date.
func optionalDate(day *time.Time) *Date {
	if day == nil {
		return nil
	}

	return &Date{Time: *day}
}

// CreateUserRequest is the payload for creating a user.
type CreateUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`

	// Roles are every role the account holds, by name, its main one first; left
	// out, it holds Role alone. Role, where both are sent, is one of them and
	// becomes the main one.
	Roles []string `json:"roles"`

	// Password may be omitted; the account then starts with the initial
	// password and has to change it before it can be used.
	Password string `json:"password"`
}

// UpdateUserRequest is the payload for a partial update: an omitted field is
// left unchanged, which is why every field is a pointer.
type UpdateUserRequest struct {
	Name  *string `json:"name"`
	Email *string `json:"email"`
	Role  *string `json:"role"`

	// Roles are every role the account is to hold, by name, its main one first;
	// left out they stay as they are, and an empty list is refused.
	Roles []string `json:"roles"`

	// Version, as the account was read, makes the change of its name and address
	// conditional: refused as changedMeanwhile if either has changed since. Left
	// out, the change is made whatever the account says now.
	Version string `json:"version"`
}

// AssignRoleRequest gives a user its roles: Roles, the first its main one, or
// Role alone where Roles is left out.
type AssignRoleRequest struct {
	Role  string   `json:"role"`
	Roles []string `json:"roles"`
}

// SetPasswordRequest is an administrator giving an account a password it can
// get back in with. There is no current password to quote: the point of it is
// that nobody has one.
type SetPasswordRequest struct {
	Password string `json:"password"`
}

// SetAccessRequest decides whether an account may be used: active, deactivated,
// or locked to the end of Until, the lock's last day.
type SetAccessRequest struct {
	Access string `json:"access"`
	Until  *Date  `json:"until"`
}

// ChangePasswordRequest changes the caller's own password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// MeResponse tells the UI who is signed in and what it may show.
type MeResponse struct {
	User        UserResponse `json:"user"`
	Permissions []string     `json:"permissions"`

	// AuthEnabled is false when the instance runs without authentication, so
	// the UI can explain why no sign-in is shown.
	AuthEnabled bool `json:"authEnabled"`

	// PermissionsRevision changes exactly when what this account may do changes.
	// Every response carries the current one in a header; this is the baseline to
	// compare it against. See PermissionRevision.
	PermissionsRevision string `json:"permissionsRevision"`

	// PictureVersion is when the account's picture last changed, in milliseconds,
	// and zero while it has none - the bar draws the initials then. The picture
	// itself is GET /me/picture, asked for when this moves rather than carried on
	// every answer to /me.
	PictureVersion int64 `json:"pictureVersion"`

	// SendsMail says an outgoing server is set up, so that an answer by mail is
	// offered where it can go out and nowhere else - the server refuses one
	// while none is, and a channel offered to be refused teaches somebody the
	// screen is broken.
	SendsMail bool `json:"sendsMail"`
}

func newUserResponse(r *common.UserResult, instanceTimezone string) UserResponse {
	return UserResponse{
		ID:                 r.ID,
		Name:               r.Name,
		Email:              r.Email,
		RoleID:             r.RoleID,
		Role:               r.Role,
		Roles:              append([]string{}, r.Roles...),
		IsSystem:           r.IsSystem,
		MustChangePassword: r.MustChangePassword,
		IsExternal:         r.IsExternal,
		TOTPEnabled:        r.TOTPEnabled,
		HasPasskeys:        r.HasPasskeys,
		Language:           r.Language,
		EffectiveLanguage:  r.EffectiveLanguage,
		Timezone:           r.Timezone,
		Theme:              r.Theme,
		TourSeen:           r.TourSeen,
		Dashboard:          append([]string{}, r.Dashboard...),
		EffectiveTimezone:  model.EffectiveTimezoneName(r.Timezone, instanceTimezone),
		InstanceTimezone:   model.EffectiveTimezoneName("", instanceTimezone),
		Access:             string(r.Access),
		LockedUntil: lockedUntilOf(r.Access, r.LockedUntil,
			model.EffectiveTimezone(r.Timezone, instanceTimezone)),
		DeactivatedByDirectory: r.DeactivatedByDirectory,
		OutOfOffice:            outOfOfficeOf(r.OutOfOffice, r.Timezone, instanceTimezone, time.Now()),
		Version:                r.Version,
	}
}

// InstanceTimezoneFunc reports the instance-wide zone.
//
// A function rather than the settings service itself, so the handlers that only
// need this one value do not gain the ability to rewrite every setting. It
// returns a plain string because a failure here has an obvious right answer -
// the default - and must never fail the request it is decorating.
type InstanceTimezoneFunc func(ctx context.Context) string

// resolve is nil-safe, so a handler built without one still answers sensibly.
func (f InstanceTimezoneFunc) resolve(ctx context.Context) string {
	if f == nil {
		return model.DefaultTimezone
	}

	return f(ctx)
}

// newUserResponseFromModel converts a domain user, for the handlers that call
// a domain service directly.
func newUserResponseFromModel(u *model.User, instanceTimezone string) UserResponse {
	access := u.AccessAt(time.Now())

	return UserResponse{
		ID:                 u.ID,
		Name:               u.Name,
		Email:              u.Email,
		RoleID:             u.RoleID,
		Role:               u.RoleName,
		Roles:              common.RoleNamesOf(u),
		IsSystem:           u.IsSystem,
		MustChangePassword: u.MustChangePassword,
		TOTPEnabled:        u.TOTPEnabled,
		Language:           u.Language,
		EffectiveLanguage:  u.EffectiveLanguage(),
		IsExternal:         u.IsExternal,
		Timezone:           u.Timezone,
		Theme:              u.Theme,
		TourSeen:           u.TourSeen,
		Dashboard:          append([]string{}, u.Dashboard...),
		EffectiveTimezone:  model.EffectiveTimezoneName(u.Timezone, instanceTimezone),
		InstanceTimezone:   model.EffectiveTimezoneName("", instanceTimezone),
		Access:             string(access),
		LockedUntil:        lockedUntilOf(access, u.LockedUntil, u.TimezoneOf(instanceTimezone)),

		DeactivatedByDirectory: u.DeactivatedByDirectory,
		OutOfOffice:            outOfOfficeOf(u.OutOfOffice, u.Timezone, instanceTimezone, time.Now()),
		Version:                common.AccountVersion(u),
	}
}

func newUserResponses(results []*common.UserResult, instanceTimezone string) []UserResponse {
	out := make([]UserResponse, 0, len(results))
	for _, r := range results {
		out = append(out, newUserResponse(r, instanceTimezone))
	}

	return out
}

// RoleResponse is the wire representation of a role.
type RoleResponse struct {
	ID          uint     `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"isSystem"`
	Permissions []string `json:"permissions"`

	// UsageContext is where the role is used: agent, customer or both.
	UsageContext string `json:"usageContext"`

	// AllTeams is how far the role reaches into every team: read, write, or
	// empty for not at all.
	AllTeams string `json:"allTeams"`

	// AllClasses is how far the role reaches into every asset class, and
	// Classes the classes it reaches one by one.
	AllClasses string                `json:"allClasses"`
	Classes    []ClassAccessResponse `json:"classes"`

	// IsDefault marks one of the shipped roles nothing changes or deletes
	// (model.FixedRoles). Sent so the interface does not offer a change or a
	// delete the server will refuse.
	IsDefault bool `json:"isDefault"`

	// GivenByDefault marks a role an account is given where nobody chooses
	// others (model.NewAccountRoles), which the account form ticks for a new one.
	GivenByDefault bool `json:"givenByDefault"`

	// DescriptionShipped says the role still carries the description it shipped
	// with, which the interface shows in the reader's language. Nineteen of the
	// shipped roles are the installation's to change, and a description somebody
	// rewrote is shown as written: translated by the role's name, it was replaced
	// on screen by the words it had replaced.
	DescriptionShipped bool `json:"descriptionShipped"`

	// Version is what the role form sends back; see RoleRequest.Version.
	Version string `json:"version"`
}

// RoleRequest creates or updates a role.
type RoleRequest struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Permissions []string `json:"permissions"`

	// UsageContext is where the role is used: agent, customer or both. Left out,
	// a new role is the agents' and a role corrected keeps its own.
	UsageContext *model.UsageContext `json:"usageContext"`

	// AllTeams is how far the role reaches into every team: read, write, or
	// empty for not at all. Left out, a new role reaches none and a role
	// corrected keeps its own reach.
	AllTeams *model.AccessLevel `json:"allTeams"`

	// AllClasses is how far the role reaches into every asset class, and Classes
	// the classes it reaches one by one; left out, as AllTeams.
	AllClasses *model.AccessLevel   `json:"allClasses"`
	Classes    []ClassAccessRequest `json:"classes"`

	// Version, as the role was read, makes a change conditional: refused as
	// changedMeanwhile if the role has changed since. Left out, the change is made
	// whatever the role says now.
	Version string `json:"version"`
}

func newRoleResponse(r *model.Role) RoleResponse {
	permissions := r.Permissions
	if permissions == nil {
		permissions = []string{}
	}

	shipped, isShipped := model.ShippedDescription(r.Name)

	return RoleResponse{
		ID:                 r.ID,
		Name:               r.Name,
		Description:        r.Description,
		IsSystem:           r.IsSystem,
		IsDefault:          r.IsFixed(),
		GivenByDefault:     slices.Contains(model.NewAccountRoles(), r.Name),
		DescriptionShipped: isShipped && r.Description == shipped,
		Permissions:        permissions,
		UsageContext:       string(r.UsedBy()),
		AllTeams:           string(r.AllTeams),
		AllClasses:         string(r.AllClasses),
		Classes:            classAccessResponses(r.Classes),
		Version:            common.RoleVersion(r),
	}
}

// ClassAccessResponse is how far a role reaches into one asset class.
type ClassAccessResponse struct {
	ClassID uint   `json:"classId"`
	Level   string `json:"level"`
}

// ClassAccessRequest is how far a role is to reach into one asset class.
type ClassAccessRequest struct {
	ClassID uint              `json:"classId"`
	Level   model.AccessLevel `json:"level"`
}

func classAccessResponses(classes []model.ClassAccess) []ClassAccessResponse {
	out := make([]ClassAccessResponse, 0, len(classes))
	for _, entry := range classes {
		out = append(out, ClassAccessResponse{ClassID: entry.ClassID, Level: string(entry.Level)})
	}

	return out
}

// classAccessOf is what a request says of the classes, nil where it says nothing.
func classAccessOf(classes []ClassAccessRequest) []model.ClassAccess {
	if classes == nil {
		return nil
	}

	out := make([]model.ClassAccess, 0, len(classes))
	for _, entry := range classes {
		out = append(out, model.ClassAccess{ClassID: entry.ClassID, Level: entry.Level})
	}

	return out
}
