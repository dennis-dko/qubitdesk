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

// Searching the organisations finds a name whatever the case of its letters,
// umlauts included: "ärztehaus" finds "Ärztehaus am Markt". The search lowers
// what it looks for in Go and compares it with the name lowered by the
// database, so the two have to lower the same letters - which SQLite's own
// lower(), ASCII only, did not.
func TestSearchingOrganisationsFindsANameWhateverTheCaseOfItsLetters(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	organisations := sqldb.NewOrganisationRepository(db, sqldb.DialectSQLite)
	named := "Ärztehaus am Markt"

	if _, err := organisations.Save(ctx, &model.Organisation{Name: named, Valid: true}); err != nil {
		t.Fatalf("keep the organisation: %v", err)
	}

	for _, search := range []string{"ärztehaus", "ÄRZTEHAUS", "Ärztehaus"} {
		found, _, err := organisations.List(ctx, repository.CustomerFilter{Words: []string{search}, Limit: 10})
		if err != nil {
			t.Fatalf("search for %q: %v", search, err)
		}

		if len(found) != 1 {
			t.Errorf("searching for %q found %d organisations, not the one named %q", search, len(found), named)
		}
	}
}

// Searching the administration log finds a change by its detail whatever the
// case of its letters, umlauts included, as it finds an organisation by its
// name: the detail is lowered by the database and the search in Go.
func TestSearchingTheAdministrationLogFindsADetailWhateverTheCaseOfItsLetters(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	events := sqldb.NewAdminEventRepository(db, sqldb.DialectSQLite)
	detail := "Ärztlicher Notdienst"

	if err := events.Record(ctx, &model.AdminEvent{
		At: time.Now(), ActorID: 1, Action: "calendar.created", Detail: detail,
	}); err != nil {
		t.Fatalf("record the change: %v", err)
	}

	for _, search := range []string{"ärztlicher", "ÄRZTLICHER", "Ärztlicher"} {
		found, _, err := events.Find(ctx, repository.AdminEventFilter{Text: search, Limit: 10})
		if err != nil {
			t.Fatalf("search for %q: %v", search, err)
		}

		if len(found) != 1 {
			t.Errorf("searching for %q found %d changes, not the one whose detail is %q", search, len(found), detail)
		}
	}
}
