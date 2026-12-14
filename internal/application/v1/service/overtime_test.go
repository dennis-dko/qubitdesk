package service_test

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/service"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/timepulse/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// overtimeFor builds a service over the same repositories the fixture uses.
func overtimeFor(f *fixture) *service.OvertimeService {
	return service.NewOvertimeService(f.timesheetRepo, f.userRepo, memory.NewWorkScheduleRepository(),
		memory.NewAbsenceRepository(), nil, nil)
}

func TestOvertimeUsesTheUsersOwnTarget(t *testing.T) {
	f := newFixture(t)

	// 8h booked against a 6h target leaves +2h.
	target := 6.0
	if _, err := f.users.UpdateWorkingTimes(context.Background(),
		command.UpdateWorkingTimesCommand{ID: f.userID, DailyTargetHours: &target}); err != nil {
		t.Fatalf("set working times: %v", err)
	}

	f.book(t, day(15), 8)

	balance, err := overtimeFor(f).Balance(context.Background(), f.userID, day(1), day(28))
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if balance.DailyTarget != target {
		t.Errorf("expected target %.1f, got %.1f", target, balance.DailyTarget)
	}

	if balance.TotalBalance != 2 {
		t.Errorf("expected +2h overtime, got %.2f", balance.TotalBalance)
	}
}

func TestOvertimeFallsBackToTheDefaultTarget(t *testing.T) {
	f := newFixture(t)
	f.book(t, day(15), 8)

	balance, err := overtimeFor(f).Balance(context.Background(), f.userID, day(1), day(28))
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if balance.DailyTarget != model.DefaultDailyTargetHours {
		t.Errorf("expected the default target %d, got %.1f",
			model.DefaultDailyTargetHours, balance.DailyTarget)
	}

	// 8h booked against the 8h default is exactly zero.
	if balance.TotalBalance != 0 {
		t.Errorf("expected a balanced day, got %.2f", balance.TotalBalance)
	}
}

// Only days with bookings count. Counting every calendar day would turn
// weekends and leave into a deficit this application cannot distinguish.
func TestOvertimeIgnoresDaysWithoutBookings(t *testing.T) {
	f := newFixture(t)

	target := 8.0
	if _, err := f.users.UpdateWorkingTimes(context.Background(),
		command.UpdateWorkingTimesCommand{ID: f.userID, DailyTargetHours: &target}); err != nil {
		t.Fatalf("set working times: %v", err)
	}

	f.book(t, day(15), 10)

	balance, err := overtimeFor(f).Balance(context.Background(), f.userID, day(1), day(28))
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if len(balance.Days) != 1 {
		t.Fatalf("expected exactly one day with bookings, got %d", len(balance.Days))
	}

	if balance.TotalTarget != 8 {
		t.Errorf("expected the target to be counted once, got %.2f", balance.TotalTarget)
	}

	if balance.TotalBalance != 2 {
		t.Errorf("expected +2h, got %.2f", balance.TotalBalance)
	}
}

func TestOvertimeRejectsInvertedRange(t *testing.T) {
	f := newFixture(t)

	_, err := overtimeFor(f).Balance(context.Background(), f.userID, day(20), day(10))
	if err == nil {
		t.Fatal("expected an error when 'to' precedes 'from'")
	}
}

func TestWorkingTimesValidation(t *testing.T) {
	f := newFixture(t)

	tooMuch := 30.0
	_, err := f.users.UpdateWorkingTimes(context.Background(),
		command.UpdateWorkingTimesCommand{ID: f.userID, DailyTargetHours: &tooMuch})
	if err == nil {
		t.Error("a target above 24h must be rejected")
	}

	// A target above the cap could never be reached.
	target := 10.0
	maxDaily := 8.0

	_, err = f.users.UpdateWorkingTimes(context.Background(), command.UpdateWorkingTimesCommand{
		ID: f.userID, DailyTargetHours: &target, MaxDailyHours: &maxDaily,
	})
	if err == nil {
		t.Error("a target above the daily maximum must be rejected")
	}
}

// Guards that the in-memory repositories are exposed for the overtime service.
var _ = memory.NewUserRepository

// The same thing where it is felt: a balance for somebody west of UTC.
//
// The rule lives on the filter and is tested there. This is the sentence it
// stands for - eight hours short and one day missing, on the screen somebody
// checks their own overtime on, with nothing to see wrong.
func TestOvertimeCountsTheFirstDayForSomebodyWestOfUTC(t *testing.T) {
	west, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skip("this machine has no zone database")
	}

	f := newFixture(t)

	f.book(t, day(1), 8)
	f.book(t, day(15), 8)

	// What the handler builds when nobody passed a range: the first of the
	// month, and now, both in the reader's own zone.
	from := time.Date(2026, 7, 1, 0, 0, 0, 0, west)
	to := time.Date(2026, 7, 20, 11, 0, 0, 0, west)

	balance, err := overtimeFor(f).Balance(context.Background(), f.userID, from, to)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if balance.TotalBooked != 16 {
		t.Errorf("counted %.1f hours over %d days, want 16 over 2 - the first of "+
			"the month is 07:00 UTC there, and the entry for it is midnight",
			balance.TotalBooked, len(balance.Days))
	}
}

