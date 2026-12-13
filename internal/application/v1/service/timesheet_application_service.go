package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/timepulse/internal/application/v1/command"
	"github.com/dennis-dko/timepulse/internal/application/v1/common"
	"github.com/dennis-dko/timepulse/internal/application/v1/query"
	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	domainservice "github.com/dennis-dko/timepulse/internal/domain/service"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// TimesheetService is what the time entry handler may do with bookings. The
// rules about hours are applied behind it, not in the handler: the floor, the
// daily cap, and that only an active project accepts a booking.
type TimesheetService interface {
	CreateTimesheet(ctx context.Context, cmd command.CreateTimesheetCommand) (*command.CreateTimesheetCommandResult, error)
	GetTimesheet(ctx context.Context, q query.GetTimesheetQuery) (*query.GetTimesheetQueryResult, error)
	ListTimesheets(ctx context.Context, q query.ListTimesheetsQuery) (*query.ListTimesheetsQueryResult, error)
	UpdateTimesheet(ctx context.Context, cmd command.UpdateTimesheetCommand) (*command.UpdateTimesheetCommandResult, error)
	TransferTimesheet(ctx context.Context, cmd command.TransferTimesheetCommand) (*model.Timesheet, error)
	DeleteTimesheet(ctx context.Context, cmd command.DeleteTimesheetCommand) error
	CopyWeek(ctx context.Context, userID uint, from, to time.Time) (*WeekCopy, error)
	Revisions(ctx context.Context, id uint) (*EntryHistory, error)
}

// TimesheetApplicationService is the TimesheetService the application runs
// with, and where the rules about hours are kept.
type TimesheetApplicationService struct {
	timesheetRepository repository.TimesheetRepository
	userRepository      repository.UserRepository
	projectRepository   repository.ProjectRepository

	// maxDailyHours caps what one user may book on a single day. It is the
	// value the environment configured; limits, when attached, may override it
	// with what an administrator set from the Settings screen.
	maxDailyHours float64
	limits        *LimitsProvider

	// bookings keeps what writes an account's entries to one at a time, from
	// the rules read to the entry written. The daily limit and the refusal of
	// a twin are answered from the day's entries as they stood when read, so
	// two bookings at once each passed against a day without the other: two
	// six-hour bookings stood on a day limited to ten, and two copies of last
	// week put every entry in twice.
	bookings accountGates

	metrics
}

// NewTimesheetApplicationService takes maxDailyHours, the daily cap the
// environment configured; WithLimits lets the Settings screen override it.
func NewTimesheetApplicationService(
	timesheetRepo repository.TimesheetRepository,
	userRepo repository.UserRepository,
	projectRepo repository.ProjectRepository,
	maxDailyHours float64,
) *TimesheetApplicationService {
	return &TimesheetApplicationService{
		timesheetRepository: timesheetRepo,
		userRepository:      userRepo,
		projectRepository:   projectRepo,
		maxDailyHours:       maxDailyHours,
	}
}

var _ TimesheetService = (*TimesheetApplicationService)(nil)

// CreateTimesheet processes the command to create a time entry
func (s *TimesheetApplicationService) CreateTimesheet(
	ctx context.Context,
	cmd command.CreateTimesheetCommand,
) (*command.CreateTimesheetCommandResult, error) {
	if err := validateTimesheet(cmd.Date, cmd.DurationHours, cmd.Description); err != nil {
		return nil, err
	}

	leave, err := s.bookings.enter(ctx, cmd.UserID)
	if err != nil {
		return nil, err
	}

	defer leave()

	// Inside the gate, which a project's completion and deletion hold as well
	// (ProjectApplicationService.WithGatesOf): asked before it, the project could
	// close or go between the question and the entry.
	if err := s.requireUserAndProject(ctx, cmd.UserID, cmd.ProjectID); err != nil {
		return nil, err
	}

	if err := s.checkDailyBudget(ctx, cmd.UserID, cmd.Date, cmd.DurationHours, 0); err != nil {
		return nil, err
	}

	if cmd.RefuseTwin {
		if err := s.refuseTwin(ctx, cmd); err != nil {
			return nil, err
		}
	}

	recordedBy := otherThan(cmd.RecordedBy, cmd.UserID)

	names, err := s.namesOf(ctx, idsOf(recordedBy)...)
	if err != nil {
		return nil, err
	}

	createdTimesheet, err := s.timesheetRepository.Save(ctx, &model.Timesheet{
		UserID:        cmd.UserID,
		ProjectID:     normalizeProjectID(cmd.ProjectID),
		Date:          cmd.Date,
		DurationHours: cmd.DurationHours,
		Description:   cmd.Description,
		RecordedBy:    recordedBy,
	})
	if err != nil {
		return nil, err
	}

	// After the write, so the number counts hours that are actually recorded
	// rather than hours somebody tried to record.
	s.record(ctx, MetricHoursBooked, createdTimesheet.DurationHours)

	result := common.NewTimesheetResultFromModel(createdTimesheet)[0]

	nameFrom(names, result)

	return &command.CreateTimesheetCommandResult{Result: result}, nil
}

