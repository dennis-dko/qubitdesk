package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
	"github.com/dennis-dko/timepulse/internal/support/spreadsheet"
)

// WorkbookService moves time entries in and out as a spreadsheet.
//
// Export is the easy half. Import writes many rows from a file somebody assembled
// by hand, and two things follow from that.
//
// Every row goes through the rules the API enforces, by calling them rather than by
// restating them: the same validateTimesheet, the same daily budget, the same
// project visibility. An importer with its own idea of what is valid would be a
// second, quieter API - and the quiet one is the one nobody checks.
//
// And it is all or nothing. A file half-imported leaves somebody looking for which
// half, with no way to tell an entry that came from the file from one that was
// already there. So the plan is built first, complete, and only written if every
// row of it can be.
type WorkbookService struct {
	timesheets repository.TimesheetRepository
	users      repository.UserRepository
	projects   repository.ProjectRepository

	// The service that owns the rules, so they are called rather than copied.
	entries *TimesheetApplicationService
}

// NewWorkbookService checks imported entries through the timesheet service, so
// the importer keeps no rules of its own.
func NewWorkbookService(
	timesheets repository.TimesheetRepository,
	users repository.UserRepository,
	projects repository.ProjectRepository,
	entries *TimesheetApplicationService,
) *WorkbookService {
	return &WorkbookService{
		timesheets: timesheets, users: users, projects: projects, entries: entries,
	}
}

// Export writes the entries matching filter as a workbook.
//
// The filter is the caller's, already narrowed to what they may see: this does no
// scoping of its own, because doing it in two places is how the two come to
// disagree.
func (s *WorkbookService) Export(
	ctx context.Context,
	filter repository.TimesheetFilter,
	language string,
) ([]byte, error) {
	entries, err := s.timesheets.GetByFilter(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Oldest first, which is how a timesheet is read.
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Date.Equal(entries[j].Date) {
			return entries[i].ID < entries[j].ID
		}

		return entries[i].Date.Before(entries[j].Date)
	})

	names, err := s.userNames(ctx)
	if err != nil {
		return nil, err
	}

	projects, err := s.projectNames(ctx)
	if err != nil {
		return nil, err
	}

	rows := make([]spreadsheet.Row, 0, len(entries))

	for _, entry := range entries {
		row := spreadsheet.Row{
			Date:  entry.Date,
			User:  names[entry.UserID],
			Hours: entry.DurationHours,
		}

		if entry.HasProject() {
			row.Project = projects[*entry.ProjectID]
		}

		if entry.Description != nil {
			row.Description = *entry.Description
		}

		rows = append(rows, row)
	}

	// In the reader's language, the way the project and user exports already were.
	// This one called the untranslated writer, so a German screen produced a file
	// headed Date, User, Project, Hours - and the person who then edited it and
	// sent it back was the only one who could tell that the round trip still
	// worked, because the importer accepts both.
	return spreadsheet.WriteIn(language, rows)
}

// PlannedRow is one row of a file, as it would be written - or the reason it
// cannot be.
//
// Both are returned for every row, because the point of a preview is to show
// somebody the file they actually have: which rows are fine, which are not, and
// what is wrong with the ones that are not, all at once rather than one per
// attempt.
type PlannedRow struct {
	Number int

	Date        time.Time
	UserID      uint
	UserName    string
	ProjectID   *uint
	ProjectName string
	Hours       float64
	Description string

	// Problem is empty when the row can be written, and written in English
	// otherwise - which is what a log wants, and the fallback for a client that
	// cannot do better.
	Problem string

	// Code names which refusal it is and Values are what its sentence
	// interpolated, so the interface can say the same thing in the reader's
	// language.
	//
	// This was Problem alone, on the grounds that what is wrong with row 47 of
	// somebody's file is not a fixed set of reasons that code could translate.
	// It is - they are all written a few lines below - and the preview it lands in
	// puts every other column in the reader's language.
	Code   string
	Values []any

	// State is RowNew, or RowExists for an entry recorded already as the row
	// describes it; empty for a row whose person or project could not be found.
	State string

	// SameAs is the earlier row of the same file that says exactly what this one
	// says, and zero where no row does. Said rather than refused: an entry has no
	// name to be matched by, and two identical ones can be two meetings, so the
	// file may mean both - but somebody importing it should see that it says it
	// twice.
	SameAs int
}