// One day booked twice is one day, however each half got there.
//
// The stopwatch used to store the day it was started as midnight in the user's
// own zone, while the same day typed into the form is midnight UTC. Overtime
// groups by that value, so the same Wednesday arrived as two days - each
// measured against a full target. Eight hours of work came back as sixteen hours
// of target and a balance eight hours short, on the screen somebody checks their
// own overtime on.
//
// The zone-carrying value is used deliberately here: that is what is in every
// database that has been in use, and grouping has to put it with the rest of its
// day rather than beside it.
func TestOneDayBookedTwoWaysIsStillOneDay(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("this machine has no zone database")
	}

	f := newFixture(t)

	// Half by the clock, in the shape the stopwatch wrote before it was fixed.
	f.book(t, time.Date(2026, 7, 15, 0, 0, 0, 0, berlin), 4)
	// Half typed in, in the shape a posted date parses to.
	f.book(t, day(15), 4)

	balance, err := overtimeFor(f).Balance(context.Background(), f.userID, day(1), day(28))
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if len(balance.Days) != 1 {
		t.Errorf("one day came back as %d, so its target is charged %d times",
			len(balance.Days), len(balance.Days))
	}

	if balance.TotalTarget != 8 {
		t.Errorf("a day's target totalled %.1f hours, want 8", balance.TotalTarget)
	}

	if balance.TotalBalance != 0 {
		t.Errorf("eight hours against an eight hour target came out as %.1f",
			balance.TotalBalance)
	}
}

// A day that meets its target exactly has a balance of exactly nothing.
//
// Hours are doubles, and a day's bookings summed are not the decimal figures
// somebody typed: 0.1 + 5.1 + 2.8 is eight hours on paper and a hair under here,
// 0.56 + 6.98 + 0.46 a hair over. Taken away from the target, that hair was the
// balance - and the screen, which decides the sign and the colour from the value,
// showed a person who had worked exactly their day "-0.00" in red, or "+0.00" in
// green. The daily cap already forgives the arithmetic; the balance did not.
func TestADayThatMeetsItsTargetHasNoBalanceAtAll(t *testing.T) {
	for _, bookings := range [][]float64{{0.1, 5.1, 2.8}, {0.56, 6.98, 0.46}} {
		f := newFixture(t)

		for _, hours := range bookings {
			f.book(t, day(15), hours)
		}

		balance, err := overtimeFor(f).Balance(context.Background(), f.userID, day(1), day(28))
		if err != nil {
			t.Fatalf("balance: %v", err)
		}

		if len(balance.Days) != 1 {
			t.Fatalf("expected one day, got %d", len(balance.Days))
		}

		for name, value := range map[string]float64{
			"the day's balance": balance.Days[0].Balance,
			"the total":         balance.TotalBalance,
		} {
			if value != 0 || math.Signbit(value) {
				t.Errorf("%v booked against 8h: %s is %g, want exactly 0", bookings, name, value)
			}
		}
	}
}

// overtimeOn builds a service over the fixture's repositories for which today is
// the given day.
func overtimeOn(f *fixture, today time.Time) *service.OvertimeService {
	return service.NewOvertimeService(f.timesheetRepo, f.userRepo, memory.NewWorkScheduleRepository(),
		memory.NewAbsenceRepository(), nil, func(context.Context, *model.User) time.Time { return today })
}

// The running balance begins at the first day somebody booked on and runs to
// today, so a booking made ahead counts once its day has come; and it is read
// against the bounds its owner set, which a balance only crosses by going past.
func TestTheRunningBalanceRunsFromTheFirstBookingToToday(t *testing.T) {
	f := newFixture(t)

	f.book(t, day(3), 10)
	f.book(t, day(10), 9)
	f.book(t, day(24), 5)

	overtime := overtimeOn(f, day(20))

	notices, err := overtime.Notices(context.Background(), f.userID)
	if err != nil {
		t.Fatalf("notices: %v", err)
	}

	running := notices.Balance
	if running.Hours != 3 || running.Since == nil || !running.Since.Equal(day(3)) || running.Outside != "" {
		t.Errorf("the running balance reads %+v, want +3 h since the 3rd and inside every bound", running)
	}

	upper := 2.5
	if err := overtime.SetBalanceLimits(context.Background(), f.userID, &upper, nil); err != nil {
		t.Fatalf("set the bounds: %v", err)
	}

	notices, err = overtime.Notices(context.Background(), f.userID)
	if err != nil {
		t.Fatalf("notices: %v", err)
	}

	if running := notices.Balance; running.Outside != model.BalanceAbove || running.Upper == nil ||
		*running.Upper != 2.5 || running.Lower != nil {
		t.Errorf("past an upper bound of 2.5 h the balance reads %+v, want it above and no lower bound", running)
	}
}

