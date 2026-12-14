package sqldb_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// indexOnLower is an index statement that reaches lower() before its string
// literal ends.
var indexOnLower = regexp.MustCompile("(?is)CREATE\\s+(?:UNIQUE\\s+)?INDEX[^\"`;]*LOWER\\(")

// No index is built on lower(). MakeSQLiteLowerEveryLetter replaces SQLite's,
// and an index computed by the built-in and read through the replacement - or
// the other way round, by a tool opening the file - would disagree with itself.
func TestNoIndexIsBuiltOnLower(t *testing.T) {
	if !indexOnLower.MatchString("CREATE UNIQUE INDEX idx ON users (\n\tLOWER(email))") {
		t.Fatal("the scan does not see the shape it looks for")
	}

	source, err := os.ReadFile(filepath.Join("..", "migration", "migration.go"))
	if err != nil {
		t.Fatalf("read the chain: %v", err)
	}

	if found := indexOnLower.FindAllString(string(source), -1); len(found) > 0 {
		t.Errorf("the chain builds an index on lower(), which SQLite reads through a replacement: %q", found)
	}
}

// Searching the entries finds a description whatever the case of its letters,
// umlauts included: "änderung" finds "Änderungen besprochen". The search lowers
// what it looks for in Go and compares it with the description lowered by the
// database, so the two have to lower the same letters - which SQLite's own
// lower(), ASCII only, did not.
func TestSearchingEntriesFindsADescriptionWhateverTheCaseOfItsLetters(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleUser)
	if err != nil {
		t.Fatalf("read seeded role: %v", err)
	}

	user, err := sqldb.NewUserRepository(db, sqldb.DialectSQLite).Save(ctx, &model.User{
		Name: "Searching", Email: "searching@example.com", RoleID: role.ID,
	})
	if err != nil {
		t.Fatalf("create the account: %v", err)
	}

	timesheets := sqldb.NewTimesheetRepository(db, sqldb.DialectSQLite)
	described := "Änderungen besprochen"

	if _, err := timesheets.Save(ctx, &model.Timesheet{
		UserID: user.ID, Date: time.Now(), DurationHours: 1, Description: &described,
	}); err != nil {
		t.Fatalf("book: %v", err)
	}

	for _, search := range []string{"änderung", "ÄNDERUNG", "Änderung"} {
		found, err := timesheets.GetByFilter(ctx, repository.TimesheetFilter{UserID: user.ID, Search: search})
		if err != nil {
			t.Fatalf("search for %q: %v", search, err)
		}

		if len(found) != 1 {
			t.Errorf("searching for %q found %d entries, not the one described as %q", search, len(found), described)
		}
	}
}