// Writable reports whether this row would be written.
func (r PlannedRow) Writable() bool { return r.Problem == "" }

// ImportPlan is a whole file, understood.
type ImportPlan struct {
	Rows []PlannedRow

	// Writable and Rejected count the rows either way, so the interface can say
	// "62 of 64" without walking the list.
	Writable int
	Rejected int

	// choice is which rows the importer left out; see RowChoice.
	choice RowChoice
}

// fileState is what planning a file carries from one row to the next.
type fileState struct {
	// planned is the hours already planned per person and day, so the daily
	// ceiling counts the file against itself. Without it, forty rows of two hours
	// on one day would each be checked against a database that knows nothing of
	// the other thirty-nine, and the import would put through a day the API would
	// have refused one entry at a time. Only the rows to be written are added: a
	// row left out still learns whether it would fit, and takes no room.
	planned map[string]float64

	// firstOf is the first row of the file to say each entry, by entryKey, so a
	// later row saying it again can name it. Only rows that can be written are
	// counted: a row repeating one that was refused is judged on its own.
	firstOf map[string]int

	// recorded counts the entries already in the database by what they say, so
	// that a row saying the same is known for one - once for every entry it
	// matches, because two identical meetings in a day are two entries.
	recorded map[string]int

	choice RowChoice
}

// Plan works out what a file would do, without writing anything.
//
// actor is who is importing. mayWriteAll says whether they may book for other
// people; without it every row has to be their own, which is checked here rather
// than left to the write - a preview that promised rows the write would refuse
// would be worse than no preview. choice is which rows the importer left out,
// which decides what counts against a day's ceiling as well as what is written.
func (s *WorkbookService) Plan(
	ctx context.Context,
	rows []spreadsheet.Row,
	problems []spreadsheet.RowError,
	actor *model.User,
	mayWriteAll bool,
	choice RowChoice,
) (*ImportPlan, error) {
	if actor == nil {
		return nil, apperror.InvalidFields("actor")
	}

	plan := &ImportPlan{Rows: make([]PlannedRow, 0, len(rows)+len(problems)), choice: choice}

	// The rows the file itself could not be read for are part of the plan: they are
	// rows of somebody's file, and leaving them out would show a preview of 62 rows
	// for a file that has 64.
	for _, problem := range problems {
		plan.Rows = append(plan.Rows, PlannedRow{
			Number: problem.Number, Problem: problem.Reason,
			Code: problem.Code, Values: problem.Values,
		})
	}

	people, err := s.peopleByName(ctx)
	if err != nil {
		return nil, err
	}

	projects, err := s.projects.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	recorded, err := s.recordedEntries(ctx, rows, actor, people)
	if err != nil {
		return nil, err
	}

	state := &fileState{planned: map[string]float64{}, recorded: recorded, choice: choice, firstOf: map[string]int{}}

	for _, row := range rows {
		plan.Rows = append(plan.Rows,
			s.planRow(ctx, row, actor, mayWriteAll, people, projects, state))
	}

	// Back into the order the file has them in, so the preview reads like the file.
	sort.Slice(plan.Rows, func(i, j int) bool { return plan.Rows[i].Number < plan.Rows[j].Number })

	for _, row := range plan.Rows {
		if row.Writable() {
			plan.Writable++
		} else {
			plan.Rejected++
		}
	}

	return plan, nil
}

