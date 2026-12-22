package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An absence is kept on the account as it was said - both days, and who covers,
// whose name is read with it - and taking it back empties all three. Erasing the
// colleague who covers leaves the absence standing with nobody covering, where a
// database that enforces its keys would otherwise refuse the erasure.
func TestAnAbsenceIsKeptOnTheAccountAndOutlivesItsSubstitute(t *testing.T) {
	ctx := context.Background()
	db := newTestDBWithKeys(t)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatal(err)
	}

	account := func(name, email string) *model.User {
		t.Helper()

		made, err := users.Save(ctx, &model.User{Name: name, Email: email, RoleID: role.ID, PasswordHash: "x"})
		if err != nil {
			t.Fatalf("make %s: %v", name, err)
		}

		return made
	}

	away := account("Ann Away", "ann@example.com")
	cover := account("Ben Cover", "ben@example.com")
	start := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	end := time.Date(2027, 1, 8, 0, 0, 0, 0, time.UTC)

	if err := users.SetOutOfOffice(ctx, away.ID,
		&model.OutOfOffice{Start: start, End: end, SubstituteID: &cover.ID}); err != nil {
		t.Fatalf("keep the absence: %v", err)
	}

	read, err := users.GetByID(ctx, away.ID)
	if err != nil {
		t.Fatal(err)
	}

	period := read.OutOfOffice
	if period == nil || !period.Start.Equal(start) || !period.End.Equal(end) ||
		period.SubstituteID == nil || *period.SubstituteID != cover.ID || period.SubstituteName != cover.Name {
		t.Fatalf("the absence reads back as %+v, want %v to %v covered by %s", period, start, end, cover.Name)
	}

	everyone, err := users.GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, user := range everyone {
		if (user.ID == away.ID) != (user.OutOfOffice != nil) {
			t.Errorf("the list reads %s with the absence %+v", user.Name, user.OutOfOffice)
		}
	}

	if err := users.PurgeUser(ctx, cover.ID); err != nil {
		t.Fatalf("erase the colleague who covers: %v", err)
	}

	read, err = users.GetByID(ctx, away.ID)
	if err != nil {
		t.Fatal(err)
	}

	if read.OutOfOffice == nil || read.OutOfOffice.SubstituteID != nil || !read.OutOfOffice.End.Equal(end) {
		t.Errorf("after erasing the substitute the absence reads %+v, want it standing with nobody covering",
			read.OutOfOffice)
	}

	if err := users.SetOutOfOffice(ctx, away.ID, nil); err != nil {
		t.Fatalf("take the absence back: %v", err)
	}

	if read, err = users.GetByID(ctx, away.ID); err != nil || read.OutOfOffice != nil {
		t.Errorf("the absence taken back reads %+v (%v)", read.OutOfOffice, err)
	}

	if err := users.SetOutOfOffice(ctx, 9999, nil); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("an absence for nobody there is answered %v, want not found", err)
	}
}
