package service_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// heldDayReads holds every read of one day's entries until a second such read
// has come or a moment has passed, handing back what the day held before it
// waited - so two writers at once each answer the rules from a day without the
// other, the order in which both used to pass. A writer that waits for the
// other before it reads never meets a second read, and goes on after the
// moment.
type heldDayReads struct {
	repository.TimesheetRepository

	day   time.Time
	reads atomic.Int32
	both  chan struct{}
}

func holdReadsOf(f *fixture, day time.Time) (*heldDayReads, *service.TimesheetApplicationService) {
	held := &heldDayReads{TimesheetRepository: f.timesheetRepo, day: day, both: make(chan struct{})}

	return held, service.NewTimesheetApplicationService(held, f.userRepo, f.projectRepo, maxDailyHours)
}

func (r *heldDayReads) GetByFilter(ctx context.Context, filter repository.TimesheetFilter) ([]*model.Timesheet, error) {
	entries, err := r.TimesheetRepository.GetByFilter(ctx, filter)

	if filter.StartDate == nil || !filter.StartDate.Equal(r.day) {
		return entries, err
	}

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return entries, err
}

// atOnce runs write twice at the same time and hands back what each answered.
func atOnce(write func() error) []error {
	var wg sync.WaitGroup

	answers := make([]error, 2)

	for i := range answers {
		wg.Add(1)

		go func() {
			defer wg.Done()

			answers[i] = write()
		}()
	}

	wg.Wait()

	return answers
}

// refusedOverTheLimit counts the answers refused for the daily limit, and
// reports any other failure.
func refusedOverTheLimit(t *testing.T, answers []error) int {
	t.Helper()

	refused := 0

	for _, err := range answers {
		switch {
		case err == nil:
		case hasCode(err, "overDailyLimit"):
			refused++
		default:
			t.Errorf("a write failed for another reason than the daily limit: %v", err)
		}
	}

	return refused
}

// Two bookings at once stay within the daily limit: of two six-hour bookings
// on a day limited to ten, one is refused.
//
// The limit is answered from the day's entries as they stood when read, so
// each booking passed against a day without the other, and both were written.
func TestTwoBookingsAtOnceStayWithinTheDailyLimit(t *testing.T) {
	f := newFixture(t)
	day := time.Date(2026, 7, 7, 0, 0, 0, 0, time.UTC)
	_, bookings := holdReadsOf(f, day)

	answers := atOnce(func() error {
		_, err := bookings.CreateTimesheet(context.Background(), command.CreateTimesheetCommand{
			UserID: f.userID, ProjectID: f.projectID, Date: day, DurationHours: 6,
		})

		return err
	})

	if refused := refusedOverTheLimit(t, answers); refused != 1 {
		t.Errorf("two six-hour bookings at once on a day limited to %d hours: %d refused, want one",
			maxDailyHours, refused)
	}
}

// Two corrections at once stay within the daily limit: raising two entries of
// a day from two hours to six each, on a day limited to ten, refuses one.
func TestTwoCorrectionsAtOnceStayWithinTheDailyLimit(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	day := time.Date(2026, 7, 8, 0, 0, 0, 0, time.UTC)

	ids := make([]uint, 0, 2)

	for range 2 {
		entry, err := f.timesheets.CreateTimesheet(ctx, command.CreateTimesheetCommand{
			UserID: f.userID, ProjectID: f.projectID, Date: day, DurationHours: 2,
		})
		if err != nil {
			t.Fatalf("book two hours: %v", err)
		}

		ids = append(ids, entry.Result.ID)
	}

	_, bookings := holdReadsOf(f, day)

	var next atomic.Int32

	answers := atOnce(func() error {
		hours := 6.0
		_, err := bookings.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{
			ID: ids[next.Add(1)-1], DurationHours: &hours,
		})

		return err
	})

	if refused := refusedOverTheLimit(t, answers); refused != 1 {
		t.Errorf("two corrections to six hours at once on a day limited to %d hours: %d refused, want one",
			maxDailyHours, refused)
	}
}

// Two copies of last week at once copy it once: the second finds the days it
// would fill already booked.
func TestTwoWeekCopiesAtOnceCopyTheWeekOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	from := time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 7)

	if _, err := f.timesheets.CreateTimesheet(ctx, command.CreateTimesheetCommand{
		UserID: f.userID, ProjectID: f.projectID, Date: from, DurationHours: 4,
	}); err != nil {
		t.Fatalf("book last week's Monday: %v", err)
	}

	_, bookings := holdReadsOf(f, to)

	atOnce(func() error {
		_, err := bookings.CopyWeek(ctx, f.userID, from, to)

		return err
	})

	end := to.AddDate(0, 0, 6)

	copied, err := f.timesheetRepo.GetByFilter(ctx, repository.TimesheetFilter{
		UserID: f.userID, StartDate: &to, EndDate: &end,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(copied) != 1 {
		t.Errorf("two copies of a week holding one entry, at once, wrote %d entries into the next", len(copied))
	}
}

// An import asks the daily limit again when it writes: a booking that landed
// on one of its days after the file was planned leaves no room for it, and
// nothing of the file is written.
func TestAnImportAsksTheDailyLimitAgainWhenItWrites(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	workbook := service.NewWorkbookService(f.timesheetRepo, f.userRepo, f.projectRepo, f.timesheets)
	day := time.Date(2026, 7, 9, 0, 0, 0, 0, time.UTC)

	plan := &service.ImportPlan{
		Rows:     []service.PlannedRow{{Number: 2, Date: day, UserID: f.userID, ProjectID: &f.projectID, Hours: 6}},
		Writable: 1,
	}

	if _, err := f.timesheets.CreateTimesheet(ctx, command.CreateTimesheetCommand{
		UserID: f.userID, ProjectID: f.projectID, Date: day, DurationHours: 6,
	}); err != nil {
		t.Fatalf("book the day after the file was planned: %v", err)
	}

	if _, err := workbook.Apply(ctx, plan); !hasCode(err, "overDailyLimit") {
		t.Errorf("an import onto a day the limit no longer had room on was answered %v, want it refused", err)
	}

	if n := entriesOf(t, f); n != 1 {
		t.Errorf("the day holds %d entries, want only the booking", n)
	}
}
