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
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/spreadsheet"
)

// lifecycle is a project's three services wired as main wires them, over
// repositories a case can wrap.
type lifecycle struct {
	projects *service.ProjectApplicationService
	entries  *service.TimesheetApplicationService
	clocks   *service.TimerService
}

func wire(f *fixture, projects repository.ProjectRepository, entries repository.TimesheetRepository,
	timers repository.TimerRepository) lifecycle {
	booked := service.NewTimesheetApplicationService(entries, f.userRepo, projects, maxDailyHours)
	clocks := service.NewTimerService(timers, booked)

	return lifecycle{
		projects: service.NewProjectApplicationService(projects, entries, timers).WithGatesOf(clocks),
		entries:  booked,
		clocks:   clocks,
	}
}

// signal is a step one side waits for, closed once.
type signal struct {
	once sync.Once
	done chan struct{}
}

func newSignal() *signal { return &signal{done: make(chan struct{})} }

func (s *signal) give() { s.once.Do(func() { close(s.done) }) }

// wait waits for the step, or for a moment, so a side the gates keep out of the
// way goes on.
func (s *signal) wait() {
	select {
	case <-s.done:
	case <-time.After(300 * time.Millisecond):
	}
}

// entriesCountedBeforeABooking holds a deletion's count of a project's entries
// until a booking has been written, and says when one has.
type entriesCountedBeforeABooking struct {
	repository.TimesheetRepository

	booked *signal
}

func (r *entriesCountedBeforeABooking) CountByFilter(ctx context.Context, filter repository.TimesheetFilter) (uint, error) {
	count, err := r.TimesheetRepository.CountByFilter(ctx, filter)

	if filter.ProjectID != 0 {
		r.booked.wait()
	}

	return count, err
}

func (r *entriesCountedBeforeABooking) Save(ctx context.Context, entry *model.Timesheet) (*model.Timesheet, error) {
	saved, err := r.TimesheetRepository.Save(ctx, entry)

	r.booked.give()

	return saved, err
}

// A project deleted while an entry is booked onto it leaves no entry on a
// project that is gone: the deletion is refused for the entry, or the booking
// for the project.
//
// The deletion counted the project's entries and then deleted it, and a booking
// landing in between was counted as none.
func TestAProjectDeletedWhileItIsBookedOntoLeavesNoEntryWithoutIt(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	entries := &entriesCountedBeforeABooking{TimesheetRepository: f.timesheetRepo, booked: newSignal()}
	project := wire(f, f.projectRepo, entries, memory.NewTimerRepository())

	var turn atomic.Int32

	atOnce(func() error {
		if turn.Add(1) == 1 {
			return project.projects.DeleteProject(ctx, command.DeleteProjectCommand{ID: f.projectID, ActorID: f.userID})
		}

		_, err := project.entries.CreateTimesheet(ctx, command.CreateTimesheetCommand{
			UserID: f.userID, ProjectID: f.projectID, Date: day(9), DurationHours: 2,
		})

		return err
	})

	_, gone := f.projectRepo.GetByID(ctx, f.projectID)

	booked, err := f.timesheetRepo.CountByFilter(ctx, repository.TimesheetFilter{ProjectID: f.projectID})
	if err != nil {
		t.Fatalf("count the entries: %v", err)
	}

	if gone != nil && booked > 0 {
		t.Errorf("%d entry/entries stand on a project that was deleted", booked)
	}
}

// clockCountedBeforeAStart holds a deletion's count of the clocks running
// against a project until a clock has started, and says when one has.
type clockCountedBeforeAStart struct {
	repository.TimerRepository

	started *signal
}

func (r *clockCountedBeforeAStart) CountByProject(ctx context.Context, projectID uint) (int, error) {
	count, err := r.TimerRepository.CountByProject(ctx, projectID)

	r.started.wait()

	return count, err
}

func (r *clockCountedBeforeAStart) Start(ctx context.Context, timer *model.RunningTimer) error {
	err := r.TimerRepository.Start(ctx, timer)

	r.started.give()

	return err
}

// A project deleted while a clock is started against it leaves no clock on a
// project that is gone - the clock DeleteProject refuses to leave behind,
// because it can never be stopped.
func TestAProjectDeletedWhileAClockStartsOnItLeavesNoClockWithoutIt(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	timers := &clockCountedBeforeAStart{TimerRepository: memory.NewTimerRepository(), started: newSignal()}
	project := wire(f, f.projectRepo, f.timesheetRepo, timers)

	var turn atomic.Int32

	atOnce(func() error {
		if turn.Add(1) == 1 {
			return project.projects.DeleteProject(ctx, command.DeleteProjectCommand{ID: f.projectID, ActorID: f.userID})
		}

		_, err := project.clocks.Start(ctx, f.userID, &f.projectID, nil)

		return err
	})

	_, gone := f.projectRepo.GetByID(ctx, f.projectID)

	clock, err := timers.Get(ctx, f.userID)
	if err != nil {
		t.Fatalf("read the clock: %v", err)
	}

	if gone != nil && clock != nil && clock.ProjectID != nil && *clock.ProjectID == f.projectID {
		t.Error("a clock runs against a project that was deleted, and can never be stopped")
	}
}

