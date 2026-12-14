package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// projectsUnreadable answers every project lookup the way a database does that
// has stopped answering.
type projectsUnreadable struct{ repository.ProjectRepository }

func (projectsUnreadable) GetByID(context.Context, uint) (*model.Project, error) {
	return nil, apperror.Internal(errors.New("connection refused"))
}

// A statement leaves out a project that is gone, as the calendar feed does. An
// entry can outlive its project - the service counts the entries and deletes in
// two statements, and nothing below it refuses on SQLite or MySQL, which enforce
// no foreign key here - and the statement answered the whole period with not
// found for it. Gone, it has no rate and no billable flag left to charge by.
func TestAStatementLeavesOutAProjectThatIsGone(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	kept := f.billableProject(t, "Consulting", true, ptr(100.0), "EUR")
	gone := f.billableProject(t, "Retired", true, ptr(100.0), "EUR")

	f.bookOn(t, kept, day(6), 2)
	f.bookOn(t, gone, day(7), 3)

	// Past the service, which refuses while the entry exists.
	if err := f.projectRepo.Delete(ctx, gone); err != nil {
		t.Fatalf("delete the project under its entry: %v", err)
	}

	statement, err := service.NewStatementService(f.timesheetRepo, f.projectRepo).
		Statement(ctx, f.userID, day(1), day(31))
	if err != nil {
		t.Fatalf("a project that is gone took the statement with it: %v", err)
	}

	if len(statement.Lines) != 1 || statement.Lines[0].ProjectID != kept {
		t.Errorf("lines %+v, want the one project still there", statement.Lines)
	}
}

// The statistics show a project that is gone without its name, and a project
// they could not read is an error rather than one more project without one: the
// difference the calendar feed makes, which the statistics did not, so a
// database that stopped answering drew a chart of projects nobody could name.
func TestTheStatisticsNameNoProjectTheyCouldNotRead(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	everything := domainservice.ProjectScope{}

	f.book(t, day(14), 2)

	if _, err := service.NewStatisticsService(f.timesheetRepo, projectsUnreadable{f.projectRepo}).
		Own(ctx, f.userID, day(13), day(19), everything); err == nil {
		t.Error("statistics over a project nobody could read answered without an error")
	}

	if err := f.projectRepo.Delete(ctx, f.projectID); err != nil {
		t.Fatalf("delete the project under its entry: %v", err)
	}

	stats, err := service.NewStatisticsService(f.timesheetRepo, f.projectRepo).
		Own(ctx, f.userID, day(13), day(19), everything)
	if err != nil {
		t.Fatalf("statistics over a project that is gone: %v", err)
	}

	if len(stats.Projects) != 1 || stats.Projects[0].Name != "" || stats.Projects[0].Hours != 2 {
		t.Errorf("projects %+v, want the two hours of the one that is gone, without a name", stats.Projects)
	}
}
