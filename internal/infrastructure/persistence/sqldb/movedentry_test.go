package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// An entry moved to another account keeps the versions it had before under the
// account it came from, so erasing the account it went to has to take those
// versions with the entry. With foreign keys enforced, as PostgreSQL always
// enforces them, the entry could not be deleted while they pointed at it and the
// account could not be erased; where they are not, the versions were left
// pointing at nothing.
func TestErasingAnAccountTakesTheHistoryOfAnEntryMovedToIt(t *testing.T) {
	db := newTestDB(t)
	db.SetMaxOpenConns(1)

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleUser)
	if err != nil {
		t.Fatalf("read seeded role: %v", err)
	}

	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	from, err := users.Save(ctx, &model.User{Name: "From", Email: "from@example.com", RoleID: role.ID})
	if err != nil {
		t.Fatal(err)
	}

	to, err := users.Save(ctx, &model.User{Name: "To", Email: "to@example.com", RoleID: role.ID})
	if err != nil {
		t.Fatal(err)
	}

	timesheets := sqldb.NewTimesheetRepository(db, sqldb.DialectSQLite)

	entry, err := timesheets.Save(ctx, &model.Timesheet{UserID: from.ID, Date: time.Now(), DurationHours: 2})
	if err != nil {
		t.Fatalf("book: %v", err)
	}

	// The correction that moves it, which keeps the version before under from.
	entry.UserID = to.ID
	if _, err := timesheets.Update(ctx, entry); err != nil {
		t.Fatalf("move the entry: %v", err)
	}

	if err := users.PurgeUser(ctx, to.ID); err != nil {
		t.Fatalf("erasing the account the entry was moved to: %v", err)
	}

	var left int
	if err := db.QueryRow("SELECT COUNT(*) FROM timesheet_revisions WHERE timesheet_id = ?", entry.ID).Scan(&left); err != nil {
		t.Fatal(err)
	}

	if left != 0 {
		t.Errorf("%d version(s) of the erased entry were left pointing at nothing", left)
	}
}
