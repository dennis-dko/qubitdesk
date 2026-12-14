package service_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/query"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// heldEntryReads holds every read of one entry until a second such read has
// come or a moment has passed, so two changes at once each start from the
// entry as it was before either wrote.
type heldEntryReads struct {
	repository.TimesheetRepository

	id    uint
	reads atomic.Int32
	both  chan struct{}
}

func (r *heldEntryReads) GetByID(ctx context.Context, id uint) (*model.Timesheet, error) {
	entry, err := r.TimesheetRepository.GetByID(ctx, id)

	if id != r.id {
		return entry, err
	}

	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return entry, err
}

func bookedEntry(t *testing.T, f *fixture) *model.Timesheet {
	t.Helper()

	created, err := f.timesheets.CreateTimesheet(context.Background(), command.CreateTimesheetCommand{
		UserID: f.userID, ProjectID: f.projectID, Date: day(9), DurationHours: 2,
	})
	if err != nil {
		t.Fatalf("book an entry: %v", err)
	}

	entry, err := f.timesheetRepo.GetByID(context.Background(), created.Result.ID)
	if err != nil {
		t.Fatalf("read the entry: %v", err)
	}

	return entry
}

// A correction made to an older version of an entry is refused, and the entry
// keeps what the newer one says; sent with no version, the same correction is
// made, which is what saving it anyway is.
func TestACorrectionMadeToAnOlderVersionOfTheEntryIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	entry := bookedEntry(t, f)

	opened, err := f.timesheets.GetTimesheet(ctx, queryOf(entry.ID))
	if err != nil {
		t.Fatalf("open the entry: %v", err)
	}

	words := "Kick-off"
	if _, err := f.timesheets.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{
		ID: entry.ID, Description: &words, Version: opened.Result.Version,
	}); err != nil {
		t.Fatalf("the first correction: %v", err)
	}

	hours := 3.0
	_, err = f.timesheets.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{
		ID: entry.ID, DurationHours: &hours, Version: opened.Result.Version,
	})
	if !hasCode(err, "changedMeanwhile") {
		t.Fatalf("a correction of the version the first one replaced answered %v, want changedMeanwhile", err)
	}

	kept, err := f.timesheetRepo.GetByID(ctx, entry.ID)
	if err != nil {
		t.Fatalf("read the entry: %v", err)
	}

	if kept.DurationHours != 2 || kept.Description == nil || *kept.Description != words {
		t.Errorf("after the refusal the entry says %v hours and %q, want 2 and %q",
			kept.DurationHours, said(kept.Description), words)
	}

	if _, err := f.timesheets.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{
		ID: entry.ID, DurationHours: &hours,
	}); err != nil {
		t.Fatalf("the same correction sent with no version: %v", err)
	}
}

// Two corrections at once of one version of an entry: one is made and the
// other refused, rather than both passing a check made before either wrote.
func TestTwoCorrectionsAtOnceOfOneVersionMakeOne(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	entry := bookedEntry(t, f)
	version := commonVersionOf(t, f, entry.ID)

	held := &heldEntryReads{TimesheetRepository: f.timesheetRepo, id: entry.ID, both: make(chan struct{})}
	entries := service.NewTimesheetApplicationService(held, f.userRepo, f.projectRepo, maxDailyHours)

	var turn atomic.Int32

	answers := atOnce(func() error {
		hours := 3.0
		if turn.Add(1) == 2 {
			hours = 4
		}

		_, err := entries.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{
			ID: entry.ID, DurationHours: &hours, Version: version,
		})

		return err
	})

	refused := 0

	for _, err := range answers {
		switch {
		case err == nil:
		case hasCode(err, "changedMeanwhile"):
			refused++
		default:
			t.Errorf("a correction failed for another reason: %v", err)
		}
	}

	if refused != 1 {
		t.Errorf("two corrections of one version at once: %d refused, want one", refused)
	}
}

// Two corrections at once of different fields, sent with no version, keep
// both: a new description and new hours are both what the entry says after.
//
// The entry was read before the gate and written back whole, so the second
// correction put the first one's field back as it had been - the week grid
// changing the hours while the correction window changed the words.
func TestTwoCorrectionsAtOnceOfDifferentFieldsKeepBoth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	entry := bookedEntry(t, f)

	held := &heldEntryReads{TimesheetRepository: f.timesheetRepo, id: entry.ID, both: make(chan struct{})}
	entries := service.NewTimesheetApplicationService(held, f.userRepo, f.projectRepo, maxDailyHours)

	words, hours := "Workshop", 5.0

	var turn atomic.Int32

	answers := atOnce(func() error {
		change := command.UpdateTimesheetCommand{ID: entry.ID}

		if turn.Add(1) == 1 {
			change.Description = &words
		} else {
			change.DurationHours = &hours
		}

		_, err := entries.UpdateTimesheet(ctx, change)

		return err
	})

	for _, err := range answers {
		if err != nil {
			t.Fatalf("correct the entry: %v", err)
		}
	}

	kept, err := f.timesheetRepo.GetByID(ctx, entry.ID)
	if err != nil {
		t.Fatalf("read the entry: %v", err)
	}

	if kept.Description == nil || *kept.Description != words || kept.DurationHours != hours {
		t.Errorf("the entry says %q and %v hours, want %q and %v", said(kept.Description), kept.DurationHours, words, hours)
	}
}

