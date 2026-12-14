package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/timepulse/internal/domain/model"
)

type TimesheetFilter struct {
	UserID    uint
	ProjectID uint
	StartDate *time.Time
	EndDate   *time.Time

	// WithoutProject selects only the entries that have no project yet.
	// A zero ProjectID means "any project", so a separate flag is needed to
	// ask for the uncategorised ones.
	WithoutProject bool

	// Search keeps the entries whose description contains this text, whatever
	// its case; empty is no restriction. The text is matched as written - a
	// percent sign or an underscore in it is a character, not a wildcard.
	//
	// The case is folded by the database, and SQLite folds ASCII only: there "Ä"
	// does not find "ä". PostgreSQL and MySQL fold every letter.
	Search string

	// Limit is how many entries to return and Offset how many to skip first.
	//
	// Zero Limit means no bound, which is what every caller that totals or exports
	// wants: a report over a year has to read the year. It is the *listing* that
	// must not, and the bound is applied by whoever is answering a screen rather
	// than by every reader of this filter. Offset without Limit is meaningless and
	// is ignored.
	//
	// Both are only well defined because GetByFilter has always returned a stable
	// order, newest day first and ties broken by id. Paging an unordered query
	// shows one entry twice and hides another, and the two look identical from the
	// outside.
	Limit  uint
	Offset uint

	// Order is what the entries are listed by. Its zero value is the order every
	// reader that totals or exports has always had - the newest day first - and
	// ties go by id in the same direction, so a page is as well defined in any
	// order as in that one.
	Order TimesheetOrder
}

// TimesheetOrder is a listing's order: a column, and which way.
type TimesheetOrder struct {
	By        TimesheetColumn
	Ascending bool
}

// TimesheetColumn is what entries can be listed by. The zero value is the day.
type TimesheetColumn int

// The columns an entry listing can be ordered by.
const (
	ByDate TimesheetColumn = iota
	ByHours
	ByDescription
)

// OverWholeDays widens the range to the calendar days its ends fall on, and is
// what every repository must apply before comparing it to a stored date.
//
// An entry's date is a calendar day. It is written as midnight UTC and read back
// the same way, because "which day did you work" has no time of day in it and no
// zone either - the answer is 3 July whether it is read in Berlin or in Los
// Angeles.
//
// The ends of a range do not arrive that way. They are built from the reader's
// own clock, correctly: "this month" has to mean the month it is where the
// person is, and "the last thirty days" has to end on their today rather than
// the server's. So the range arrives as two instants carrying a zone, and it was
// compared straight against dates that carry none.
//
// East of UTC that happened to work. West of it, it silently dropped a day at
// each end: the first of the month in Los Angeles is 07:00 UTC, every entry
// stored for that day is midnight UTC, and midnight is before seven - so the
// first day of every month was missing from that person's balance, and the day
// after their today was in it. Nothing on screen looked wrong. The month simply
// started on the second.
//
// The calendar fields are read in the range's own location, which is the whole
// point: 1 July in Los Angeles is 1 July, and it is then expressed the way a
// stored date is.
func (f TimesheetFilter) OverWholeDays() TimesheetFilter {
	if f.StartDate != nil {
		start := model.CalendarDay(*f.StartDate)
		f.StartDate = &start
	}

	// The end is the last whole second of the last day, and both halves of that
	// are load-bearing. A whole second, because it is the one instant all three
	// dialects store exactly: PostgreSQL keeps a timestamp to the microsecond and
	// MySQL's DATETIME to the second, both round, and the last nanosecond rounded
	// up to midnight of the next day - which is where every entry of that day is
	// stored, so every range took in the day after it. And not the last day's
	// midnight, because entries recorded before the stored date lost its zone
	// carry the zone they were booked in, which west of UTC is hours later than
	// midnight; those always fall on a whole minute, so the last second misses
	// none of them.
	if f.EndDate != nil {
		end := model.CalendarDay(*f.EndDate).AddDate(0, 0, 1).Add(-time.Second)
		f.EndDate = &end
	}

	return f
}

// TimesheetRepository repository functions for timesheet
type TimesheetRepository interface {
	Save(ctx context.Context, timesheet *model.Timesheet) (*model.Timesheet, error)

	// SaveMany writes several entries as one change: either all of them land or
	// none do.
	//
	// For the spreadsheet import, which writes a whole file. Half a file in the
	// database is worse than none: nobody can tell which half, or which entries
	// came from it and which were already there.
	SaveMany(ctx context.Context, entries []*model.Timesheet) error

	// HoursByProject totals somebody's hours on each project they booked on, keyed
	// by the project; a user of zero totals everybody's, which is what a viewer of
	// zero - enforcement switched off - is shown everywhere else.
	HoursByProject(ctx context.Context, userID uint) (map[uint]float64, error)

	// HoursByDay totals the matching entries' hours on each day they were booked
	// on, keyed by the calendar day - model.CalendarDay of the stored date as it
	// is read back - and matched as CountByFilter matches, Limit and Offset ignored.
	//
	// Keyed by the calendar day rather than by the value in the column, because a
	// database that has been in use holds both shapes: every stopwatch entry
	// written before the booking day was corrected carries the zone it was
	// recorded in. West of UTC that reads back as a moment later on the same day,
	// and grouped by the raw value it would be a day of its own beside the same day
	// typed by hand, charging a full target to each.
	HoursByDay(ctx context.Context, filter TimesheetFilter) (map[time.Time]float64, error)

	// FirstDay is the earliest day somebody booked on, and false when they have
	// booked nothing yet: where a balance that runs from the beginning begins.
	FirstDay(ctx context.Context, userID uint) (time.Time, bool, error)

	GetByID(ctx context.Context, id uint) (*model.Timesheet, error)

	GetByFilter(ctx context.Context, filter TimesheetFilter) ([]*model.Timesheet, error)

	// CountByFilter is how many entries match, ignoring Limit and Offset.
	//
	// Separate from GetByFilter rather than derived from it, because the number a
	// page has to report is the size of the whole match and counting the rows that
	// came back would report the size of the page. Reading every row to count them
	// is the cost this exists to avoid.
	CountByFilter(ctx context.Context, filter TimesheetFilter) (uint, error)

	GetAll(ctx context.Context) ([]*model.Timesheet, error)

	// Update writes the corrected entry, and keeps what it said before as a
	// revision in the same change - where it says something else now.
	//
	// Here rather than in whoever corrects it, for the reason the repository
	// stamps when an entry was booked and corrected: an entry is corrected by the
	// form, by a transfer to another project, by the week grid and by a whole
	// selection at once, and every one of them gets its history without
	// remembering to.
	Update(ctx context.Context, timesheet *model.Timesheet) (*model.Timesheet, error)

	// Delete removes an entry, and its revisions with it.
	Delete(ctx context.Context, id uint) error

	// Revisions returns what an entry said before each correction, the most
	// recently replaced first.
	Revisions(ctx context.Context, timesheetID uint) ([]model.TimesheetRevision, error)
}
