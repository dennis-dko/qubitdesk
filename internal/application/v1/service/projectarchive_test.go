package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/service"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// completed takes the fixture's project to completed, the one status it may be
// archived from.
func (f *fixture) completed(t *testing.T) {
	t.Helper()

	status := model.ProjectStatusCompleted

	if _, err := f.projects.UpdateProject(context.Background(),
		command.UpdateProjectCommand{ID: f.projectID, ActorID: f.userID, Status: &status}); err != nil {
		t.Fatalf("complete the project: %v", err)
	}
}

// heldProjectWrites holds every write of a project until a second one has come
// or a moment has passed, as heldProjectCopies holds the reads - so of two
// changes at once that are not made one after the other, neither lands before
// the other has read the project it changes, and one of them is always lost
// rather than only when the scheduler happens to order them so.
type heldProjectWrites struct {
	*heldProjectCopies

	writes atomic.Int32
	both   chan struct{}
}

func (r *heldProjectWrites) Update(ctx context.Context, project *model.Project) (*model.Project, error) {
	if r.writes.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return r.heldProjectCopies.Update(ctx, project)
}

// An archive and a rename of one project at once keep both: the project is
// archived and carries the new name.
//
// The archive route read the project and wrote the whole row back outside the
// gate every other change of a project passes, so a rename that landed between
// its read and its write was written over - and both answered as done.
func TestAnArchiveAndARenameAtOnceKeepBoth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.completed(t)

	held := &heldProjectWrites{
		heldProjectCopies: &heldProjectCopies{heldProjectReads{ProjectRepository: f.projectRepo, both: make(chan struct{})}},
		both:              make(chan struct{}),
	}
	projects := service.NewProjectApplicationService(held, f.timesheetRepo, memory.NewTimerRepository())

	renamed := "Relaunch"

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := projects.ArchiveProject(ctx, command.ArchiveProjectCommand{ID: f.projectID, ActorID: f.userID})

			return err
		}

		_, err := projects.UpdateProject(ctx,
			command.UpdateProjectCommand{ID: f.projectID, ActorID: f.userID, Name: &renamed})

		return err
	})

	for _, err := range answers {
		if err != nil {
			t.Fatalf("archive and rename: %v", err)
		}
	}

	project, err := f.projectRepo.GetByID(ctx, f.projectID)
	if err != nil {
		t.Fatalf("read the project: %v", err)
	}

	if project.Name != renamed || project.Status != model.ProjectStatusArchived {
		t.Errorf("the project is %q and %q, want %q and %q",
			project.Name, project.Status, renamed, model.ProjectStatusArchived)
	}
}

// Time booked on a finished project is no reason to keep it out of the archive:
// a finished project has hours by definition, and refusing over them would make
// archiving impossible in practice.
func TestTimeBookedOnAProjectDoesNotStopItsArchiving(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	for range 2 {
		if _, err := f.timesheetRepo.Save(ctx, &model.Timesheet{
			UserID: f.userID, ProjectID: &f.projectID, DurationHours: 3,
			Date: time.Date(2026, 7, 6, 0, 0, 0, 0, time.UTC),
		}); err != nil {
			t.Fatalf("book on the project: %v", err)
		}
	}

	f.completed(t)

	result, err := f.projects.ArchiveProject(ctx, command.ArchiveProjectCommand{ID: f.projectID, ActorID: f.userID})
	if err != nil {
		t.Fatalf("archiving was refused over the hours booked on the project: %v", err)
	}

	if result.Result.Status != model.ProjectStatusArchived {
		t.Errorf("the project is %q, want %q", result.Result.Status, model.ProjectStatusArchived)
	}
}

// Archiving a project that is already in the archive changes nothing, as a
// status sent as it already is changes nothing - so a second press, or a request
// sent again after the first one's answer was lost, is not told that the project
// would first have to be completed.
func TestArchivingAnArchivedProjectChangesNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.completed(t)

	archive := command.ArchiveProjectCommand{ID: f.projectID, ActorID: f.userID}

	if _, err := f.projects.ArchiveProject(ctx, archive); err != nil {
		t.Fatalf("archive: %v", err)
	}

	result, err := f.projects.ArchiveProject(ctx, archive)
	if err != nil {
		t.Fatalf("archiving it again: %v", err)
	}

	if result.Result.Status != model.ProjectStatusArchived {
		t.Errorf("the project is %q, want %q", result.Result.Status, model.ProjectStatusArchived)
	}
}

// Archiving somebody else's project answers as one nobody holds does: archiving
// it would take their own project away from them, and a refusal would confirm
// that it exists.
func TestArchivingSomebodyElsesProjectIsNotFound(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.completed(t)

	colleague, err := f.users.CreateUser(ctx, command.CreateUserCommand{
		Name: "Colleague", Email: "colleague@example.com", Role: model.RoleUser,
	})
	if err != nil {
		t.Fatalf("seed the colleague: %v", err)
	}

	for _, id := range []uint{f.projectID, 9999} {
		_, err := f.projects.ArchiveProject(ctx, command.ArchiveProjectCommand{ID: id, ActorID: colleague.Result.ID})

		if apperror.KindOf(err) != apperror.KindNotFound {
			t.Errorf("project %d: got %v, want not found", id, err)
		}
	}

	project, err := f.projectRepo.GetByID(ctx, f.projectID)
	if err != nil {
		t.Fatalf("read the project: %v", err)
	}

	if project.Status != model.ProjectStatusCompleted {
		t.Errorf("the project is %q, want it still %q", project.Status, model.ProjectStatusCompleted)
	}
}
