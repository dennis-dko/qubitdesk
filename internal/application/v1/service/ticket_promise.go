package service

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// Promises are the promises a ticket's service level makes it, as they stand
// now: its first answer, its next one and its solution, each where the ticket is
// owed it or has been, and none for a ticket under no level.
//
// The next answer is an unfinished ticket's alone, because nobody waits for one
// on a ticket that is done; it stands still while the ticket waits.
//
// The ticket is one its reader has been handed already, as for ContactAddress.
func (s *TicketApplicationService) Promises(ctx context.Context, ticket *model.Ticket) ([]model.Promise, error) {
	if s.levels == nil || ticket.ServiceLevelID == nil {
		return nil, nil
	}

	level, err := s.levels.GetByID(ctx, *ticket.ServiceLevelID)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	warn, err := s.warner(ctx, level)
	if err != nil {
		return nil, err
	}

	passed, err := s.serviceTime(ctx, level)
	if err != nil {
		return nil, err
	}

	var promises []model.Promise

	now := s.now().UTC()
	stand := func(promise model.Promise, minutes int) {
		if promise.Due != nil {
			if at, ok := warn(*promise.Due, minutes); ok {
				at = at.UTC()
				promise.WarnAt = &at
			}
		}

		promises = append(promises, promise.At(now, passed))
	}

	if ticket.FirstResponseDue != nil {
		stand(model.Promise{
			Kind: model.PromiseFirstResponse, From: ticket.CreatedAt,
			Due: ticket.FirstResponseDue, KeptAt: ticket.ResponseMetAt(),
		}, level.FirstResponseMinutes)
	}

	next, err := s.nextAnswer(ctx, ticket, level)
	if err != nil {
		return nil, err
	}

	if next != nil {
		stand(*next, level.UpdateMinutes)
	}

	if ticket.SolutionDue != nil {
		stand(model.Promise{
			Kind: model.PromiseSolution, From: ticket.CreatedAt, Due: ticket.SolutionDue, KeptAt: ticket.ClosedAt,
		}, level.SolutionMinutes)
	}

	return promises, nil
}

// nextAnswer is the promise of a ticket's next answer: due at its moment, or
// standing still while the ticket waits. Nil where it is neither - a finished
// ticket is owed none, and a level may promise none, or have come to promise one
// since the ticket was last written to, which nothing has been counted for yet.
func (s *TicketApplicationService) nextAnswer(
	ctx context.Context,
	ticket *model.Ticket,
	level *model.ServiceLevel,
) (*model.Promise, error) {
	if ticket.UpdateDue == nil {
		if level.UpdateMinutes <= 0 {
			return nil, nil
		}

		state, err := s.states.GetByID(ctx, ticket.StateID)
		if err != nil {
			return nil, err
		}

		if !state.Type.Waits() {
			return nil, nil
		}
	}

	articles, err := s.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		return nil, err
	}

	return &model.Promise{
		Kind: model.PromiseUpdate, From: model.UpdateFrom(articles, ticket.CreatedAt), Due: ticket.UpdateDue,
	}, nil
}

// serviceTime is how a service level counts what passes between two moments: in
// its calendar's working hours, as counter counts its minutes, or by the wall
// where there is no calendar.
func (s *TicketApplicationService) serviceTime(
	ctx context.Context,
	level *model.ServiceLevel,
) (func(from, to time.Time) time.Duration, error) {
	calendar, err := s.levelCalendar(ctx, level)
	if err != nil {
		return nil, err
	}

	if calendar == nil {
		return func(from, to time.Time) time.Duration { return to.Sub(from) }, nil
	}

	zone, place := s.wallOf(ctx, calendar)

	return func(from, to time.Time) time.Duration { return calendar.Between(from, to, zone, place) }, nil
}
