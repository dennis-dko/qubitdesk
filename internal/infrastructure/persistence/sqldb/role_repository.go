package sqldb

import (
	"context"
	"strconv"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// RoleRepository stores roles and their permissions in a SQL database.
type RoleRepository struct {
	base

	// handingOut is what Hold and DeleteUnassigned share. In the process rather
	// than in the database, as the other locks keeping two requests apart are:
	// one process serves an installation, and main makes one of these for it.
	handingOut sync.RWMutex
}

// NewRoleRepository creates a role repository for the given dialect.
func NewRoleRepository(db DB, dialect string) *RoleRepository {
	return &RoleRepository{base: base{db: db, dialect: dialect}}
}

var _ repository.RoleRepository = (*RoleRepository)(nil)

// Save stores a new role together with the permissions it grants.
//
// Both in one transaction, because to whoever filled in the form they are one
// thing. The row used to be committed on its own and the grants attempted
// afterwards in a transaction of their own, so a permission phase that failed -
// the same right listed twice is enough, the pair is the primary key - left a
// role behind that granted nothing and that nobody had asked for. That is the
// state replacePermissions' comment says a transaction is there to prevent,
// reached one level up.
//
// The read back happens after the commit, not inside it: GetByID runs on the
// repository's own datasource, which means a second connection, and asking for
// one while this transaction still holds the write lock is a wait that only the
// transaction doing the waiting could end.
func (r *RoleRepository) Save(ctx context.Context, role *model.Role) (*model.Role, error) {
	var id uint

	err := r.withTx(ctx, func(tx base) error {
		newID, err := tx.insert(ctx,
			"INSERT INTO roles (name, description, is_system, usage_context, all_teams, all_classes) "+
				"VALUES (?, ?, ?, ?, ?, ?)",
			role.Name, role.Description, role.IsSystem, string(role.UsedBy()), string(role.AllTeams),
			string(role.AllClasses))
		if err != nil {
			return translateRoleErr(err, role.Name)
		}

		id = newID

		if err := replacePermissions(ctx, tx, newID, role.Permissions); err != nil {
			return err
		}

		return replaceClasses(ctx, tx, newID, role.Classes)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

func (r *RoleRepository) GetByID(ctx context.Context, id uint) (*model.Role, error) {
	return r.getBy(ctx, "id = ?", id, strconv.FormatUint(uint64(id), 10))
}

func (r *RoleRepository) GetByName(ctx context.Context, name string) (*model.Role, error) {
	return r.getBy(ctx, "name = ?", name, name)
}

func (r *RoleRepository) getBy(ctx context.Context, where string, arg any, label string) (*model.Role, error) {
	row := r.db.QueryRowContext(ctx,
		r.rebind("SELECT id, name, description, is_system, usage_context, all_teams, all_classes FROM roles WHERE "+
			where), arg)

	var role model.Role

	err := row.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.UsageContext, &role.AllTeams,
		&role.AllClasses)
	if problem := problemReading(err, "role", label); problem != nil {
		return nil, problem
	}

	role.Permissions, err = r.permissionsOf(ctx, role.ID)
	if err != nil {
		return nil, err
	}

	role.Classes, err = r.classesOf(ctx, role.ID)
	if err != nil {
		return nil, err
	}

	return &role, nil
}

func (r *RoleRepository) GetAll(ctx context.Context) ([]*model.Role, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, name, description, is_system, usage_context, all_teams, all_classes FROM roles ORDER BY id")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	roles := make([]*model.Role, 0)

	for rows.Next() {
		var role model.Role
		if scanErr := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsSystem, &role.UsageContext,
			&role.AllTeams, &role.AllClasses); scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		roles = append(roles, &role)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	// Permissions are loaded after the rows are closed: holding a second query
	// open on the same connection while iterating the first is not portable.
	for _, role := range roles {
		role.Permissions, err = r.permissionsOf(ctx, role.ID)
		if err != nil {
			return nil, err
		}

		role.Classes, err = r.classesOf(ctx, role.ID)
		if err != nil {
			return nil, err
		}
	}

	return roles, nil
}

// Update rewrites a role and the set of permissions it grants.
//
// Same transaction, same reason as Save, with more to lose: here the failing
// half is a role that already had grants and users on it. The rename would stand
// while the permissions behind it were half replaced or gone.
func (r *RoleRepository) Update(ctx context.Context, role *model.Role) (*model.Role, error) {
	err := r.withTx(ctx, func(tx base) error {
		found, updateErr := tx.update(ctx, "roles",
			"UPDATE roles SET name = ?, description = ?, usage_context = ?, all_teams = ?, all_classes = ? WHERE id = ?",
			role.ID,
			role.Name, role.Description, string(role.UsedBy()), string(role.AllTeams), string(role.AllClasses), role.ID)
		if updateErr != nil {
			return translateRoleErr(updateErr, role.Name)
		}

		if !found {
			return apperror.NotFound("role", strconv.FormatUint(uint64(role.ID), 10))
		}

		if err := replacePermissions(ctx, tx, role.ID, role.Permissions); err != nil {
			return err
		}

		return replaceClasses(ctx, tx, role.ID, role.Classes)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, role.ID)
}

func (r *RoleRepository) Hold() (release func()) {
	r.handingOut.RLock()

	return sync.OnceFunc(r.handingOut.RUnlock)
}

// DeleteUnassigned removes a role nobody holds, and its permissions.
//
// One transaction for the deletion, because it is two tables. The order matters
// and so does the atomicity: permissions gone with the role still there is a
// role that grants nothing while everyone assigned to it keeps pointing at it.
func (r *RoleRepository) DeleteUnassigned(ctx context.Context, id uint) (assigned int, err error) {
	r.handingOut.Lock()
	defer r.handingOut.Unlock()

	err = r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(DISTINCT user_id) FROM user_roles WHERE role_id = ?"), id).Scan(&assigned)
	if err != nil {
		return 0, apperror.Internal(err)
	}

	if assigned > 0 {
		return assigned, nil
	}

	return 0, r.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "DELETE FROM role_classes WHERE role_id = ?", id); err != nil {
			return err
		}

		if _, err := tx.exec(ctx, "DELETE FROM role_permissions WHERE role_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if _, err := tx.exec(ctx, "DELETE FROM role_dashboard_widgets WHERE role_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		affected, err := tx.exec(ctx, "DELETE FROM roles WHERE id = ?", id)
		if err != nil {
			return apperror.Internal(err)
		}

		if affected == 0 {
			return apperror.NotFound("role", strconv.FormatUint(uint64(id), 10))
		}

		return nil
	})
}

func (r *RoleRepository) permissionsOf(ctx context.Context, roleID uint) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		r.rebind("SELECT permission FROM role_permissions WHERE role_id = ? ORDER BY permission"), roleID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	permissions := make([]string, 0)

	for rows.Next() {
		var permission string
		if scanErr := rows.Scan(&permission); scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		permissions = append(permissions, permission)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return permissions, nil
}

// replacePermissions makes the stored grants match the given set exactly.
//
// The most dangerous few lines in this package, and the reason withTx exists: it
// deletes every permission the role has and then inserts the new set. A
// connection lost in between leaves the role holding fewer permissions than
// anybody asked for, or none - and every user on that role loses the access those
// permissions granted, immediately, with the only trace being an error the
// administrator saw once.
//
// It runs on the transaction it is handed instead of opening one, so that the
// role row and its grants share a single transaction with its callers. Opening
// one here would not nest: it would begin a second transaction on the
// repository's own datasource, and that means a second connection asking to
// write rows the first connection has already locked. On SQLite the two then
// wait for each other, and the one that could release the lock is the one
// blocked. Handing the transaction down is what keeps it one.
func replacePermissions(ctx context.Context, tx base, roleID uint, permissions []string) error {
	if _, err := tx.exec(ctx, "DELETE FROM role_permissions WHERE role_id = ?", roleID); err != nil {
		return apperror.Internal(err)
	}

	for _, permission := range permissions {
		_, err := tx.exec(ctx,
			"INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)", roleID, permission)
		if err != nil {
			return apperror.Internal(err)
		}
	}

	return nil
}

func translateRoleErr(err error, name string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a role named %q already exists", name).
			WithCode("roleNameTaken", name)
	}

	return apperror.Internal(err)
}

// replaceClasses writes the asset classes a role reaches one by one in place of
// those it reached.
func replaceClasses(ctx context.Context, tx base, roleID uint, classes []model.ClassAccess) error {
	if _, err := tx.exec(ctx, "DELETE FROM role_classes WHERE role_id = ?", roleID); err != nil {
		return err
	}

	for _, entry := range classes {
		if _, err := tx.exec(ctx, "INSERT INTO role_classes (role_id, class_id, access) VALUES (?, ?, ?)",
			roleID, entry.ClassID, string(entry.Level)); err != nil {
			return err
		}
	}

	return nil
}

// classesOf are the asset classes a role reaches one by one, by class.
func (r *RoleRepository) classesOf(ctx context.Context, roleID uint) ([]model.ClassAccess, error) {
	rows, err := r.db.QueryContext(ctx,
		r.rebind("SELECT class_id, access FROM role_classes WHERE role_id = ? ORDER BY class_id"), roleID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	var classes []model.ClassAccess

	for rows.Next() {
		var entry model.ClassAccess
		if err := rows.Scan(&entry.ClassID, &entry.Level); err != nil {
			return nil, apperror.Internal(err)
		}

		classes = append(classes, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return classes, nil
}
