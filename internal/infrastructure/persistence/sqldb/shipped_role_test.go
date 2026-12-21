package sqldb_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"

	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// The migration that brings an installation to the roles QubitDesk ships.
const rolesShipped = 20261221170000

// An installation seeded with the three roles that shipped before has the
// roles that ship now: admin, customer and agent renamed - so the accounts
// keep them - every other role added as it ships, the Service Desk's ticket
// role working in its teams, and an account that held the agent's role
// holding every role a new account starts with, Ticket Agent still its main.
func TestAnInstallationOfTheThreeRolesHasTheRolesThatShipNow(t *testing.T) {
	ctx := context.Background()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "roles-test.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	all := migration.All(sqldb.DialectSQLite)

	versions := make([]int64, 0, len(all))
	for version := range all {
		versions = append(versions, version)
	}

	slices.Sort(versions)

	run := func(before bool) {
		for _, version := range versions {
			if (version < rolesShipped) != before {
				continue
			}

			if err := all[version].UP(gofrmigration.Datasource{SQL: db}); err != nil {
				t.Fatalf("migration %d: %v", version, err)
			}
		}
	}

	run(true)

	exec := func(statement string, args ...any) {
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	// The seed reads the shipped roles as it runs, so the three that shipped
	// before are made of three of today's and the rest taken away.
	for _, old := range [][2]string{{model.RoleSuperuser, "admin"}, {model.RoleCustomer, "customer"}, {model.RoleTicketAgent, "agent"}} {
		exec("UPDATE roles SET name = ? WHERE name = ?", old[1], old[0])
	}

	exec("DELETE FROM queue_roles")
	exec("DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE name NOT IN ('admin', 'customer', 'agent'))")
	exec("DELETE FROM roles WHERE name NOT IN ('admin', 'customer', 'agent')")
	exec("INSERT INTO users (name, email, role_id, password_hash) SELECT 'Agnes', 'agnes@example.com', id, 'x' FROM roles WHERE name = 'agent'")
	exec("INSERT INTO user_roles (user_id, role_id) SELECT u.id, u.role_id FROM users u WHERE u.email = 'agnes@example.com'")

	run(false)

	roles := sqldb.NewRoleRepository(db, sqldb.DialectSQLite)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	every, err := roles.GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]*model.Role{}
	for _, role := range every {
		byName[role.Name] = role
	}

	for _, shipped := range model.DefaultRoles() {
		role := byName[shipped.Name]
		if role == nil {
			t.Errorf("the role %q is not there", shipped.Name)

			continue
		}

		if !slices.Equal(slices.Sorted(slices.Values(role.Permissions)), slices.Sorted(slices.Values(shipped.Permissions))) ||
			role.UsedBy() != shipped.UsedBy() || role.AllTeams != shipped.AllTeams || role.AllClasses != shipped.AllClasses {
			t.Errorf("the role %q is %+v; want it as it ships", shipped.Name, role)
		}
	}

	for _, old := range []string{"admin", "customer", "agent"} {
		if byName[old] != nil {
			t.Errorf("the role %q is still there beside the one it became", old)
		}
	}

	agnes, err := users.GetByEmail(ctx, "agnes@example.com")
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(agnes.RoleNames, model.NewAccountRoles()) {
		t.Errorf("the agent holds %v; want every role a new account starts with, Ticket Agent first", agnes.RoleNames)
	}

	desk := byName[model.RoleTicketAgentServiceDesk]

	var reached int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM queue_roles qr JOIN queues q ON q.id = qr.queue_id "+
		"WHERE qr.role_id = ? AND qr.access = 'write' AND q.name IN ('Service Desk', 'Monitoring')", desk.ID).Scan(&reached); err != nil {
		t.Fatal(err)
	}

	if reached != 2 {
		t.Errorf("the Service Desk's ticket role works in %d of its two teams", reached)
	}
}