// planRow decides what one row would do.
func (s *WorkbookService) planRow(
	ctx context.Context,
	row spreadsheet.Row,
	actor *model.User,
	mayWriteAll bool,
	people map[string]*model.User,
	projects []*model.Project,
	state *fileState,
) PlannedRow {
	out := PlannedRow{
		Number: row.Number, Date: row.Date, Hours: row.Hours,
		Description: strings.TrimSpace(row.Description),
	}

	refuse := func(code, format string, a ...any) PlannedRow {
		out.Problem = fmt.Sprintf(format, a...)
		out.Code, out.Values = code, a

		return out
	}

	// A rule that already names itself keeps its own code and values rather than
	// being given new ones here: it is the same refusal the form gives, and the
	// interface has a sentence for it already.
	refuseAs := func(err error) PlannedRow {
		out.Problem = err.Error()

		var named *apperror.Error
		if !errors.As(err, &named) {
			return out
		}

		out.Code, out.Values = named.Code, named.Values

		// A refusal that names columns rather than giving a reason. Its English
		// wording is "invalid field(s): durationHours", which is a database column
		// in any language; the interface names each one the way the form above it
		// does, and this is what lets it.
		if out.Code == "" && len(named.Fields) > 0 {
			out.Code = "invalidFields"
			out.Values = make([]any, 0, len(named.Fields))

			for _, field := range named.Fields {
				out.Values = append(out.Values, field)
			}
		}

		return out
	}

	// Whose entry it is. Blank means the person importing, which is what makes a
	// file of one's own hours the simplest possible case.
	target := actor

	if name := strings.TrimSpace(row.User); name != "" {
		found, ok := people[strings.ToLower(name)]
		if !ok {
			return refuse("noSuchUser", "there is no user called %q", name)
		}

		target = found
	}

	out.UserID, out.UserName = target.ID, target.Name

	if target.ID != actor.ID && !mayWriteAll {
		return refuse("notYourTime",
			"you may only import your own time, and this row is %s's", target.Name)
	}

	// The project, by name, and only one this person may book against.
	if name := strings.TrimSpace(row.Project); name != "" {
		project := findProject(projects, name, target.ID)
		if project == nil {
			return refuse("noSuchProject", "there is no project called %q", name)
		}

		// The same condition the booking path applies: a finished project would
		// have its final figures moved by a late entry.
		if project.Status != model.ProjectStatusActive {
			return refuse("projectNotActive",
				"project %q is %s and no longer accepts time entries",
				project.Name, project.Status)
		}

		id := project.ID
		out.ProjectID, out.ProjectName = &id, project.Name
	}

	out.State = RowNew
	same := entryKey(target.ID, row.Date, out.ProjectID, row.Hours, out.Description)

	if state.recorded[same] > 0 {
		state.recorded[same]--
		out.State = RowExists
	}

	if first, twice := state.firstOf[same]; twice {
		out.SameAs = first
	}

	// The rules the API enforces, called rather than restated.
	description := descriptionOrNil(out.Description)

	if err := validateTimesheet(row.Date, row.Hours, description); err != nil {
		return refuseAs(err)
	}

	// The ceiling, counting what the file has already put on this day.
	key := fmt.Sprintf("%d|%s", target.ID, row.Date.Format(dayKey))

	if err := s.entries.checkDailyBudget(ctx, target.ID, row.Date,
		row.Hours+state.planned[key], 0); err != nil {
		return refuseAs(err)
	}

	if state.choice.keeps(row.Number) {
		state.planned[key] += row.Hours
	}

	if out.SameAs == 0 {
		state.firstOf[same] = row.Number
	}

	return out
}

