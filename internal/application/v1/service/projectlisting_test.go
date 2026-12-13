package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/query"
	"github.com/dennis-dko/timepulse/internal/application/v1/service"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	"github.com/dennis-dko/timepulse/internal/infrastructure/persistence/memory"
)

// everyProjectRefused answers a read of every account's projects with an error,
// and every other read as the store underneath does.
type everyProjectRefused struct{ repository.ProjectRepository }

func (everyProjectRefused) GetAll(context.Context) ([]*model.Project, error) {
	return nil, errors.New("read every account's projects")
}

// A list of somebody's own projects, and the check that a name is free among
// them, read that person's projects and not the installation's. Both read every
// project of every account and kept the few that were the caller's: measured on
// SQLite with 1,000 accounts of 20 projects each, 36.5 ms a call against 0.08 ms
// for the same rows through the index on owner_id - and the list is read again
// after every change anybody makes on the screen.
func TestOnesOwnProjectsAreReadWithoutEverybodyElses(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	projects := service.NewProjectApplicationService(
		everyProjectRefused{f.projectRepo}, f.timesheetRepo, memory.NewTimerRepository())

	listed, err := projects.ListProjects(ctx, query.ListProjectsQuery{ViewerID: f.userID})
	if err != nil {
		t.Fatalf("listing one's own projects: %v", err)
	}

	if len(listed.Result) != 1 || listed.Result[0].ID != f.projectID {
		t.Errorf("listed %+v, want the fixture's one project", listed.Result)
	}

	if _, err := projects.CreateProject(ctx, command.CreateProjectCommand{
		Name: "Second", StartDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), OwnerID: &f.userID,
	}); err != nil {
		t.Errorf("creating a project of one's own: %v", err)
	}
}