// refuseTwin answers a booking whose day already holds the same project, hours and
// description, for the interface to ask about: the maintainer asked on 2026-12-02
// for nothing to be booked twice by accident, and two equal hours on one day can
// also be true.
func (s *TimesheetApplicationService) refuseTwin(ctx context.Context, cmd command.CreateTimesheetCommand) error {
	day := cmd.Date

	booked, err := s.timesheetRepository.GetByFilter(ctx, repository.TimesheetFilter{
		UserID: cmd.UserID, StartDate: &day, EndDate: &day,
	})
	if err != nil {
		return err
	}

	project := normalizeProjectID(cmd.ProjectID)

	for _, entry := range booked {
		if samePointee(entry.ProjectID, project) && entry.DurationHours == cmd.DurationHours &&
			describedAs(entry.Description) == describedAs(cmd.Description) {
			return apperror.Conflictf("the same entry is already booked on %s", day.Format(time.DateOnly)).
				WithCode("entryExists", day.Format(time.DateOnly))
		}
	}

	return nil
}

// describedAs is a description as two entries are compared by: none and an empty
// one alike, and the spaces round it not counted.
func describedAs(description *string) string {
	if description == nil {
		return ""
	}

	return strings.TrimSpace(*description)
}

// GetTimesheet processes the query to get a time entry
func (s *TimesheetApplicationService) GetTimesheet(
	ctx context.Context,
	q query.GetTimesheetQuery,
) (*query.GetTimesheetQueryResult, error) {
	if q.ID == 0 {
		return nil, apperror.InvalidFields("id")
	}

	timesheet, err := s.timesheetRepository.GetByID(ctx, q.ID)
	if err != nil {
		return nil, err
	}

	result := common.NewTimesheetResultFromModel(timesheet)[0]

	return &query.GetTimesheetQueryResult{Result: result}, s.nameWhoActed(ctx, result)
}

// ListTimesheets processes the query to get all time entries matching a filter
func (s *TimesheetApplicationService) ListTimesheets(
	ctx context.Context,
	q query.ListTimesheetsQuery,
) (*query.ListTimesheetsQueryResult, error) {
	filter := repository.TimesheetFilter{
		UserID:         q.UserID,
		ProjectID:      q.ProjectID,
		WithoutProject: q.WithoutProject,
		Search:         q.Search,
		StartDate:      q.StartDate,
		EndDate:        q.EndDate,
		Limit:          q.Limit,
		Offset:         q.Offset,
		Order:          q.Order,
	}

	timesheets, err := s.timesheetRepository.GetByFilter(ctx, filter)
	if err != nil {
		return nil, err
	}

	// Counted rather than measured. len() was the total for as long as the query
	// had no bound, and the moment one arrived it would have become the size of the
	// page - so a client on page one of nine would have been told there were as
	// many entries as it could already see.
	total, err := s.timesheetRepository.CountByFilter(ctx, filter)
	if err != nil {
		return nil, err
	}

	results := common.NewTimesheetResultFromModel(timesheets...)

	return &query.ListTimesheetsQueryResult{Result: results, TotalCount: total}, s.nameWhoActed(ctx, results...)
}