// heldMove holds the first write that puts the entry on target until another
// write of it has landed, or a moment has passed - so a move that read the entry
// before a correction wrote it writes its copy last.
type heldMove struct {
	repository.TimesheetRepository

	target  uint
	held    atomic.Bool
	once    sync.Once
	written chan struct{}
}

func (r *heldMove) Update(ctx context.Context, entry *model.Timesheet) (*model.Timesheet, error) {
	if entry.ProjectID != nil && *entry.ProjectID == r.target && r.held.CompareAndSwap(false, true) {
		select {
		case <-r.written:
		case <-time.After(300 * time.Millisecond):
		}

		return r.TimesheetRepository.Update(ctx, entry)
	}

	updated, err := r.TimesheetRepository.Update(ctx, entry)

	r.once.Do(func() { close(r.written) })

	return updated, err
}

// An entry moved to another project while it is corrected keeps both: the
// project the move gave it and the words the correction gave it.
//
// The move read the entry, set the project and wrote it back whole, beside the
// correction doing the same, so whichever wrote second put the other's change
// back.
func TestAnEntryMovedWhileItIsCorrectedKeepsBoth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	entry := bookedEntry(t, f)

	other, err := f.projects.CreateProject(ctx, command.CreateProjectCommand{
		Name: "Elsewhere", StartDate: day(1), OwnerID: &f.userID,
	})
	if err != nil {
		t.Fatalf("create a second project: %v", err)
	}

	held := &heldEntryReads{TimesheetRepository: f.timesheetRepo, id: entry.ID, both: make(chan struct{})}
	move := &heldMove{TimesheetRepository: held, target: other.Result.ID, written: make(chan struct{})}
	entries := service.NewTimesheetApplicationService(move, f.userRepo, f.projectRepo, maxDailyHours)

	words := "Moved and corrected"

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := entries.TransferTimesheet(ctx, command.TransferTimesheetCommand{
				ID: entry.ID, ProjectID: other.Result.ID, ActorID: f.userID,
			})

			return err
		}

		_, err := entries.UpdateTimesheet(ctx, command.UpdateTimesheetCommand{ID: entry.ID, Description: &words})

		return err
	})

	for _, err := range answers {
		if err != nil {
			t.Fatalf("move or correct the entry: %v", err)
		}
	}

	kept, err := f.timesheetRepo.GetByID(ctx, entry.ID)
	if err != nil {
		t.Fatalf("read the entry: %v", err)
	}

	if kept.ProjectID == nil || *kept.ProjectID != other.Result.ID {
		t.Errorf("the entry is on project %v, want %d", kept.ProjectID, other.Result.ID)
	}

	if kept.Description == nil || *kept.Description != words {
		t.Errorf("the entry says %q, want %q", said(kept.Description), words)
	}
}

func queryOf(id uint) query.GetTimesheetQuery {
	return query.GetTimesheetQuery{ID: id}
}

// commonVersionOf is the entry's version as a reader is handed it.
func commonVersionOf(t *testing.T, f *fixture, id uint) string {
	t.Helper()

	read, err := f.timesheets.GetTimesheet(context.Background(), queryOf(id))
	if err != nil {
		t.Fatalf("read the entry: %v", err)
	}

	return read.Result.Version
}

// said is what a description says, the empty string for none.
func said(description *string) string {
	if description == nil {
		return ""
	}

	return *description
}

// namesUnreadable answers every read of one account with a failure that is not
// "not found", as a database that stops answering would.
type namesUnreadable struct {
	repository.UserRepository

	id uint
}

func (r *namesUnreadable) GetByID(ctx context.Context, id uint) (*model.User, error) {
	if id == r.id {
		return nil, errors.New("the database stopped answering")
	}

	return r.UserRepository.GetByID(ctx, id)
}

// A booking a manager makes for somebody, refused, has written nothing: the
// name the answer carries for the manager is read before the entry is.
//
// It was read after the write, so a read that failed answered an entry that
// stood as refused - and a stopwatch stopped that way kept running over the
// entry it had just booked, to book it again at the next stop.
func TestABookingRefusedForTheManagersNameHasWrittenNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	manager, err := f.users.CreateUser(ctx, command.CreateUserCommand{
		Name: "Mona", Email: "mona@example.com", Role: model.RoleManager,
	})
	if err != nil {
		t.Fatalf("create the manager: %v", err)
	}

	unreadable := &namesUnreadable{UserRepository: f.userRepo, id: manager.Result.ID}
	entries := service.NewTimesheetApplicationService(f.timesheetRepo, unreadable, f.projectRepo, maxDailyHours)

	_, err = entries.CreateTimesheet(ctx, command.CreateTimesheetCommand{
		UserID: f.userID, ProjectID: f.projectID, Date: day(9), DurationHours: 2,
		RecordedBy: manager.Result.ID,
	})

	if written := entriesOf(t, f); err != nil && written != 0 {
		t.Errorf("a booking answered %v left %d entry/entries written", err, written)
	}
}
