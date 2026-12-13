package service

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	domainservice "github.com/dennis-dko/timepulse/internal/domain/service"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// StatisticsService totals somebody's own recorded time, for charting it back to
// them.
//
// Its own service rather than a second use of the project report, and that is a
// decision worth recording. The report is keyed on a project id, needs
// reports:read - which is deliberately withheld from both default roles, so that
// only the built-in administrator can see what other people total up to - and
// cannot express "all projects" or "no project" at all.
//
// None of that fits "show me my own week". This is keyed on the caller and needs
// nothing beyond the permission to read their own entries, which everybody has.
type StatisticsService struct {
	timesheets repository.TimesheetRepository
	projects   repository.ProjectRepository
}

// NewStatisticsService reads hours and projects directly and totals only the
// caller's own; the type says why this is not the project report.
func NewStatisticsService(
	timesheets repository.TimesheetRepository,
	projects repository.ProjectRepository,
) *StatisticsService {
	return &StatisticsService{timesheets: timesheets, projects: projects}
}

// DayTotal is the hours recorded on one calendar day.
type DayTotal struct {
	Date  time.Time
	Hours float64
}

// ProjectTotal is the hours recorded against one project, or against none.
type ProjectTotal struct {
	// ProjectID is nil for the entries that have no project yet, which is a real
	// answer rather than a missing one: time can be booked first and categorised
	// later, and "not categorised" is worth seeing the size of.
	ProjectID *uint
	Name      string
	Hours     float64
}

// TagTotal is the hours of the entries that name one activity.
type TagTotal struct {
	Tag   string
	Hours float64
}

// OwnStatistics is what somebody's own recorded time adds up to.
type OwnStatistics struct {
	From time.Time
	To   time.Time

	TotalHours float64

	// Days carries every day in the range, including the ones with nothing on
	// them. A bar chart that silently omits empty days draws a week of solid work
	// out of three days and two gaps.
	Days []DayTotal

	Projects []ProjectTotal

	// Tags are the activities the descriptions name, most hours first. An entry
	// naming two counts towards both, so these add up to more than the total
	// wherever that happens - which is what "how long went on meetings" and "how
	// long went on reviews" each mean. UntaggedHours is what names none.
	Tags          []TagTotal
	UntaggedHours float64
}

// scopeOfStatistics narrows an answer to one project, or to the entries
// belonging to none.
//
// It exists because the evaluation screen draws these figures beside a table that
// totals one project: an unscoped day series next to a scoped total is two
// different numbers on one screen, both presented as the answer.
type scopeOfStatistics = domainservice.ProjectScope

// Own totals the caller's entries between two dates, inclusive at both ends,
// narrowed by scope to one project or to the entries belonging to none.
func (s *StatisticsService) Own(
	ctx context.Context,
	userID uint,
	from, to time.Time,
	scope scopeOfStatistics,
) (*OwnStatistics, error) {
	if userID == 0 {
		return nil, apperror.InvalidFields("userId")
	}

	if to.Before(from) {
		return nil, apperror.Invalidf("'to' must not be before 'from'").WithCode("rangeInverted")
	}

	if err := scope.RequireVisible(ctx, s.projects, userID); err != nil {
		return nil, err
	}

	entries, err := s.timesheets.GetByFilter(ctx, repository.TimesheetFilter{
		UserID:    userID,
		StartDate: &from,
		EndDate:   &to,
		// The same tri-state the report uses: a zero id means every project,
		// which is why "no project" needs a flag of its own rather than an id
		// nobody has.
		ProjectID:      scope.ProjectID,
		WithoutProject: scope.ProjectID == 0 && scope.Unassigned,
	})
	if err != nil {
		return nil, err
	}

	stats := &OwnStatistics{From: from, To: to}

	perDay := map[string]float64{}
	perProject := map[uint]float64{}

	perTag := map[string]float64{}

	var withoutProject float64

	for _, entry := range entries {
		stats.TotalHours += entry.DurationHours
		perDay[entry.Date.Format(dayKey)] += entry.DurationHours

		if entry.HasProject() {
			perProject[*entry.ProjectID] += entry.DurationHours
		} else {
			withoutProject += entry.DurationHours
		}

		var tags []string
		if entry.Description != nil {
			tags = model.Tags(*entry.Description)
		}

		if len(tags) == 0 {
			stats.UntaggedHours += entry.DurationHours
		}

		for _, tag := range tags {
			perTag[tag] += entry.DurationHours
		}
	}

	// Every sum settled before it leaves, the total and the days and projects as
	// much as the activities: they went out as 7.999999999999999 while these two
	// were settled, into the API, an assistant's answer and a workbook's cells.
	stats.TotalHours = model.SettledHours(stats.TotalHours)
	stats.Days = everyDayInRange(from, to, perDay)
	stats.Tags = tagTotals(perTag)
	stats.UntaggedHours = model.SettledHours(stats.UntaggedHours)

	names, err := domainservice.ProjectNames(ctx, s.projects, userID, entries)
	if err != nil {
		return nil, err
	}

	stats.Projects = projectTotals(perProject, withoutProject, names)

	return stats, nil
}

// tagTotals orders the activities by their hours, most first, and by name where
// two are level, so the order does not change between two asks.
func tagTotals(perTag map[string]float64) []TagTotal {
	totals := make([]TagTotal, 0, len(perTag))
	for tag, hours := range perTag {
		totals = append(totals, TagTotal{Tag: tag, Hours: model.SettledHours(hours)})
	}

	slices.SortFunc(totals, func(a, b TagTotal) int {
		return cmp.Or(cmp.Compare(b.Hours, a.Hours), strings.Compare(a.Tag, b.Tag))
	})

	return totals
}

// dayKey is the format the day totals are keyed by, which is also how a date
// reaches the wire.
const dayKey = "2006-01-02"

// everyDayInRange fills the gaps.
//
// A chart drawn only from the days that have entries shows three bars where a week
// had three working days and four empty ones - which reads as a full week.
func everyDayInRange(from, to time.Time, totals map[string]float64) []DayTotal {
	days := make([]DayTotal, 0, len(totals)+1)

	// Midnight in the range's own location, so adding a day cannot land on the
	// same day twice across a daylight-saving change. startOfDay is that rule,
	// and deliberately not model.CalendarDay - see the comment there.
	day := startOfDay(from)
	last := startOfDay(to)

	for !day.After(last) {
		days = append(days, DayTotal{Date: day, Hours: model.SettledHours(totals[day.Format(dayKey)])})
		day = day.AddDate(0, 0, 1)
	}

	return days
}

// projectTotals puts the names to the totals, and the uncategorised hours last.
//
// A project names lacks - gone since, or somebody else's - still counts: its
// hours are the reader's own, so they are shown without a name rather than
// dropped.
func projectTotals(perProject map[uint]float64, withoutProject float64, names map[uint]string) []ProjectTotal {
	totals := make([]ProjectTotal, 0, len(perProject)+1)

	for id, hours := range perProject {
		projectID := id
		totals = append(totals, ProjectTotal{ProjectID: &projectID, Name: names[id], Hours: model.SettledHours(hours)})
	}

	// Most hours first, which is the order somebody reads a chart in.
	sort.Slice(totals, func(i, j int) bool { return totals[i].Hours > totals[j].Hours })

	// Last on purpose: it is a bucket rather than a project, and it belongs at the
	// end of the list however large it is.
	if withoutProject > 0 {
		totals = append(totals, ProjectTotal{Hours: model.SettledHours(withoutProject)})
	}

	return totals
}