// UpdateTimesheet processes the command to update a time entry
func (s *TimesheetApplicationService) UpdateTimesheet(
	ctx context.Context,
	cmd command.UpdateTimesheetCommand,
) (*command.UpdateTimesheetCommandResult, error) {
	if cmd.ID == 0 {
		return nil, apperror.InvalidFields("id")
	}

	leave, existingTimesheet, err := s.enterEntry(ctx, cmd.ID, cmd.UserID)
	if err != nil {
		return nil, err
	}

	defer leave()

	if cmd.Owner != 0 && existingTimesheet.UserID != cmd.Owner {
		return nil, common.ChangedMeanwhile()
	}

	if err := common.RequireUnchanged(cmd.Version, common.TimesheetVersion(existingTimesheet)); err != nil {
		return nil, err
	}

	// As it stands, so the checks below can tell an edit that moves the entry from
	// one that leaves it where it is.
	owner, before := existingTimesheet.UserID, existingTimesheet.ProjectID

	if cmd.UserID != nil {
		if _, err := s.userRepository.GetByID(ctx, *cmd.UserID); err != nil {
			return nil, err
		}

		existingTimesheet.UserID = *cmd.UserID
	}

	// Whether this edit moves the entry, and where to. Applied below rather than
	// here, because the check that follows needs the owner to have settled first.
	movedOwner := cmd.UserID != nil && *cmd.UserID != owner

	if cmd.ProjectID != nil {
		// 0 is how a client asks to remove the assignment again, which is what
		// makes an entry uncategorised.
		existingTimesheet.ProjectID = normalizeProjectID(*cmd.ProjectID)
	}

	// The same pairing check booking goes through, for the same reasons: the
	// project has to exist, be one this person may see at all, and still accept
	// hours. Editing checked only that it existed, so an edit could put hours into
	// a colleague's private category - a project the API refuses even to admit
	// exists - or onto one that had been completed, both of which the booking form
	// refuses.
	//
	// Only when something actually moves. An entry already sitting on a completed
	// project has to stay editable: the rule is about moving hours onto a closed
	// project, not about fixing a typo in the description of one. A changed owner
	// counts as a move too, because visibility is a fact about the pair.
	movedProject := cmd.ProjectID != nil &&
		!sameProject(existingTimesheet.ProjectID, before)

	if (movedOwner || movedProject) && existingTimesheet.HasProject() {
		err = s.requireUserAndProject(ctx, existingTimesheet.UserID, *existingTimesheet.ProjectID)
		if err != nil {
			return nil, err
		}
	}

	if cmd.Date != nil {
		existingTimesheet.Date = *cmd.Date
	}

	if cmd.DurationHours != nil {
		existingTimesheet.DurationHours = *cmd.DurationHours
	}

	if cmd.Description != nil {
		existingTimesheet.Description = cmd.Description
	}

	err = validateTimesheet(existingTimesheet.Date, existingTimesheet.DurationHours,
		existingTimesheet.Description)
	if err != nil {
		return nil, err
	}

	err = s.checkDailyBudget(ctx, existingTimesheet.UserID, existingTimesheet.Date,
		existingTimesheet.DurationHours, existingTimesheet.ID)
	if err != nil {
		return nil, err
	}

	existingTimesheet.UpdatedBy = otherThan(cmd.UpdatedBy, existingTimesheet.UserID)

	names, err := s.namesOf(ctx, idsOf(existingTimesheet.RecordedBy, existingTimesheet.UpdatedBy)...)
	if err != nil {
		return nil, err
	}

	updatedTimesheet, err := s.timesheetRepository.Update(ctx, existingTimesheet)
	if err != nil {
		return nil, err
	}

	result := common.NewTimesheetResultFromModel(updatedTimesheet)[0]

	nameFrom(names, result)

	return &command.UpdateTimesheetCommandResult{Result: result}, nil
}

