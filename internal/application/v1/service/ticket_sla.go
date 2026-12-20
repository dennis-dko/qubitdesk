package service

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// WithServiceLevels attaches what decides what a ticket is owed: the service
// levels, the calendars their minutes are counted in, and the installation's
// public holidays, which a calendar naming none follows - as zone, given to the
// constructor, is the installation's zone. Optional: without it a ticket is
// opened owed nothing.
func (s *TicketApplicationService) WithServiceLevels(
	levels repository.ServiceLevelRepository,
	calendars repository.CalendarRepository,
	holidays func(ctx context.Context) string,
) *TicketApplicationService {
	s.levels, s.calendars, s.holidays = levels, calendars, holidays

	return s
}

// openOwed gives a ticket being opened its service level - the one chosen, or
// the one its queue starts tickets with while that is still offered - and the
// moments it is owed.
func (s *TicketApplicationService) openOwed(
	ctx context.Context,
	ticket *model.Ticket,
	chosen *uint,
	queue *model.Queue,
) error {
	if s.levels == nil {
		return nil
	}

	var level *model.ServiceLevel

	switch {
	case chosen != nil:
		found, err := s.offeredLevel(ctx, *chosen, nil)
		if err != nil {
			return err
		}

		level = found
	case queue.ServiceLevelID != nil:
		found, err := s.levels.GetByID(ctx, *queue.ServiceLevelID)
		if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
			return err
		}

		if found != nil && found.Valid {
			level = found
		}
	}

	return s.owe(ctx, ticket, level)
}

// changeOwed puts a ticket under another service level, or under none, and
// counts the moments it is owed afresh from its opening; an answer it has
// already been given stays given.
func (s *TicketApplicationService) changeOwed(
	ctx context.Context,
	ticket *model.Ticket,
	chosen *uint,
	clear bool,
	change *history,
) error {
	if chosen == nil && !clear {
		return nil
	}

	if chosen != nil && clear {
		return apperror.InvalidFields("serviceLevelId")
	}

	if s.levels == nil || (chosen != nil && sameID(chosen, ticket.ServiceLevelID)) || (clear && ticket.ServiceLevelID == nil) {
		return nil
	}

	var level *model.ServiceLevel

	if chosen != nil {
		found, err := s.offeredLevel(ctx, *chosen, ticket.ServiceLevelID)
		if err != nil {
			return err
		}

		level = found
	}

	was := s.levelName(ctx, ticket.ServiceLevelID)

	if err := s.owe(ctx, ticket, level); err != nil {
		return err
	}

	change.add(model.HistoryServiceLevel, was, s.levelName(ctx, ticket.ServiceLevelID))

	return nil
}

// offeredLevel is a service level a ticket may be put under: one that is there
// and still offered, or the one it is already under. Anything else is refused
// as the field it came in.
func (s *TicketApplicationService) offeredLevel(
	ctx context.Context,
	id uint,
	current *uint,
) (*model.ServiceLevel, error) {
	level, err := s.levels.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, apperror.InvalidFields("serviceLevelId")
	}

	if err != nil {
		return nil, err
	}

	if !level.Valid && !sameID(&id, current) {
		return nil, apperror.InvalidFields("serviceLevelId")
	}

	return level, nil
}

// owe puts a ticket under a service level, or none, with the moments it is owed
// from its opening.
func (s *TicketApplicationService) owe(ctx context.Context, ticket *model.Ticket, level *model.ServiceLevel) error {
	ticket.ServiceLevelID, ticket.FirstResponseDue, ticket.SolutionDue = nil, nil, nil

	if level == nil {
		return nil
	}

	id := level.ID
	ticket.ServiceLevelID = &id

	deadline, err := s.counter(ctx, level)
	if err != nil {
		return err
	}

	ticket.FirstResponseDue = deadline(ticket.CreatedAt, level.FirstResponseMinutes)
	ticket.SolutionDue = deadline(ticket.CreatedAt, level.SolutionMinutes)

	return nil
}