// recordedEntries counts the entries already recorded for the people a file
// names, over the days it covers, by what each says - see entryKey.
//
// One read per person rather than one per row: a file is usually one person's
// month, and asking for each of its rows would ask for the same days again and
// again. A row naming nobody this installation knows is skipped here and refused
// by planRow.
func (s *WorkbookService) recordedEntries(
	ctx context.Context,
	rows []spreadsheet.Row,
	actor *model.User,
	people map[string]*model.User,
) (map[string]int, error) {
	type span struct{ from, to time.Time }

	spans := map[uint]*span{}

	for _, row := range rows {
		target := actor

		if name := strings.TrimSpace(row.User); name != "" {
			found, ok := people[strings.ToLower(name)]
			if !ok {
				continue
			}

			target = found
		}

		day := model.CalendarDay(row.Date)

		covered, ok := spans[target.ID]
		if !ok {
			spans[target.ID] = &span{from: day, to: day}

			continue
		}

		if day.Before(covered.from) {
			covered.from = day
		}

		if day.After(covered.to) {
			covered.to = day
		}
	}

	recorded := map[string]int{}

	for userID, covered := range spans {
		entries, err := s.timesheets.GetByFilter(ctx, repository.TimesheetFilter{
			UserID: userID, StartDate: &covered.from, EndDate: &covered.to,
		})
		if err != nil {
			return nil, err
		}

		for _, entry := range entries {
			description := ""
			if entry.Description != nil {
				description = strings.TrimSpace(*entry.Description)
			}

			recorded[entryKey(entry.UserID, entry.Date, entry.ProjectID, entry.DurationHours, description)]++
		}
	}

	return recorded, nil
}

// entryKey is what an entry says, as one string: whose it is, the day, the
// project, the hours to the hundredth a booking is made in, and the words. Two
// entries saying all of that are the same as far as anybody reading them can
// tell, which is what a row recording one of them again is.
func entryKey(userID uint, day time.Time, projectID *uint, hours float64, description string) string {
	project := uint(0)
	if projectID != nil {
		project = *projectID
	}

	return fmt.Sprintf("%d|%s|%d|%d|%s", userID, model.CalendarDay(day).Format(dayKey), project,
		int64(math.Round(hours*100)), description)
}

// Apply writes the rows of a plan that are to be written, or nothing at all.
//
// Refused outright if any of them cannot be written: see RowChoice for why a
// half-imported file is worse than a refused one, and for the rows a choice left
// out. The plan has to be the one Plan produced for this file - it carries the
// resolved ids, so nothing is looked up twice and the preview cannot describe one
// thing and the write do another.
func (s *WorkbookService) Apply(ctx context.Context, plan *ImportPlan) (int, error) {
	if plan == nil || len(plan.Rows) == 0 {
		return 0, apperror.Invalidf("there is nothing to import").WithCode("importEmpty")
	}

	err := refuseTheChosen(len(plan.Rows), func(yield func(number int, refused bool) bool) {
		for _, row := range plan.Rows {
			if !yield(row.Number, !row.Writable()) {
				return
			}
		}
	}, plan.choice)
	if err != nil {
		return 0, err
	}

	entries := make([]*model.Timesheet, 0, len(plan.Rows))

	for _, row := range plan.Rows {
		if !plan.choice.keeps(row.Number) {
			continue
		}

		entries = append(entries, &model.Timesheet{
			UserID:        row.UserID,
			ProjectID:     row.ProjectID,
			Date:          row.Date,
			DurationHours: row.Hours,
			Description:   descriptionOrNil(row.Description),
		})
	}

	// The plan was checked against the days as they stood when it was made, in a
	// step of its own, and a booking can have landed on one of them since. So the
	// daily limit is asked again under the gate the bookings take, for every day
	// of every account the file writes, and the file is written whole or not at
	// all.
	if err := s.writeWithinTheDailyLimit(ctx, entries); err != nil {
		return 0, err
	}

	// Counted as the booking counts them, after the write, through the timesheet
	// service's own recorder: the metric says its sum is what was recorded, and
	// these are written past the booking that would otherwise count them.
	for _, entry := range entries {
		s.entries.record(ctx, MetricHoursBooked, entry.DurationHours)
	}

	return len(entries), nil
}

