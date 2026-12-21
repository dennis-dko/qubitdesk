package service

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// RoleService administers roles and their permissions.
type RoleService interface {
	ListRoles(ctx context.Context) ([]*model.Role, error)
	GetRole(ctx context.Context, id uint) (*model.Role, error)
	CreateRole(ctx context.Context, cmd command.CreateRoleCommand) (*model.Role, error)
	UpdateRole(ctx context.Context, cmd command.UpdateRoleCommand) (*model.Role, error)
	DeleteRole(ctx context.Context, id uint) error
}

// RoleApplicationService is the RoleService the application runs with. A role
// this application ships keeps its name, its rights and its description, and
// cannot be deleted.
type RoleApplicationService struct {
	roles    repository.RoleRepository
	contacts repository.ContactRepository

	// catalog is where the asset classes a role reaches one by one are looked
	// up; see WithCatalog.
	catalog repository.GeneralCatalogRepository

	// edits lets one change of a role through at a time, from the role as it
	// stands to the write, so two changes sent with the same version cannot both
	// pass the check before either has written.
	edits sync.Mutex
}

// NewRoleApplicationService works on the roles, and asks the contacts how many
// of the accounts holding a role they sign in to the portal with. That the
// built-in administrator keeps a role able to administer is enforced where an
// account is moved, not here.
func NewRoleApplicationService(
	roles repository.RoleRepository,
	contacts repository.ContactRepository,
) *RoleApplicationService {
	return &RoleApplicationService{roles: roles, contacts: contacts}
}

var _ RoleService = (*RoleApplicationService)(nil)

func (s *RoleApplicationService) ListRoles(ctx context.Context) ([]*model.Role, error) {
	return s.roles.GetAll(ctx)
}

func (s *RoleApplicationService) GetRole(ctx context.Context, id uint) (*model.Role, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.roles.GetByID(ctx, id)
}

func (s *RoleApplicationService) CreateRole(ctx context.Context, cmd command.CreateRoleCommand) (*model.Role, error) {
	name, description := cmd.Name, cmd.Description
	usage, permissions := cmd.UsageContext, cmd.Permissions

	clean, err := validateRole(name, permissions)
	if err != nil {
		return nil, err
	}

	if model.TooLong(description, model.MaxDescriptionLength) {
		return nil, apperror.InvalidFields("description")
	}

	if usage == "" {
		usage = model.UsageAgent
	}

	if !slices.Contains(model.UsageContexts(), usage) {
		return nil, apperror.InvalidFields("usageContext")
	}

	if !reachesSoFar(cmd.AllTeams) {
		return nil, apperror.InvalidFields("allTeams")
	}

	if !reachesSoFar(cmd.AllClasses) {
		return nil, apperror.InvalidFields("allClasses")
	}

	classes, err := s.classesReached(ctx, cmd.Classes)
	if err != nil {
		return nil, err
	}

	return s.roles.Save(ctx, &model.Role{
		Name:         strings.TrimSpace(name),
		Description:  strings.TrimSpace(description),
		UsageContext: usage,
		AllTeams:     cmd.AllTeams,
		AllClasses:   cmd.AllClasses,
		Classes:      classes,
		Permissions:  clean,
	})
}

