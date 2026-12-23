package service

import (
	"context"
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// TicketCounters are what the bar tells an agent whatever screen they are on:
// the tickets still to do that they own, that they watch and that they hold
// locked.
type TicketCounters struct {
	Owned   TicketCounter
	Watched TicketCounter
	Locked  TicketCounter
}

// TicketCounter is how many tickets there are, and in how many of them there is
// something the reader has yet to read.
type TicketCounter struct {
	All    uint
	Unread uint
}

// QueueCount is how many tickets still to do stand in a queue, and how many of
// them are free: held by nobody's lock, so that anybody working there may take
// one. Followed says that the caller chose the queue as one of theirs.
type QueueCount struct {
	QueueID  uint
	Free     uint
	All      uint
	Followed bool
}

// Counters counts what the bar tells the caller. Where nobody is signed in no
// ticket is anybody's, and every count is none.
func (s *TicketApplicationService) Counters(ctx context.Context, caller *Principal) (*TicketCounters, error) {
	counters := &TicketCounters{}

	reader := readerOf(caller)
	if reader == nil {
		return counters, nil
	}

	_, toDo, err := s.toDo(ctx, caller)
	if err != nil || toDo == nil {
		return counters, err
	}

	owned, watched, locked := *toDo, *toDo, *toDo
	held := true
	owned.OwnerID, watched.WatcherID = &reader.UserID, &reader.UserID
	locked.OwnerID, locked.Locked = &reader.UserID, &held

	for _, count := range []struct {
		into   *TicketCounter
		filter repository.TicketFilter
	}{{&counters.Owned, owned}, {&counters.Watched, watched}, {&counters.Locked, locked}} {
		if count.into.All, err = s.tickets.Count(ctx, count.filter); err != nil {
			return nil, err
		}

		if count.into.All == 0 {
			continue
		}

		count.filter.UnreadBy = reader
		if count.into.Unread, err = s.tickets.Count(ctx, count.filter); err != nil {
			return nil, err
		}
	}

	return counters, nil
}

// QueueCounts counts the tickets still to do in each queue the caller reaches,
// one that holds none included. A queue's count is its own: what stands in the
// queues below it is theirs.
func (s *TicketApplicationService) QueueCounts(ctx context.Context, caller *Principal) ([]QueueCount, error) {
	reached, toDo, err := s.toDo(ctx, caller)
	if err != nil {
		return nil, err
	}

	var all, free map[uint]uint

	if toDo != nil {
		if all, err = s.tickets.CountByQueue(ctx, *toDo); err != nil {
			return nil, err
		}

		locked := false
		toDo.Locked = &locked

		if free, err = s.tickets.CountByQueue(ctx, *toDo); err != nil {
			return nil, err
		}
	}

	var followed []uint

	if reader := readerOf(caller); reader != nil {
		if followed, err = s.queues.FollowedBy(ctx, reader.UserID); err != nil {
			return nil, err
		}
	}

	counts := make([]QueueCount, 0, len(reached))
	for _, queue := range reached {
		counts = append(counts, QueueCount{
			QueueID: queue, Free: free[queue], All: all[queue], Followed: slices.Contains(followed, queue),
		})
	}

	return counts, nil
}

// toDo are the queues the caller reaches and a filter for the unfinished
// tickets in them - none where no state leaves anything to do.
func (s *TicketApplicationService) toDo(
	ctx context.Context,
	caller *Principal,
) ([]uint, *repository.TicketFilter, error) {
	queues, err := s.queues.GetAll(ctx)
	if err != nil {
		return nil, nil, err
	}

	states, err := s.states.GetAll(ctx)
	if err != nil {
		return nil, nil, err
	}

	reached := reachedIn(caller, queues)

	return reached, statesIn(reached, unfinishedIn(states)), nil
}