// writeWithinTheDailyLimit writes entries in one transaction once every day
// they land on still has room for them, holding the accounts' booking gates
// from the check to the write.
func (s *WorkbookService) writeWithinTheDailyLimit(ctx context.Context, entries []*model.Timesheet) error {
	type accountDay struct {
		userID uint
		day    time.Time
	}

	hours := map[accountDay]float64{}
	accounts := make([]uint, 0, len(entries))

	for _, entry := range entries {
		hours[accountDay{entry.UserID, model.CalendarDay(entry.Date)}] += entry.DurationHours
		accounts = append(accounts, entry.UserID)
	}

	leave, err := s.entries.bookings.enterAll(ctx, accounts)
	if err != nil {
		return err
	}

	defer leave()

	// And whether each project still takes the hours, which the plan asked a
	// request ago: a project completed or deleted since holds the same gates
	// while it closes, so asked here the answer stands until the write.
	if err := s.requireProjectsStillOpen(ctx, entries); err != nil {
		return err
	}

	for at, total := range hours {
		if err := s.entries.checkDailyBudget(ctx, at.userID, at.day, total, 0); err != nil {
			return err
		}
	}

	// One transaction, so a connection lost half way through leaves the database
	// as it was rather than describing a file nobody has.
	return s.timesheets.SaveMany(ctx, entries)
}

// requireProjectsStillOpen asks of every account and project an import writes
// onto, once each, what a booking asks: that the project is there, the
// account's to book on, and still active.
func (s *WorkbookService) requireProjectsStillOpen(ctx context.Context, entries []*model.Timesheet) error {
	type pair struct{ userID, projectID uint }

	asked := map[pair]bool{}

	for _, entry := range entries {
		if !entry.HasProject() {
			continue
		}

		at := pair{entry.UserID, *entry.ProjectID}
		if asked[at] {
			continue
		}

		asked[at] = true

		if err := s.entries.requireUserAndProject(ctx, at.userID, at.projectID); err != nil {
			return err
		}
	}

	return nil
}

// descriptionOrNil keeps an empty description out of the column, so a row with
// nothing in it stores nothing rather than an empty string.
func descriptionOrNil(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// findProject resolves a name to the project of it the target owns,
// case-insensitively: a spreadsheet is typed by a person, and "shared work" is
// the same project as "Shared work".
//
// Among the target's own projects only. Two people may each keep a project of
// one name - the shared projects were split into one each that kept it - and a
// lookup among everybody's took the first and refused the row when that one was
// somebody else's, while the target's own stood behind it. A name only somebody
// else uses is answered as one nobody uses, worded the same, because whether it
// exists is not the importer's to learn: the answer they would get asking for
// the project directly.
func findProject(projects []*model.Project, name string, target uint) *model.Project {
	for _, project := range projects {
		if project.VisibleTo(target) && strings.EqualFold(project.Name, name) {
			return project
		}
	}

	return nil
}

// userNames maps ids to names, for the export.
func (s *WorkbookService) userNames(ctx context.Context) (map[uint]string, error) {
	people, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	names := make(map[uint]string, len(people))
	for _, person := range people {
		names[person.ID] = person.Name
	}

	return names, nil
}

// projectNames maps ids to names, for the export.
func (s *WorkbookService) projectNames(ctx context.Context) (map[uint]string, error) {
	projects, err := s.projects.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	names := make(map[uint]string, len(projects))
	for _, project := range projects {
		names[project.ID] = project.Name
	}

	return names, nil
}

// peopleByName indexes accounts by the two things a spreadsheet can name them by.
//
// Both, because a file exported from here carries names and a file assembled by
// hand usually carries mail addresses - and a name is not unique, so the address is
// what settles it when two people are called the same thing. Lower-cased, since
// neither is case-sensitive to a person.
func (s *WorkbookService) peopleByName(ctx context.Context) (map[string]*model.User, error) {
	people, err := s.users.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	index := make(map[string]*model.User, len(people)*2)

	for _, person := range people {
		// The address first and unconditionally: it is unique, so it can never be
		// the ambiguous one.
		index[strings.ToLower(person.Email)] = person
	}

	// Names second, and only where they are not already taken by an address and not
	// shared by two people. A name two accounts answer to is left out rather than
	// resolved to whichever came back first: importing somebody else's hours
	// against their colleague is not a mistake to make quietly.
	counts := map[string]int{}
	for _, person := range people {
		counts[strings.ToLower(person.Name)]++
	}

	for _, person := range people {
		key := strings.ToLower(person.Name)

		if counts[key] > 1 {
			continue
		}

		if _, taken := index[key]; !taken {
			index[key] = person
		}
	}

	return index, nil
}