// ordered writes down the order in which the project was completed and the
// entry written, and holds the booking's first read of the project until the
// completion has been written.
type ordered struct {
	repository.ProjectRepository

	order  []string
	mu     sync.Mutex
	read   *signal
	closed *signal
	first  atomic.Bool
}

func (r *ordered) note(step string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.order = append(r.order, step)
}

func (r *ordered) GetByID(ctx context.Context, id uint) (*model.Project, error) {
	project, err := r.ProjectRepository.GetByID(ctx, id)

	if r.first.CompareAndSwap(false, true) {
		r.read.give()
		r.closed.wait()
	}

	return project, err
}

func (r *ordered) Update(ctx context.Context, project *model.Project) (*model.Project, error) {
	updated, err := r.ProjectRepository.Update(ctx, project)

	r.note("completed")
	r.closed.give()

	return updated, err
}

type orderedEntries struct {
	repository.TimesheetRepository

	project *ordered
}

func (r *orderedEntries) Save(ctx context.Context, entry *model.Timesheet) (*model.Timesheet, error) {
	saved, err := r.TimesheetRepository.Save(ctx, entry)

	r.project.note("booked")

	return saved, err
}

// A booking made while its project is completed is written before the project
// closes or refused because it has: never onto a project that had stopped
// accepting hours by the time the entry was written.
func TestABookingMadeWhileItsProjectIsCompletedIsNotWrittenAfter(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	projects := &ordered{ProjectRepository: f.projectRepo, read: newSignal(), closed: newSignal()}
	entries := &orderedEntries{TimesheetRepository: f.timesheetRepo, project: projects}
	project := wire(f, projects, entries, memory.NewTimerRepository())

	completed := model.ProjectStatusCompleted

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := project.entries.CreateTimesheet(ctx, command.CreateTimesheetCommand{
				UserID: f.userID, ProjectID: f.projectID, Date: day(9), DurationHours: 2,
			})

			return err
		}

		projects.read.wait()

		_, err := project.projects.UpdateProject(ctx, command.UpdateProjectCommand{
			ID: f.projectID, ActorID: f.userID, Status: &completed,
		})

		return err
	})

	for _, err := range answers {
		if err != nil && !hasCode(err, "projectClosedForBooking") {
			t.Errorf("a booking or the completion failed for another reason: %v", err)
		}
	}

	if len(projects.order) == 2 && projects.order[0] == "completed" {
		t.Errorf("the entry was written after its project had been completed: %v", projects.order)
	}
}

// An import asks again when it writes whether each of its projects still takes
// hours: one completed after the file was planned is not written onto, and
// nothing of the file is.
//
// The plan asked, and the write asked only the daily limit again, so an import
// confirmed after its project had closed put its hours on it all the same.
func TestAnImportAsksAgainWhetherItsProjectsTakeHoursWhenItWrites(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	workbook := service.NewWorkbookService(f.timesheetRepo, f.userRepo, f.projectRepo, f.timesheets)

	plan := &service.ImportPlan{
		Rows:     []service.PlannedRow{{Number: 2, Date: day(9), UserID: f.userID, ProjectID: &f.projectID, Hours: 2}},
		Writable: 1,
	}

	completed := model.ProjectStatusCompleted
	if _, err := f.projects.UpdateProject(ctx, command.UpdateProjectCommand{
		ID: f.projectID, ActorID: f.userID, Status: &completed,
	}); err != nil {
		t.Fatalf("complete the project after the file was planned: %v", err)
	}

	if _, err := workbook.Apply(ctx, plan); !hasCode(err, "projectClosedForBooking") {
		t.Errorf("an import onto a project completed since its plan was answered %v, want it refused", err)
	}

	if n := entriesOf(t, f); n != 0 {
		t.Errorf("the completed project holds %d entries from the import, want none", n)
	}
}

// A row of a file naming a project that takes no more hours is refused in the
// plan, before anything is confirmed: the import's half of the rule a booking
// keeps, which its write then asks again.
func TestAnImportPlansNoHoursOntoAProjectThatTakesNone(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	completed := model.ProjectStatusCompleted
	if _, err := f.projects.UpdateProject(ctx, command.UpdateProjectCommand{
		ID: f.projectID, ActorID: f.userID, Status: &completed,
	}); err != nil {
		t.Fatalf("complete the project: %v", err)
	}

	actor, err := f.userRepo.GetByID(ctx, f.userID)
	if err != nil {
		t.Fatalf("read the account back: %v", err)
	}

	plan, err := service.NewWorkbookService(f.timesheetRepo, f.userRepo, f.projectRepo, f.timesheets).
		Plan(ctx, []spreadsheet.Row{{Number: 2, Date: day(9), Project: "Website", Hours: 2}},
			nil, actor, false, service.RowChoice{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	if row := plan.Rows[0]; row.Writable() || row.Code != "projectNotActive" {
		t.Errorf("a row onto a completed project was planned as %+v, want it refused as projectNotActive", row)
	}
}