// Somebody who has booked nothing has a balance of nothing, beginning nowhere.
func TestNothingBookedIsABalanceThatHasNotBegun(t *testing.T) {
	f := newFixture(t)

	notices, err := overtimeOn(f, day(20)).Notices(context.Background(), f.userID)
	if err != nil {
		t.Fatalf("notices: %v", err)
	}

	if running := notices.Balance; running.Hours != 0 || running.Since != nil || running.Outside != "" {
		t.Errorf("an account with nothing booked reads %+v", running)
	}
}

// An upper bound lies at zero or above and a lower one at zero or below, and
// neither further out than anybody could mean: a bound on the wrong side of zero
// would put every balance outside it from the first day.
func TestABalanceBoundIsOnItsOwnSideOfZero(t *testing.T) {
	f := newFixture(t)
	overtime := overtimeOn(f, day(20))

	for _, tc := range []struct {
		name         string
		upper, lower *float64
		field        string
	}{
		{"an upper bound below zero", hoursOf(-1), nil, "upperBound"},
		{"a lower bound above zero", nil, hoursOf(1), "lowerBound"},
		{"an upper bound nobody could mean", hoursOf(100000), nil, "upperBound"},
		{"a lower bound nobody could mean", nil, hoursOf(-100000), "lowerBound"},
	} {
		err := overtime.SetBalanceLimits(context.Background(), f.userID, tc.upper, tc.lower)

		if detail, ok := apperror.Detail(err); !ok || !slices.Contains(detail.Fields, tc.field) {
			t.Errorf("%s answered %v, want the field %q refused", tc.name, err, tc.field)
		}
	}

	if err := overtime.SetBalanceLimits(context.Background(), f.userID, hoursOf(0), hoursOf(0)); err != nil {
		t.Errorf("bounds of zero on both sides were refused: %v", err)
	}
}

func hoursOf(h float64) *float64 { return &h }

// listingRefused is the fixture's timesheet repository with its listing reported
// as a failure: a balance needs each day's total, not the entries behind it.
type listingRefused struct {
	*memory.TimesheetRepository

	t *testing.T
}

func (r listingRefused) GetByFilter(
	ctx context.Context,
	filter repository.TimesheetFilter,
) ([]*model.Timesheet, error) {
	r.t.Helper()
	r.t.Errorf("the overtime service read the entries one by one (%+v) where each day's total would do", filter)

	return r.TimesheetRepository.GetByFilter(ctx, filter)
}

// A balance is worked out from each day's total, and the entries are never read.
//
// The running balance runs from the first day somebody booked on and is asked for
// after every save the page makes, so reading every entry meant reading a whole
// history after every booking: three years of entries took ten milliseconds on
// SQLite before anything had been added up. The overtime screen and a week's days
// total the same days by the same query, so the three cannot come to different
// figures.
func TestABalanceIsWorkedOutFromEachDaysTotal(t *testing.T) {
	f := newFixture(t)

	f.book(t, day(3), 9)
	f.book(t, day(3), 1)
	f.book(t, day(10), 6)
	f.book(t, day(17), 8.5)

	overtime := service.NewOvertimeService(listingRefused{f.timesheetRepo, t}, f.userRepo,
		memory.NewWorkScheduleRepository(), memory.NewAbsenceRepository(), nil,
		func(context.Context, *model.User) time.Time { return day(20) })

	notices, err := overtime.Notices(context.Background(), f.userID)
	if err != nil {
		t.Fatalf("notices: %v", err)
	}

	if running := notices.Balance; running.Hours != 0.5 || running.Since == nil || !running.Since.Equal(day(3)) {
		t.Errorf("the running balance reads %+v, want +0.5 h since the 3rd", running)
	}

	balance, err := overtime.Balance(context.Background(), f.userID, day(1), day(31))
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	if balance.TotalBalance != 0.5 || len(balance.Days) != 3 || balance.Days[0].Booked != 10 {
		t.Errorf("the overtime screen reads %+v over %d days, want +0.5 h over three, ten hours on the first",
			balance.TotalBalance, len(balance.Days))
	}

	days, err := overtime.Days(context.Background(), f.userID, day(1), day(7))
	if err != nil {
		t.Fatalf("days: %v", err)
	}

	if len(days) != 7 || days[2].Booked != 10 || !days[2].Counts {
		t.Errorf("the first week reads %+v, want ten hours counted on the 3rd", days)
	}
}
