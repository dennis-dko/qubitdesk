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

	// UsageContext is where the role is used; see UsageContext.
	UsageContext UsageContext

	// AllTeams is how far the role reaches into every team - reading it or
	// working in it - beyond what each team's own access gives it; empty is not
	// at all. A role that reaches every team needs no team to name it, as the
	// help desk QubitDesk follows gives its ticket roles every queue.
	AllTeams AccessLevel

	// AllClasses is how far the role reaches into every asset class - reading
	// its items or maintaining them - beyond what Classes give it; empty is not
	// at all. An item is read with assets:read and its class reached, and
	// changed with assets:write and its class reached to be maintained.
	AllClasses AccessLevel

	// Classes are the asset classes the role reaches one by one.
	Classes []ClassAccess

	Permissions []string
}

// ClassAccess is how far a role reaches into one asset class: reading its
// items, or maintaining them.
type ClassAccess struct {
	ClassID uint
	Level   AccessLevel
}

// UsageContext is where a role is used: by the agents on the staff side, by
// customers in the portal, or by both - as the help desk QubitDesk follows tells
// its roles apart. A role the agents use is what makes an account one of the
// staff, whatever the role is called.
type UsageContext string

const (
	// UsageAgent is a role the agents use, and what a role is used by when
	// nothing says otherwise.
	UsageAgent UsageContext = "agent"
	// UsageCustomer is a role customers use in the portal.
	UsageCustomer UsageContext = "customer"
	// UsageBoth is a role used on both sides.
	UsageBoth UsageContext = "both"
)

// UsageContexts are the contexts a role can be used in.
func UsageContexts() []UsageContext {
	return []UsageContext{UsageAgent, UsageCustomer, UsageBoth}
}

// UsedBy is the context the role is used in, the agents' where none was said.
func (r *Role) UsedBy() UsageContext {
	if r.UsageContext == "" {
		return UsageAgent
	}

	return r.UsageContext
}

// ForAgents reports whether the agents use the role on the staff side.
func (r *Role) ForAgents() bool {
	return r.UsedBy() != UsageCustomer
}

// ForCustomers reports whether customers use the role in the portal.
func (r *Role) ForCustomers() bool {
	return r.UsageContext == UsageCustomer || r.UsageContext == UsageBoth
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
// This one is about the answers the shipped roles are to questions asked
// elsewhere: the agent role is what an account is given when nobody says
// otherwise and what the directory synchronisation assigns by default, the
// customer role is what the portal hands a contact, and the interface names all
// three in its own words. So none of them is deleted, renamed, or given other
// rights or another description; a role that should grant something else is a
// new role.
func (r *Role) IsDefault() bool {
	for _, shipped := range DefaultRoles() {
		if shipped.Name == r.Name {
			return true
		}
	}

	return false
}
