package sqldb_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A day's total is what a listing of its entries adds up to, added up by the
// database: two stored values of one day are one day, as the listing reads them,
// and another account's hours and a day outside the range stay out.
func TestADaysTotalIsWhatItsEntriesAddUpTo(t *testing.T) {
	west, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skip("this machine has no zone database")
	}

	db := newTestDB(t)
	ctx := context.Background()

	role, err := sqldb.NewRoleRepository(db, sqldb.DialectSQLite).GetByName(ctx, model.RoleUser)
	if err != nil {
		t.Fatalf("read seeded role: %v", err)
	}

	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	worker, err := users.Save(ctx, &model.User{Name: "Worker", Email: "worker@example.com", RoleID: role.ID})
	if err != nil {
		t.Fatal(err)
	}

	other, err := users.Save(ctx, &model.User{Name: "Other", Email: "other@example.com", RoleID: role.ID})
	if err != nil {
		t.Fatal(err)
	}

	july := func(d int) time.Time { return time.Date(2026, 7, d, 0, 0, 0, 0, time.UTC) }

	timesheets := sqldb.NewTimesheetRepository(db, sqldb.DialectSQLite)

	for _, entry := range []model.Timesheet{
		{UserID: worker.ID, Date: july(15), DurationHours: 4},
		// The shape the stopwatch wrote before the booking day was corrected: a
		// value of its own, and seven hours into the same day once read back.
		{UserID: worker.ID, Date: time.Date(2026, 7, 15, 0, 0, 0, 0, west), DurationHours: 4},
		{UserID: worker.ID, Date: july(16), DurationHours: 0.1},
		{UserID: worker.ID, Date: july(16), DurationHours: 5.1},
		{UserID: worker.ID, Date: july(16), DurationHours: 2.8},
		{UserID: worker.ID, Date: july(31), DurationHours: 3},
		{UserID: other.ID, Date: july(15), DurationHours: 7},
	} {
		if _, err := timesheets.Save(ctx, &entry); err != nil {
			t.Fatalf("book %+v: %v", entry, err)
		}
	}

	from, to := july(1), july(30)
	filter := repository.TimesheetFilter{UserID: worker.ID, StartDate: &from, EndDate: &to}

	totals, err := timesheets.HoursByDay(ctx, filter)
	if err != nil {
		t.Fatalf("each day's total: %v", err)
	}

	entries, err := timesheets.GetByFilter(ctx, filter)
	if err != nil {
		t.Fatalf("the entries: %v", err)
	}

	listed := map[time.Time]float64{}
	for _, entry := range entries {
		listed[model.CalendarDay(entry.Date)] += entry.DurationHours
	}

	if len(totals) != len(listed) {
		t.Errorf("the totals name %d day(s) and the listing %d: %v against %v",
			len(totals), len(listed), totals, listed)
	}

	for day, hours := range listed {
		if math.Abs(totals[day]-hours) > 1e-9 {
			t.Errorf("%s totals %v where its entries add up to %v", day.Format(time.DateOnly), totals[day], hours)
		}
	}

	if totals[july(15)] != 8 {
		t.Errorf("a day booked by the clock and by hand totals %v, want 8 - its two shapes are one day",
			totals[july(15)])
	}

	if model.SettledHours(totals[july(16)]) != 8 {
		t.Errorf("0.1, 5.1 and 2.8 hours total %v, want 8 once settled", totals[july(16)])
	}
}
