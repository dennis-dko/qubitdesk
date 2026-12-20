package service

import (
	"context"
	"maps"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Escalate tells the agents around every unfinished ticket under a service
// level what its level warns of: a promise about to run out once the level's
// warning share of its time has passed, and a promise run out unkept - its
// first answer, its next answer, its solution. Each is told once for every
// moment a promise falls due, so a next answer owed anew is warned of anew; an
// overrun found before its warning was told is told alone, because a warning
// that a promise is about to run out is wrong once it has. It answers how many
// tickets it told anything of.
//
// Raised as the application's, so the notifications hear it and the jobs do
// not, and recorded before it is raised and only while the record is still the
// one it was read with, so that two housekeepers cannot both tell it.
func (s *TicketApplicationService) Escalate(ctx context.Context, now time.Time) (int, error) {
	if s.levels == nil {
		return 0, nil
	}

	now = now.UTC()

	owed, err := s.tickets.OwedTickets(ctx)
	if err != nil || len(owed) == 0 {
		return 0, err
	}

	levels := map[uint]*escalating{}
	told := 0

	for _, ticket := range owed {
		level, err := s.escalatingFor(ctx, *ticket.ServiceLevelID, levels)
		if err != nil {
			return told, err
		}

		if level == nil {
			continue
		}

		record := maps.Clone(ticket.Escalations)
		if record == nil {
			record = map[model.TicketEvent]time.Time{}
		}

		var events []model.TicketEvent

		promise := func(due *time.Time, minutes int, warning, overdue model.TicketEvent) {
			if due == nil {
				return
			}

			if !now.Before(*due) {
				if !record[overdue].Equal(*due) {
					events = append(events, overdue)
					record[overdue] = *due
				}

				return
			}

			if at, ok := level.warn(*due, minutes); ok && !now.Before(at) && !record[warning].Equal(*due) {
				events = append(events, warning)
				record[warning] = *due
			}
		}

		if ticket.FirstResponseAt == nil {
			promise(ticket.FirstResponseDue, level.FirstResponseMinutes,
				model.EventTicketFirstResponseWarning, model.EventTicketFirstResponseOverdue)
		}

		promise(ticket.UpdateDue, level.UpdateMinutes, model.EventTicketUpdateWarning, model.EventTicketUpdateOverdue)
		promise(ticket.SolutionDue, level.SolutionMinutes, model.EventTicketSolutionWarning, model.EventTicketSolutionOverdue)

		if len(events) == 0 {
			continue
		}

		recorded, err := s.tickets.Escalate(ctx, ticket, record)
		if err != nil {
			return told, err
		}

		if recorded {
			s.raise(ctx, theApplication(), ticket.ID, events)
			told++
		}
	}

	return told, nil
}

// escalating is a service level with when it warns, worked out once for every
// ticket under it in a run.
type escalating struct {
	*model.ServiceLevel
	warn func(due time.Time, minutes int) (time.Time, bool)
}

// escalatingFor is the level with the id given as the run escalates by, read
// once a run; nil for one that is gone.
func (s *TicketApplicationService) escalatingFor(
	ctx context.Context,
	id uint,
	read map[uint]*escalating,
) (*escalating, error) {
	if level, ok := read[id]; ok {
		return level, nil
	}

	level, err := s.levels.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		read[id] = nil

		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	warn, err := s.warner(ctx, level)
	if err != nil {
		return nil, err
	}

	read[id] = &escalating{ServiceLevel: level, warn: warn}

	return read[id], nil
}
