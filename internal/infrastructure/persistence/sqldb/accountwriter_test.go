package sqldb_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// fieldsOf writes every field of an account as text - a pointer as what it
// points at, a moment in UTC - so two reads of one row compare equal field by
// field.
func fieldsOf(user *model.User) map[string]string {
	value := reflect.ValueOf(*user)
	fields := make(map[string]string, value.NumField())

	for i := range value.NumField() {
		field := value.Field(i)

		if field.Kind() == reflect.Pointer {
			if field.IsNil() {
				fields[value.Type().Field(i).Name] = "nil"

				continue
			}

			field = field.Elem()
		}

		if moment, ok := field.Interface().(time.Time); ok {
			fields[value.Type().Field(i).Name] = moment.UTC().Format(time.RFC3339)

			continue
		}

		fields[value.Type().Field(i).Name] = fmt.Sprint(field.Interface())
	}

	return fields
}

// anAccount is an account with a value of its own in every column, each set by
// the writer that owns it.
func anAccount(t *testing.T, users *sqldb.UserRepository, role *model.Role, email string) *model.User {
	t.Helper()

	ctx := context.Background()

	saved, err := users.Save(ctx, &model.User{
		Name: "Before", Email: email, RoleID: role.ID, PasswordHash: "hash-before",
		MustChangePassword: true, DailyTargetHours: 7, MaxDailyHours: 9, Language: "de",
		Timezone: "Europe/Berlin", TourSeen: true, Theme: "dark",
	})
	if err != nil {
		t.Fatalf("save the account: %v", err)
	}

	from := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	locked := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	upper, lower, hours := 20.0, -10.0, 9

	saved.EveryDayCountsFrom = &from

	for what, err := range map[string]error{
		"holidays":  users.SetPreference(ctx, saved.ID, repository.PreferenceHolidayPlace, "DE-BY"),
		"limits":    users.SetBalanceLimits(ctx, saved.ID, &upper, &lower),
		"reminders": users.SetReminders(ctx, saved.ID, true, &hours),
		"times":     users.SetWorkingTimes(ctx, saved),
		"factor":    users.SetTOTP(ctx, saved.ID, "secret-before", true),
		"lock":      users.SetAccess(ctx, &model.User{ID: saved.ID, LockedUntil: &locked}),
	} {
		if err != nil {
			t.Fatalf("set the %s: %v", what, err)
		}
	}

	account, err := users.GetByID(ctx, saved.ID)
	if err != nil {
		t.Fatalf("read the account: %v", err)
	}

	return account
}

// Every writer of an account writes the columns it names and leaves the rest as
// they were.
//
// That is the whole of what keeps a change made from a row read earlier from
// putting back what another change wrote in between: the account used to be
// written whole, so a password changed while an administrator moved the
// account to another role put the old role back. Each writer here is handed an
// account differing in every field, and only its own may arrive.
func TestEveryAccountWriterWritesOnlyItsOwnColumns(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	roles := sqldb.NewRoleRepository(db, sqldb.DialectSQLite)
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	worker, err := roles.GetByName(ctx, model.RoleUser)
	if err != nil {
		t.Fatal(err)
	}

	manager, err := roles.GetByName(ctx, model.RoleManager)
	if err != nil {
		t.Fatal(err)
	}

	writers := []struct {
		name   string
		write  func(*model.User) error
		writes []string
	}{
		{"SetIdentity", func(u *model.User) error { return users.SetIdentity(ctx, u) },
			[]string{"Name", "Email"}},
		{"SetRole", func(u *model.User) error { return users.SetRole(ctx, u) },
			[]string{"RoleID", "RoleName"}},
		{"SetPassword", func(u *model.User) error {
			return users.SetPassword(ctx, u.ID, u.PasswordHash, u.MustChangePassword)
		}, []string{"PasswordHash", "MustChangePassword"}},
		{"SetWorkingTimes", func(u *model.User) error { return users.SetWorkingTimes(ctx, u) },
			[]string{"DailyTargetHours", "MaxDailyHours", "EveryDayCountsFrom"}},
		{"SetDirectoryEntry", func(u *model.User) error { return users.SetDirectoryEntry(ctx, u) },
			[]string{"Name", "Email", "IsExternal", "ExternalID", "PasswordHash", "MustChangePassword"}},
	}

	for i, writer := range writers {
		t.Run(writer.name, func(t *testing.T) {
			before := anAccount(t, users, worker, fmt.Sprintf("before-%d@example.com", i))

			day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
			upper, lower, hours := 30.0, -5.0, 4

			different := &model.User{
				ID: before.ID, Name: "After", Email: fmt.Sprintf("after-%d@example.com", i),
				RoleID: manager.ID, RoleName: manager.Name, PasswordHash: "hash-after",
				IsSystem: true, DailyTargetHours: 6, MaxDailyHours: 8, TOTPSecret: "secret-after",
				Language: "en", Theme: "light", Dashboard: []string{"projects"}, Timezone: "UTC",
				HolidayPlace: "US", EveryDayCountsFrom: &day, BalanceUpperLimit: &upper,
				BalanceLowerLimit: &lower, TimerAlertHours: &hours, IsExternal: true,
				ExternalID: "entry-after", DeactivatedAt: &day, DeactivatedByDirectory: true,
			}

			if err := writer.write(different); err != nil {
				t.Fatalf("write: %v", err)
			}

			after, err := users.GetByID(ctx, before.ID)
			if err != nil {
				t.Fatalf("read back: %v", err)
			}

			want := fieldsOf(before)
			for _, field := range writer.writes {
				want[field] = fieldsOf(different)[field]
			}

			for field, got := range fieldsOf(after) {
				if got != want[field] {
					t.Errorf("%s is %s after %s, want %s", field, got, writer.name, want[field])
				}
			}
		})
	}
}

// The start-up repair makes the built-in administrator the built-in
// administrator again and the installation's own: it said so, and on a database
// it put back only the second half, because the whole-row write it went through
// never wrote is_system at all.
func TestRestoringTheSystemUserWritesItsThreeColumnsAndNoOthers(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	worker, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleUser)
	if err != nil {
		t.Fatal(err)
	}

	account := anAccount(t, users, worker, "admin@example.com")

	if _, err := db.Exec("UPDATE users SET is_system = 0, is_external = 1, external_id = 'taken' WHERE id = ?",
		account.ID); err != nil {
		t.Fatalf("tamper with the row: %v", err)
	}

	if err := users.RestoreSystemUser(ctx, account.ID); err != nil {
		t.Fatalf("restore: %v", err)
	}

	after, err := users.GetByID(ctx, account.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	want := fieldsOf(account)
	want["IsSystem"], want["IsExternal"], want["ExternalID"] = "true", "false", ""

	for field, got := range fieldsOf(after) {
		if got != want[field] {
			t.Errorf("%s is %s after the repair, want %s", field, got, want[field])
		}
	}
}
