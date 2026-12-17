package model

import "slices"

// Role is a named set of permissions.
type Role struct {
	ID          uint
	Name        string
	Description string

	// IsSystem marks a role the application depends on. System roles cannot
	// be deleted or renamed, and their permissions cannot be reduced.
	IsSystem bool

	Permissions []string
}

// Has reports whether the role grants the permission.
func (r *Role) Has(permission string) bool {
	return slices.Contains(r.Permissions, permission)
}

// Administers reports whether the role holds any of the administration's rights
// - over the accounts, the roles or the installation - rather than over the work
// done in it: any of SystemAdminPermissions. Such a role is never the one every
// account from the directory starts with, a local account holding it is never
// taken over by a directory entry naming its address, and an account a contact
// signs in to the portal with is never given it.
//
// Three of the six are the installation itself, a step or two apart:
// settings:manage is it, roles:write can tick it on a role, and users:write can
// hand that role - or the admin role itself - to any account, its holder's own
// included. Guarding one without the others leaves the door beside the one that
// was locked, and users:write was that door until 2026-11-13. The other three -
// reading every account, reading the roles, deleting an account - were asked of
// none of these until the maintainer decided on 2026-12-03, for the time
// recording this was cloned from and so for its framework here, that every way
// in asks the same six: they are not the work either, and nobody chose to hand
// them to whoever can write an entry to the directory.
func (r *Role) Administers() bool {
	return slices.ContainsFunc(SystemAdminPermissions(), r.Has)
}

// IsDefault reports whether this is one of the roles a fresh installation is
// seeded with.
//
// A separate question from IsSystem, and the two are separate on purpose.
//
// IsSystem is about the installation being able to administer itself: the admin
// role cannot be deleted, renamed, or stripped of a right, because an
// installation that loses it loses the way back into its own settings.
//
// This one is about not throwing away furniture. The other shipped roles - the
// ordinary one, and the one that spans both jobs - are ordinary roles: what they
// grant is an installation's business and can be edited. What should not happen
// is one of them being deleted, because they are what every account is assigned
// on arrival and what the directory synchronisation assigns by default. Recreating
// one by hand means getting a list of permissions exactly right from memory.
//
// So: the defaults cannot be deleted, and only the admin role is otherwise fixed.
func (r *Role) IsDefault() bool {
	for _, shipped := range DefaultRoles() {
		if shipped.Name == r.Name {
			return true
		}
	}

	return false
}
