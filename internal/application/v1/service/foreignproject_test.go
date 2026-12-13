package service_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/service"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	domainservice "github.com/dennis-dko/timepulse/internal/domain/service"
	"github.com/dennis-dko/timepulse/internal/support/spreadsheet"
)

// leftOnAColleaguesProject books three hours of the fixture's account on a
// project a colleague owns, past the service, which refuses that pairing now -
// the entry an edit could make before it checked the pair, and which the
// migration splitting the shared projects left where it was. It returns the
// colleague's project.
func (f *fixture) leftOnAColleaguesProject(t *testing.T) uint {
	t.Helper()

	ctx := context.Background()

	colleague, err := f.users.CreateUser(ctx, command.CreateUserCommand{
		Name: "Colleague", Email: "colleague@example.com", Role: model.RoleUser,
	})
	if err != nil {
		t.Fatalf("seed the colleague: %v", err)
	}

	theirs, err := f.projects.CreateProject(ctx, command.CreateProjectCommand{
		Name: "Their private matter", StartDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		OwnerID: &colleague.Result.ID,
	})
	if err != nil {
		t.Fatalf("seed the colleague's project: %v", err)
	}

	if _, err := f.timesheetRepo.Save(ctx, &model.Timesheet{
		UserID: f.userID, ProjectID: &theirs.Result.ID, Date: day(14), DurationHours: 3,
	}); err != nil {
		t.Fatalf("leave an entry on the colleague's project: %v", err)
	}

	return theirs.Result.ID
}

// The statistics of somebody's own time name no project of somebody else's. An
// entry left on a colleague's project is the reader's own hours and still counts,
// but the project is one the API answers not-found for, and the calendar feed
// and the statement leave it out for that reason - while the statistics put its
// name on the chart.
func TestTheStatisticsNameNoProjectTheirOwnerMayNotSee(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	f.book(t, day(14), 2)
	theirs := f.leftOnAColleaguesProject(t)

	stats, err := service.NewStatisticsService(f.timesheetRepo, f.projectRepo).
		Own(ctx, f.userID, day(13), day(19), domainservice.ProjectScope{})
	if err != nil {
		t.Fatalf("statistics: %v", err)
	}

	found := false

	for _, total := range stats.Projects {
		if total.ProjectID == nil || *total.ProjectID != theirs {
			continue
		}

		found = true

		if total.Name != "" || total.Hours != 3 {
			t.Errorf("the colleague's project reads %q with %.2f hours, want its three hours and no name",
				total.Name, total.Hours)
		}
	}

	if !found {
		t.Errorf("projects %+v, want the three hours on the colleague's project still counted", stats.Projects)
	}
}

// An export of somebody's entries names no project of somebody else's either:
// the list the export is started from shows such a project by its number, as it
// shows one that is gone, and an export that saw more than that screen would be
// a way around it.
func TestAnExportNamesNoProjectTheEntriesOwnerMayNotSee(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	f.book(t, day(13), 2)
	f.leftOnAColleaguesProject(t)

	book, err := service.NewWorkbookService(f.timesheetRepo, f.userRepo, f.projectRepo, f.timesheets).
		Export(ctx, repository.TimesheetFilter{UserID: f.userID}, "en")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	rows, problems, err := spreadsheet.Read(bytes.NewReader(book))
	if err != nil || len(problems) != 0 {
		t.Fatalf("read the export back: %v %+v", err, problems)
	}

	if len(rows) != 2 {
		t.Fatalf("the export holds %d rows, want both entries", len(rows))
	}

	for _, row := range rows {
		switch row.Hours {
		case 2:
			if row.Project != "Website" {
				t.Errorf("the reader's own project is written %q, want its name", row.Project)
			}
		case 3:
			if row.Project != "" {
				t.Errorf("the colleague's project is written %q, want no name", row.Project)
			}
		}
	}
}