// TransferTimesheet moves an entry to another project, behind the same gate as
// a correction. The move reads the entry and writes it back whole, so beside a
// correction doing the same, whichever wrote second put the other's change back.
func (s *TimesheetApplicationService) TransferTimesheet(
	ctx context.Context,
	cmd command.TransferTimesheetCommand,
) (*model.Timesheet, error) {
	leave, entry, err := s.enterEntry(ctx, cmd.ID, nil)
	if err != nil {
		return nil, err
	}

	defer leave()

	if cmd.Owner != 0 && entry.UserID != cmd.Owner {
		return nil, common.ChangedMeanwhile()
	}

	return domainservice.NewTimesheetDomainService(s.timesheetRepository, s.projectRepository).
		TransferTimesheetToProject(ctx, cmd.ID, cmd.ProjectID, cmd.ActorID)
}

// enterEntry holds the booking gate of the account an entry belongs to, and of
// the one it is being moved to if any, and reads the entry inside them. What a
// change writes is this copy with the change on it, so a copy read before
// another change landed would write that change back. An entry that became
// another account's while this waited is refused as changedMeanwhile: its gate
// is not the one held.
func (s *TimesheetApplicationService) enterEntry(
	ctx context.Context,
	id uint,
	movingTo *uint,
) (leave func(), entry *model.Timesheet, err error) {
	first, err := s.timesheetRepository.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}

	accounts := []uint{first.UserID}
	if movingTo != nil {
		accounts = append(accounts, *movingTo)
	}

	leave, err = s.bookings.enterAll(ctx, accounts)
	if err != nil {
		return nil, nil, err
	}

	entry, err = s.timesheetRepository.GetByID(ctx, id)
	if err == nil && entry.UserID != first.UserID {
		err = common.ChangedMeanwhile()
	}

	if err != nil {
		leave()

		return nil, nil, err
	}

	return leave, entry, nil
}

// DeleteTimesheet processes the command to delete a time entry
func (s *TimesheetApplicationService) DeleteTimesheet(ctx context.Context, cmd command.DeleteTimesheetCommand) error {
	if cmd.ID == 0 {
		return apperror.InvalidFields("id")
	}

	// Read first, so a delete of something that is not there answers "not found"
	// rather than reporting success for a row nobody had.
	if _, err := s.timesheetRepository.GetByID(ctx, cmd.ID); err != nil {
		return err
	}

	return s.timesheetRepository.Delete(ctx, cmd.ID)
}

// EntryHistory is what an entry said before each correction, with whose entry it
// is - which the caller checks before showing it, as it checks before showing the
// entry itself.
type EntryHistory struct {
	OwnerID   uint
	Revisions []model.TimesheetRevision

	// Names are the names of the managers whose corrections replaced versions, as
	// they are called now.
	Names map[uint]string
}

// Revisions returns an entry's history, the most recently replaced version first.
func (s *TimesheetApplicationService) Revisions(ctx context.Context, id uint) (*EntryHistory, error) {
	entry, err := s.timesheetRepository.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	revisions, err := s.timesheetRepository.Revisions(ctx, id)
	if err != nil {
		return nil, err
	}

	var replacers []uint

	for _, revision := range revisions {
		if revision.ReplacedBy != nil {
			replacers = append(replacers, *revision.ReplacedBy)
		}
	}

	names, err := s.namesOf(ctx, replacers...)
	if err != nil {
		return nil, err
	}

	return &EntryHistory{OwnerID: entry.UserID, Revisions: revisions, Names: names}, nil
}

// requireUserAndProject validates the booking target. The project is optional:
// hours may be recorded without one and categorised later.
func (s *TimesheetApplicationService) requireUserAndProject(ctx context.Context, userID, projectID uint) error {
	if _, err := s.userRepository.GetByID(ctx, userID); err != nil {
		return err
	}

	if projectID == 0 {
		return nil
	}

	project, err := s.projectRepository.GetByID(ctx, projectID)
	if err != nil {
		return err
	}

	// A private project is one person's own category. Reporting it as "not
	// found" rather than "forbidden" keeps its existence private.
	if !project.VisibleTo(userID) {
		return apperror.NotFound("project", strconv.FormatUint(uint64(projectID), 10))
	}

	return domainservice.RequireBookable(project)
}

