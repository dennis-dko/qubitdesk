package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
)

// threeBookingsOfEightHours is a day of eight hours on paper that a sum of
// doubles makes a hair under: 7.999999999999999.
var threeBookingsOfEightHours = []float64{0.1, 5.1, 2.8}

// Every sum the statistics show is settled before it leaves - the total, the
// days and the projects as much as the activities and the hours naming none,
// which were settled while the others went out as 7.999999999999999, into the
// API, the assistant's answer and the workbook's cells.
func TestTheStatisticsSettleEverySumTheyShow(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	for _, hours := range threeBookingsOfEightHours {
		f.book(t, day(14), hours)

		if _, err := f.timesheets.CreateTimesheet(ctx, command.CreateTimesheetCommand{
			UserID: f.userID, Date: day(15), DurationHours: hours,
		}); err != nil {
			t.Fatalf("book %.2fh without a project: %v", hours, err)
		}
	}

	stats, err := service.NewStatisticsService(f.timesheetRepo, f.projectRepo).
		Own(ctx, f.userID, day(13), day(19), domainservice.ProjectScope{})
	if err != nil {
		t.Fatalf("statistics: %v", err)
	}

	if stats.TotalHours != 16 {
		t.Errorf("the total reads %v, want 16", stats.TotalHours)
	}

	for _, d := range stats.Days {
		if (d.Date.Day() == 14 || d.Date.Day() == 15) && d.Hours != 8 {
			t.Errorf("the %d reads %v hours, want 8", d.Date.Day(), d.Hours)
		}
	}

	if len(stats.Projects) != 2 {
		t.Fatalf("%d project totals, want the project and the hours on none", len(stats.Projects))
	}

	for _, p := range stats.Projects {
		if p.Hours != 8 {
			t.Errorf("the project %q reads %v hours, want 8", p.Name, p.Hours)
		}
	}
}

// Both reports the domain totals settle what they total: the one about a
// person and the one about a project, each of which reached the screen and the
// API as 7.999999999999999 for a day of eight hours.
func TestTheReportsSettleTheirTotals(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	for _, hours := range threeBookingsOfEightHours {
		f.book(t, day(14), hours)
	}

	own, err := f.tsDomain.GenerateOwnTimeReport(ctx, domainservice.ProjectScope{}, day(13), day(19), f.userID)
	if err != nil {
		t.Fatalf("own report: %v", err)
	}

	if own != 8 {
		t.Errorf("the own report totals %v, want 8", own)
	}

	perUser, err := f.tsDomain.GenerateProjectTimeReport(ctx, f.projectID, day(13), day(19), f.userID, f.userID)
	if err != nil {
		t.Fatalf("project report: %v", err)
	}

	if perUser[f.userID] != 8 {
		t.Errorf("the project report totals %v, want 8", perUser[f.userID])
	}
}

// A project report holding everybody - authentication switched off - adds their
// settled hours up to a settled total, as the handler's own sum did not.
func TestAProjectReportOfEverybodyAddsUpToASettledTotal(t *testing.T) {
	if total := domainservice.ReportTotal(map[uint]float64{1: 0.1, 2: 0.2}); total != 0.3 {
		t.Errorf("two people's tenth and fifth come to %v, want 0.3", total)
	}
}
