package service_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/query"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// heldProjectReads holds every read of an owner's projects, or of all of them,
// until a second such read has come or a moment has passed, handing back what
// was there before it waited - so two writers at once each look for a free name
// among projects without the other's, the order in which both used to pass.
type heldProjectReads struct {
	repository.ProjectRepository

	reads atomic.Int32
	both  chan struct{}
}

func holdProjectReadsOf(f *fixture) *service.ProjectApplicationService {
	held := &heldProjectReads{ProjectRepository: f.projectRepo, both: make(chan struct{})}

	return service.NewProjectApplicationService(held, f.timesheetRepo, memory.NewTimerRepository())
}

func (r *heldProjectReads) GetAll(ctx context.Context) ([]*model.Project, error) {
	projects, err := r.ProjectRepository.GetAll(ctx)

	r.hold()

	return projects, err
}

func (r *heldProjectReads) GetByOwner(ctx context.Context, ownerID uint) ([]*model.Project, error) {
	projects, err := r.ProjectRepository.GetByOwner(ctx, ownerID)

	r.hold()

	return projects, err
}

func (r *heldProjectReads) hold() {
	if r.reads.Add(1) == 2 {
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}
}

// heldProjectCopies holds every read of one project the same way, so two
// changes at once each start from the project without the other's change.
type heldProjectCopies struct {
	heldProjectReads
}

func (r *heldProjectCopies) GetByID(ctx context.Context, id uint) (*model.Project, error) {
	project, err := r.ProjectRepository.GetByID(ctx, id)

	r.hold()

	return project, err
}

// projectsNamed counts the owner's projects of a name, compared as the service
// compares names.
func projectsNamed(t *testing.T, f *fixture, name string) int {
	t.Helper()

	all, err := f.projectRepo.GetAll(context.Background())
	if err != nil {
		t.Fatalf("read the projects: %v", err)
	}

	count := 0

	for _, project := range all {
		if project.OwnerID != nil && *project.OwnerID == f.userID &&
			strings.EqualFold(strings.TrimSpace(project.Name), name) {
			count++
		}
	}

	return count
}

// refusedForTheName counts the answers refused because the name was taken, and
// reports any other failure.
func refusedForTheName(t *testing.T, answers []error) int {
	t.Helper()

	refused := 0

	for _, err := range answers {
		switch {
		case err == nil:
		case hasCode(err, "projectNameTaken"):
			refused++
		default:
			t.Errorf("a write failed for another reason than the name: %v", err)
		}
	}

	return refused
}

// Two projects of one name created at once make one: the second is refused.
//
// The name was looked for among the projects as they stood when read, so each
// creation found it free without the other, and both were written - the two
// projects of one name the import cannot tell apart, which the name check exists
// to prevent.
func TestTwoProjectsOfOneNameAtOnceMakeOne(t *testing.T) {
	f := newFixture(t)
	projects := holdProjectReadsOf(f)

	answers := atOnce(func() error {
		_, err := projects.CreateProject(context.Background(), command.CreateProjectCommand{
			Name: "Alpha", StartDate: day(1), OwnerID: &f.userID,
		})

		return err
	})

	if refused := refusedForTheName(t, answers); refused != 1 {
		t.Errorf("two projects named Alpha at once: %d refused, want one", refused)
	}

	if count := projectsNamed(t, f, "Alpha"); count != 1 {
		t.Errorf("the owner has %d projects named Alpha, want one", count)
	}
}

// A project renamed to a name while another is created with it leaves one of
// that name.
func TestARenameAndACreationOfOneNameAtOnceLeaveOne(t *testing.T) {
	f := newFixture(t)
	projects := holdProjectReadsOf(f)
	name := "Beta"

	var turn atomic.Int32

	answers := atOnce(func() error {
		if turn.Add(1) == 1 {
			_, err := projects.UpdateProject(context.Background(), command.UpdateProjectCommand{
				ID: f.projectID, Name: &name, ActorID: f.userID,
			})

			return err
		}

		_, err := projects.CreateProject(context.Background(), command.CreateProjectCommand{
			Name: name, StartDate: day(1), OwnerID: &f.userID,
		})

		return err
	})

	if refused := refusedForTheName(t, answers); refused != 1 {
		t.Errorf("a rename and a creation to Beta at once: %d refused, want one", refused)
	}

	if count := projectsNamed(t, f, name); count != 1 {
		t.Errorf("the owner has %d projects named Beta, want one", count)
	}
}