func (s *RoleApplicationService) UpdateRole(ctx context.Context, cmd command.UpdateRoleCommand) (*model.Role, error) {
	id, version := cmd.ID, cmd.Version
	name, description := cmd.Name, cmd.Description
	usage, permissions := cmd.UsageContext, cmd.Permissions

	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	s.edits.Lock()
	defer s.edits.Unlock()

	role, err := s.roles.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := common.RequireUnchanged(version, common.RoleVersion(role)); err != nil {
		return nil, err
	}

	// A shipped role is not changed in any part: not renamed, not given or taken a
	// single permission, and not described differently.
	//
	// Narrowing was always refused - the application looks the role up by name, and
	// stripping it would leave the installation unadministrable. Widening was allowed
	// once, on the reasoning that whoever may manage roles can reach anything anyway.
	// That reasoning does not survive what the role holds: everything on the staff
	// side already, so a right added here could only be one that is not the staff's -
	// the customer portal, which means something only for an account linked to a
	// contact - handed quietly to the one account nobody chose.
	//
	// Every role this application ships with, not only the administrator's.
	//
	// It was the administrator's alone at first, on the reasoning that the other
	// two are ordinary roles whose rights an installation may want to adjust. What
	// that misses is that they are also the answer to questions asked elsewhere:
	// the role every new account is given, the one the directory synchronisation
	// assigns, and the pair the interface names in its own words. A shipped role
	// renamed or emptied breaks those quietly, and the installation is left with a
	// role called something else granting something else under a name the
	// interface still translates.
	//
	// A role that should grant something different is a new role. Making one is a
	// minute's work and it says what it is.
	if role.IsDefault() {
		if name != nil && *name != role.Name {
			return nil, apperror.Conflictf("the shipped role %q cannot be renamed", role.Name).
				WithCode("systemRoleUnrenamable", role.Name)
		}

		if permissions != nil && !sameRights(permissions, role.Permissions) {
			return nil, apperror.Conflictf(
				"the permissions of the shipped role %q cannot be changed", role.Name).
				WithCode("systemRoleRightsFixed", role.Name)
		}

		// And what it says about itself. This was the one part still open, on the
		// reasoning that a description is only words - but these three are the
		// words the interface translates, keyed on the name. An installation that
		// edits one gets a description in one language that the interface then
		// overrides in another, which reads as the change not having been saved.
		//
		// Nothing about a shipped role is editable now, which is also what its
		// screen offers: it is shown rather than opened for changes.
		if description != nil && strings.TrimSpace(*description) != role.Description {
			return nil, apperror.Conflictf(
				"the description of the shipped role %q cannot be changed", role.Name).
				WithCode("systemRoleDescriptionFixed", role.Name)
		}

		// Nor where it is used: the customer role is what makes a contact's
		// account a customer's, and the others are what make an account staff.
		if usage != nil && *usage != role.UsedBy() {
			return nil, apperror.Conflictf(
				"where the shipped role %q is used cannot be changed", role.Name).
				WithCode("systemRoleUsageFixed", role.Name)
		}

		// Nor how far it reaches into the teams, which is what it grants as much
		// as its rights are.
		if (cmd.AllTeams != nil && *cmd.AllTeams != role.AllTeams) ||
			(cmd.AllClasses != nil && *cmd.AllClasses != role.AllClasses) ||
			(cmd.Classes != nil && !sameClasses(cmd.Classes, role.Classes)) {
			return nil, apperror.Conflictf(
				"the permissions of the shipped role %q cannot be changed", role.Name).
				WithCode("systemRoleRightsFixed", role.Name)
		}
	}

	if cmd.AllClasses != nil {
		if !reachesSoFar(*cmd.AllClasses) {
			return nil, apperror.InvalidFields("allClasses")
		}

		role.AllClasses = *cmd.AllClasses
	}

	if cmd.Classes != nil {
		classes, err := s.classesReached(ctx, cmd.Classes)
		if err != nil {
			return nil, err
		}

		role.Classes = classes
	}

	if cmd.AllTeams != nil {
		if !reachesSoFar(*cmd.AllTeams) {
			return nil, apperror.InvalidFields("allTeams")
		}

		role.AllTeams = *cmd.AllTeams
	}

	if usage != nil {
		if !slices.Contains(model.UsageContexts(), *usage) {
			return nil, apperror.InvalidFields("usageContext")
		}

		role.UsageContext = *usage
	}

	if name != nil {
		role.Name = strings.TrimSpace(*name)
	}

	if description != nil {
		// As long as any other description may be, which the form has always said
		// and the API did not.
		if model.TooLong(*description, model.MaxDescriptionLength) {
			return nil, apperror.InvalidFields("description")
		}

		role.Description = strings.TrimSpace(*description)
	}

	if permissions != nil {
		clean, permErr := validateRole(role.Name, permissions)
		if permErr != nil {
			return nil, permErr
		}

		role.Permissions = clean

		// The other way into a contact's account holding the installation: not
		// moving the account to a role that administers, but ticking such a right
		// on the role it already holds.
		if role.Administers() {
			linked, countErr := s.contacts.CountLinkedWithRole(ctx, role.ID)
			if countErr != nil {
				return nil, countErr
			}

			if linked > 0 {
				return nil, apperror.Conflictf("%d account(s) holding %q sign in to the portal as contacts, and "+
					"a right over the installation is not handed to them", linked, role.Name).
					WithCode("roleHeldByPortalAccounts", role.Name, linked)
			}
		}
	}

	if role.Name == "" {
		return nil, apperror.InvalidFields("name")
	}

	return s.roles.Update(ctx, role)
}