// updateOwed is when the ticket's next answer is owed, counted from
// model.UpdateFrom in the service level's calendar: never where the level
// promises no time between answers, and never while the ticket waits or is
// finished - nobody owes an answer to a ticket waiting for something, nor to one
// that is done.
//
// Worked out from the articles every time rather than kept up by each change,
// because which article it counts from depends on the ones around it: a
// customer writing twice while waiting is owed the first one's answer.
func (s *TicketApplicationService) updateOwed(
	ctx context.Context,
	ticket *model.Ticket,
	articles []*model.Article,
	state model.StateType,
) (*time.Time, error) {
	if s.levels == nil || ticket.ServiceLevelID == nil || state == model.StateTypePendingReminder ||
		state == model.StateTypePendingAuto || slices.Contains(model.FinishedStateTypes(), state) {
		return nil, nil
	}

	level, err := s.levels.GetByID(ctx, *ticket.ServiceLevelID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if level.UpdateMinutes <= 0 {
		return nil, nil
	}

	deadline, err := s.counter(ctx, level)
	if err != nil {
		return nil, err
	}

	return deadline(model.UpdateFrom(articles, ticket.CreatedAt), level.UpdateMinutes), nil
}

// updateOwedNow is updateOwed for a ticket as it is stored, its articles and
// its state read for it.
func (s *TicketApplicationService) updateOwedNow(
	ctx context.Context,
	ticket *model.Ticket,
	written ...*model.Article,
) (*time.Time, error) {
	if s.levels == nil || ticket.ServiceLevelID == nil {
		return nil, nil
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	state, err := s.states.GetByID(ctx, ticket.StateID)
	if err != nil {
		return nil, err
	}

	return s.updateOwed(ctx, ticket, append(articles, written...), state.Type)
}

// counter is how a service level counts its minutes: in its calendar, or in the
// installation's where it names none, in the calendar's zone and with its
// place's public holidays - the installation's where it names neither - and
// around the clock where there is no calendar to count in. A promise of no
// minutes, or one a calendar never lets pass, owes no moment.
func (s *TicketApplicationService) counter(
	ctx context.Context,
	level *model.ServiceLevel,
) (func(from time.Time, minutes int) *time.Time, error) {
	calendar, err := s.levelCalendar(ctx, level)
	if err != nil {
		return nil, err
	}

	if calendar == nil {
		return func(from time.Time, minutes int) *time.Time {
			if minutes <= 0 {
				return nil
			}

			due := from.Add(time.Duration(minutes) * time.Minute).UTC()

			return &due
		}, nil
	}

	zone, place := s.wallOf(ctx, calendar)

	return func(from time.Time, minutes int) *time.Time {
		if minutes <= 0 {
			return nil
		}

		due, ok := calendar.Deadline(from, minutes, zone, place)
		if !ok {
			return nil
		}

		due = due.UTC()

		return &due
	}, nil
}

// warner is when a service level warns that a promise is about to run out: the
// moment its warning share of the promise's minutes has passed, counted back
// from the moment the promise is due through the calendar it was counted in,
// so that the rest of the promise's time lies between the warning and the due
// moment. A level warning of nothing, a promise of no minutes, or a calendar in
// which the time never passes warns never.
func (s *TicketApplicationService) warner(
	ctx context.Context,
	level *model.ServiceLevel,
) (func(due time.Time, minutes int) (time.Time, bool), error) {
	if level.WarnPercent <= 0 {
		return func(time.Time, int) (time.Time, bool) { return time.Time{}, false }, nil
	}

	calendar, err := s.levelCalendar(ctx, level)
	if err != nil {
		return nil, err
	}

	rest := func(minutes int) int { return minutes - minutes*level.WarnPercent/100 }

	if calendar == nil {
		return func(due time.Time, minutes int) (time.Time, bool) {
			if minutes <= 0 {
				return time.Time{}, false
			}

			return due.Add(-time.Duration(rest(minutes)) * time.Minute), true
		}, nil
	}

	zone, place := s.wallOf(ctx, calendar)

	return func(due time.Time, minutes int) (time.Time, bool) {
		if minutes <= 0 {
			return time.Time{}, false
		}

		return calendar.Before(due, rest(minutes), zone, place)
	}, nil
}

// levelCalendar is the calendar a service level counts its minutes in: its
// own, or the installation's where it names none - nil, around the clock,
// where there is neither.
func (s *TicketApplicationService) levelCalendar(ctx context.Context, level *model.ServiceLevel) (*model.Calendar, error) {
	if level.CalendarID != nil {
		return s.calendars.GetByID(ctx, *level.CalendarID)
	}

	return s.installationCalendar(ctx)
}

// wallOf is the zone a calendar's hours are read off the wall in and the place
// whose public holidays it keeps: its own, or the installation's where it
// names none.
func (s *TicketApplicationService) wallOf(ctx context.Context, calendar *model.Calendar) (*time.Location, string) {
	zoneName := calendar.Zone
	if zoneName == "" {
		zoneName = s.zone(ctx)
	}

	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}

	place := calendar.HolidayPlace
	if place == "" && s.holidays != nil {
		place = s.holidays(ctx)
	}

	return zone, place
}

// installationCalendar is the calendar the system configuration names as the
// installation's, or nil - around the clock - where it names none, or one that
// is gone.
func (s *TicketApplicationService) installationCalendar(ctx context.Context) (*model.Calendar, error) {
	if s.config == nil || s.calendars == nil {
		return nil, nil
	}

	named, err := s.config.String(ctx, model.ConfigTimeWorkingHours)
	if err != nil || named == "" {
		return nil, err
	}

	id, err := strconv.ParseUint(named, 10, 0)
	if err != nil {
		return nil, nil
	}

	calendar, err := s.calendars.GetByID(ctx, uint(id))
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	return calendar, err
}

// levelName is a service level's name for the history, by the name it has now,
// or nothing for none.
func (s *TicketApplicationService) levelName(ctx context.Context, id *uint) string {
	if id == nil {
		return ""
	}

	level, err := s.levels.GetByID(ctx, *id)
	if err != nil {
		return "#" + strconv.FormatUint(uint64(*id), 10)
	}

	return level.Name
}