// Two changes of one project at once keep both: a new description and a new
// budget, sent at the same moment, are both what the project says afterwards.
//
// Each change was made to the project as read before either had written, and
// the whole project was written back, so the second wrote the first one's field
// back as it had been.
func TestTwoChangesOfAProjectAtOnceKeepBoth(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	held := &heldProjectCopies{heldProjectReads{ProjectRepository: f.projectRepo, both: make(chan struct{})}}
	projects := service.NewProjectApplicationService(held, f.timesheetRepo, memory.NewTimerRepository())

	description := "Relaunch"
	budget := 40.0

	var turn atomic.Int32

	answers := atOnce(func() error {
		change := command.UpdateProjectCommand{ID: f.projectID, ActorID: f.userID}

		if turn.Add(1) == 1 {
			change.Description = &description
		} else {
			change.BudgetHours = &budget
		}

		_, err := projects.UpdateProject(ctx, change)

		return err
	})

	for _, err := range answers {
		if err != nil {
			t.Fatalf("change the project: %v", err)
		}
	}

	project, err := f.projectRepo.GetByID(ctx, f.projectID)
	if err != nil {
		t.Fatalf("read the project: %v", err)
	}

	if project.Description == nil || *project.Description != description {
		t.Errorf("the description is %v, want %q", project.Description, description)
	}

	if project.BudgetHours == nil || *project.BudgetHours != budget {
		t.Errorf("the budget is %v, want %v", project.BudgetHours, budget)
	}
}

// A change made to an older version of a project is refused, and the project
// keeps what the newer one says; sent with no version, it is made.
func TestAChangeMadeToAnOlderVersionOfTheProjectIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	opened, err := f.projects.GetProject(ctx, query.GetProjectQuery{ID: f.projectID, ViewerID: f.userID})
	if err != nil {
		t.Fatalf("open the project: %v", err)
	}

	name := "Relaunch"
	if _, err := f.projects.UpdateProject(ctx, command.UpdateProjectCommand{
		ID: f.projectID, ActorID: f.userID, Name: &name, Version: opened.Result.Version,
	}); err != nil {
		t.Fatalf("the first change: %v", err)
	}

	budget := 12.0
	_, err = f.projects.UpdateProject(ctx, command.UpdateProjectCommand{
		ID: f.projectID, ActorID: f.userID, BudgetHours: &budget, Version: opened.Result.Version,
	})
	if !hasCode(err, "changedMeanwhile") {
		t.Fatalf("a change of the version the first one replaced answered %v, want changedMeanwhile", err)
	}

	kept, err := f.projectRepo.GetByID(ctx, f.projectID)
	if err != nil {
		t.Fatalf("read the project: %v", err)
	}

	if kept.Name != name || kept.BudgetHours != nil {
		t.Errorf("after the refusal the project is %q with budget %v, want %q with none", kept.Name, kept.BudgetHours, name)
	}

	if _, err := f.projects.UpdateProject(ctx, command.UpdateProjectCommand{
		ID: f.projectID, ActorID: f.userID, BudgetHours: &budget,
	}); err != nil {
		t.Fatalf("the same change sent with no version: %v", err)
	}
}

// Two changes at once of one version of a project: one is made and the other
// refused.
func TestTwoChangesAtOnceOfOneVersionOfAProjectMakeOne(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)

	opened, err := f.projects.GetProject(ctx, query.GetProjectQuery{ID: f.projectID, ViewerID: f.userID})
	if err != nil {
		t.Fatalf("open the project: %v", err)
	}

	held := &heldProjectCopies{heldProjectReads{ProjectRepository: f.projectRepo, both: make(chan struct{})}}
	projects := service.NewProjectApplicationService(held, f.timesheetRepo, memory.NewTimerRepository())

	var turn atomic.Int32

	answers := atOnce(func() error {
		budget := 10.0
		if turn.Add(1) == 2 {
			budget = 20
		}

		_, err := projects.UpdateProject(ctx, command.UpdateProjectCommand{
			ID: f.projectID, ActorID: f.userID, BudgetHours: &budget, Version: opened.Result.Version,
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
			t.Errorf("a change failed for another reason: %v", err)
		}
	}

	if refused != 1 {
		t.Errorf("two changes of one version at once: %d refused, want one", refused)
	}
}