// sameProject reports whether two optional project assignments are the same one,
// counting "no project" as equal to itself.
func sameProject(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

// normalizeProjectID turns the "no project" sentinel into a nil pointer, so
// the absence is stored as NULL rather than as a dangling foreign key.
func normalizeProjectID(projectID uint) *uint {
	if projectID == 0 {
		return nil
	}

	return &projectID
}

// checkDailyBudget rejects a booking that would push the user over the daily
// cap. excludeID skips one entry so an update does not count itself twice.
func (s *TimesheetApplicationService) checkDailyBudget(
	ctx context.Context,
	userID uint,
	day time.Time,
	hours float64,
	excludeID uint,
) error {
	limit, err := s.dailyLimitFor(ctx, userID)
	if err != nil {
		return err
	}

	if limit <= 0 {
		return nil
	}

	// One day, from it to itself: a filter is a range of days, and where a day
	// ends is decided once, by OverWholeDays, rather than here as well.
	from := startOfDay(day)

	sameDay, filterErr := s.timesheetRepository.GetByFilter(ctx, repository.TimesheetFilter{
		UserID:    userID,
		StartDate: &from,
		EndDate:   &from,
	})
	if filterErr != nil {
		return filterErr
	}

	total := hours

	for _, entry := range sameDay {
		if entry.ID == excludeID {
			continue
		}

		total += entry.DurationHours
	}

	// Compared with room for what the addition itself introduces.
	//
	// Hours are a double, and a sum of them is not the decimal figure a person
	// typed. 0.56 + 6.98 + 0.46 is exactly eight hours on paper and
	// 8.00000000000000177636 here, so a strict comparison refused the third
	// booking of an eight hour day and explained that 8.00h is over the 8.00h
	// limit - a sentence that is wrong on its face and impossible to act on.
	//
	// The slack is a millionth of a second of work. Nothing anybody records is
	// that small, and nothing float64 gets wrong by is that large, so this can
	// only ever forgive the arithmetic.
	if total > limit+roundingSlack {
		return apperror.Conflictf("booking %.2fh would total %.2fh on %s, over the %.2fh daily limit",
			hours, total, from.Format(time.DateOnly), limit).
			WithCode("overDailyLimit", hours, total, from.Format(time.DateOnly), limit)
	}

	return nil
}

// roundingSlack is what a sum of hours may exceed a limit by before it counts as
// exceeding it: a millionth of a second, expressed in hours.
//
// Far above what adding doubles gets wrong, which is around 1e-15, and far below
// anything a person books. See checkDailyBudget for the day this cost somebody.
const roundingSlack = 1e-9

func validateTimesheet(date time.Time, hours float64, description *string) error {
	var invalid []string

	if !model.OnTheCalendar(date) {
		invalid = append(invalid, "date")
	}

	// Any duration that was actually worked, to the minute or finer: nothing here
	// rounds to a quarter of an hour, and nothing should - the column is a double
	// and every sum along the way is plain addition.
	//
	// The floor is the one the OpenAPI document publishes rather than a bare
	// "greater than zero", so the form, the document and this check agree. Below
	// it a booking is not a short entry, it is a mistyped one.
	//
	// Written as "inside the range" rather than "below or above it", because
	// every comparison with NaN is false: the other form let NaN through, and the
	// spreadsheet importer reads hours with ParseFloat, which takes "NaN".
	if !(hours >= model.MinBookableHours && hours <= model.HoursPerDay) {
		invalid = append(invalid, "durationHours")
	}

	// The column is TEXT and would take anything; a description large enough to
	// slow every listing that renders it is still not one.
	if description != nil && model.TooLong(*description, model.MaxDescriptionLength) {
		invalid = append(invalid, "description")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}

// dailyLimitFor is how many hours this person may book on one day.
//
// The stricter of two numbers, and both are meant: the installation's ceiling is
// configuration, which the administrator owns, and the personal one is a time figure,
// which belongs to whoever it is about. Taking the lower lets somebody hold their own
// day shorter than the installation allows without letting them raise it past what the
// installation allows - which would be overriding a setting that is not theirs.
//
// The personal figure was stored, offered on screen and consulted by nothing: only the
// instance ceiling was ever read here. A field that changes nothing when you fill it in
// is worse than a field that is not there.
func (s *TimesheetApplicationService) dailyLimitFor(
	ctx context.Context,
	userID uint,
) (float64, error) {
	instance := s.dailyCap(ctx)

	user, err := s.userRepository.GetByID(ctx, userID)
	if err != nil {
		return 0, err
	}

	personal := user.MaxDailyHours
	if personal <= 0 {
		return instance, nil
	}

	if instance <= 0 || personal < instance {
		return personal, nil
	}

	return instance, nil
}

// dailyCap is the administered booking limit, or the one the environment set.
func (s *TimesheetApplicationService) dailyCap(ctx context.Context) float64 {
	if s.limits == nil {
		return s.maxDailyHours
	}

	return s.limits.Limits(ctx).MaxDailyHours
}

// WithLimits attaches the administered limits, so a change to the daily cap
// applies without a restart.
func (s *TimesheetApplicationService) WithLimits(limits *LimitsProvider) *TimesheetApplicationService {
	s.limits = limits

	return s
}

// WithMetrics attaches the recorder. Optional: without it the service works and
// records nothing, which is what every unit test wants.
func (s *TimesheetApplicationService) WithMetrics(recorder Recorder) *TimesheetApplicationService {
	s.recorder = recorder

	return s
}

// startOfDay is midnight of the day t names, in t's own location.
//
// The other day truncation, and the distinction is the one that has already cost
// this application eight hours on a balance. model.CalendarDay answers "which
// stored day is this", and drops the zone to do it, because a stored date is
// midnight UTC and two zones must not produce two rows for one day. This answers
// "where does this day begin for whoever is asking", and keeps the zone because
// that is the whole question: a range bound and a chart axis belong to the
// reader's calendar, not to UTC.
//
// So: anything that is written down goes through model.CalendarDay, and anything
// that bounds or labels a range for a reader goes through this. Neither is a
// cheaper version of the other.
func startOfDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// otherThan is the manager acting in an owner's name, for the model: nil where
// nobody but the owner did.
func otherThan(actor, owner uint) *uint {
	if actor == 0 || actor == owner {
		return nil
	}

	return &actor
}

// nameWhoActed fills in the names of the managers who booked or last changed the
// entries, as they are called now. A manager erased since keeps the id and an
// empty name: the entry outlives them, and their name does not.
func (s *TimesheetApplicationService) nameWhoActed(ctx context.Context, results ...*common.TimesheetResult) error {
	var ids []uint

	for _, result := range results {
		for _, actor := range []*common.ActedBy{result.RecordedBy, result.UpdatedBy} {
			if actor != nil {
				ids = append(ids, actor.ID)
			}
		}
	}

	names, err := s.namesOf(ctx, ids...)
	if err != nil {
		return err
	}

	for _, result := range results {
		nameFrom(names, result)
	}

	return nil
}

// nameFrom puts names already read on an answer, which leaves it nothing that
// can fail. The two writes read theirs before the entry is written: read after
// it, a read that failed answered an entry that stood as refused, and a
// stopwatch stopped that way kept running over what it had just booked.
func nameFrom(names map[uint]string, result *common.TimesheetResult) {
	for _, actor := range []*common.ActedBy{result.RecordedBy, result.UpdatedBy} {
		if actor != nil {
			actor.Name = names[actor.ID]
		}
	}
}

// idsOf is the accounts among ids, leaving out the ones that name nobody.
func idsOf(ids ...*uint) []uint {
	out := make([]uint, 0, len(ids))

	for _, id := range ids {
		if id != nil {
			out = append(out, *id)
		}
	}

	return out
}

// namesOf reads the names of accounts, each once; an account that is gone has
// none.
func (s *TimesheetApplicationService) namesOf(ctx context.Context, ids ...uint) (map[uint]string, error) {
	names := make(map[uint]string, len(ids))

	for _, id := range ids {
		if _, known := names[id]; known {
			continue
		}

		user, err := s.userRepository.GetByID(ctx, id)
		if err != nil {
			if detail, ok := apperror.Detail(err); !ok || detail.Kind != apperror.KindNotFound {
				return nil, err
			}

			user = &model.User{}
		}

		names[id] = user.Name
	}

	return names, nil
}
