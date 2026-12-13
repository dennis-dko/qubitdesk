package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/service"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/support/spreadsheet"
)

// A file names its projects, and two people may each keep a project of one name:
// the shared projects were split into one each that kept the name, and two
// colleagues keep "Internal" without asking each other. The import looked a name
// up among every account's projects, took the first that matched and refused the
// row when that one was somebody else's - so whoever's project of the name came
// second could not import a single hour onto their own.
func TestAnImportFindsTheImportersOwnProjectOfAName(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	colleague, err := f.users.CreateUser(ctx, command.CreateUserCommand{
		Name: "Colleague", Email: "colleague@example.com", Role: model.RoleUser,
	})
	if err != nil {
		t.Fatalf("seed the colleague: %v", err)
	}

	theirs, err := f.projects.CreateProject(ctx, command.CreateProjectCommand{
		Name: "website", StartDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		OwnerID: &colleague.Result.ID,
	})
	if err != nil {
		t.Fatalf("seed the colleague's project of the fixture's name: %v", err)
	}

	actor, err := f.userRepo.GetByID(ctx, colleague.Result.ID)
	if err != nil {
		t.Fatalf("read the colleague back: %v", err)
	}

	plan, err := service.NewWorkbookService(f.timesheetRepo, f.userRepo, f.projectRepo, f.timesheets).
		Plan(ctx, []spreadsheet.Row{{Number: 2, Date: day(13), Project: "Website", Hours: 2}},
			nil, actor, false, service.RowChoice{})
	if err != nil {
		t.Fatalf("plan: %v", err)
	}

	row := plan.Rows[0]

	if !row.Writable() || row.ProjectID == nil || *row.ProjectID != theirs.Result.ID {
		t.Errorf("the colleague's row naming their own project was planned as %+v, want it onto project %d",
			row, theirs.Result.ID)
	}
}