func (s *RoleApplicationService) DeleteRole(ctx context.Context, id uint) error {
	if id == 0 {
		return apperror.InvalidFields("id")
	}

	role, err := s.roles.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if role.IsSystem {
		return apperror.Conflictf("the system role %q cannot be deleted", role.Name).
			WithCode("systemRoleUndeletable", role.Name)
	}

	// The other shipped roles go the same way, and for a plainer reason than the
	// admin role's: they are the answers to questions asked elsewhere - the role
	// an account is given when nobody says otherwise, the one the directory
	// synchronisation assigns by default, the one the portal hands a contact - and
	// deleting one leaves those without an answer. See IsDefault.
	if role.IsDefault() {
		return apperror.Conflictf("%q is one of the roles this application ships "+
			"with and cannot be deleted", role.Name).
			WithCode("defaultRoleUndeletable", role.Name)
	}

	inUse, err := s.roles.DeleteUnassigned(ctx, id)
	if err != nil {
		return err
	}

	if inUse > 0 {
		return apperror.Conflictf("role %q is still assigned to %d user(s)", role.Name, inUse).
			WithCode("roleStillAssigned", role.Name, inUse)
	}

	return nil
}

// validateRole checks the name and rejects permissions the application does
// not enforce, so the UI cannot store a right that grants nothing.
func validateRole(name string, permissions []string) ([]string, error) {
	// Empty and longer than the column are both refused here: roles.name is
	// VARCHAR(64), which SQLite ignores and the servers do not.
	if strings.TrimSpace(name) == "" || model.TooLong(name, model.MaxRoleNameLength) {
		return nil, apperror.InvalidFields("name")
	}

	var unknown []string

	clean := make([]string, 0, len(permissions))

	for _, permission := range permissions {
		permission = strings.TrimSpace(permission)
		if permission == "" {
			continue
		}

		if !model.IsPermission(permission) {
			unknown = append(unknown, permission)

			continue
		}

		if !slices.Contains(clean, permission) {
			clean = append(clean, permission)
		}
	}

	if len(unknown) > 0 {
		return nil, apperror.Invalidf("unknown permission(s): %s", strings.Join(unknown, ", ")).
			WithCode("unknownPermissions", strings.Join(unknown, ", "))
	}

	// A role that grants nothing is a role somebody will assign and then wonder about.
	// Whoever holds it can sign in, see an interface with almost nothing on it, and
	// reach no screen that matters - which looks like a broken installation rather than
	// like a decision. If the intention is to take somebody's access away, that is what
	// removing the account is for.
	if len(clean) == 0 {
		return nil, apperror.Invalidf("a role has to grant at least one permission").
			WithCode("roleGrantsNothing")
	}

	return clean, nil
}

// sameRights reports whether two permission sets hold exactly the same names,
// whatever order they arrive in.
//
// Order and duplicates are the client's business, not a difference: a screen that
// sends its checkboxes back in a different sequence is not asking for a change, and
// refusing it as one would make the Save button fail for no reason anybody could see.
func sameRights(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	return grantsAtLeast(a, b) && grantsAtLeast(b, a)
}

// grantsAtLeast reports whether every permission in required is present in
// granted.
func grantsAtLeast(granted, required []string) bool {
	for _, permission := range required {
		if !slices.Contains(granted, permission) {
			return false
		}
	}

	return true
}

// reachesSoFar reports whether a role may reach every team that far: not at
// all, reading, or working in them.
func reachesSoFar(level model.AccessLevel) bool {
	return level == "" || slices.Contains(model.AccessLevels(), level)
}

// WithCatalog lets roles reach asset classes one by one, each checked to be a
// class of the general catalog.
func (s *RoleApplicationService) WithCatalog(catalog repository.GeneralCatalogRepository) *RoleApplicationService {
	s.catalog = catalog

	return s
}

// classesReached checks the asset classes a role is to reach one by one: each a
// class of the catalog, once, read or maintained.
func (s *RoleApplicationService) classesReached(ctx context.Context, classes []model.ClassAccess) ([]model.ClassAccess, error) {
	seen := map[uint]bool{}

	for _, entry := range classes {
		if seen[entry.ClassID] || entry.Level == "" || !reachesSoFar(entry.Level) || s.catalog == nil {
			return nil, apperror.InvalidFields("classes")
		}

		seen[entry.ClassID] = true

		class, err := catalogEntry(ctx, s.catalog, entry.ClassID, model.CatalogCIClass)
		if err != nil {
			return nil, err
		}

		if class == nil {
			return nil, apperror.InvalidFields("classes")
		}
	}

	return slices.Clone(classes), nil
}

// sameClasses reports whether two lists reach the same classes as far, in
// whatever order.
func sameClasses(a, b []model.ClassAccess) bool {
	if len(a) != len(b) {
		return false
	}

	for _, entry := range a {
		if !slices.Contains(b, entry) {
			return false
		}
	}

	return true
}
