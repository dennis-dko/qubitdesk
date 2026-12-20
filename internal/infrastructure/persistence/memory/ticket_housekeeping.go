package memory

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

func (r *TicketRepository) PendingDue(_ context.Context, stateIDs []uint, now time.Time) ([]*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	found := make([]*model.Ticket, 0)

	for _, ticket := range r.tickets {
		if slices.Contains(stateIDs, ticket.StateID) && ticket.PendingUntil != nil && !ticket.PendingUntil.After(now) {
			copied := ticket
			found = append(found, &copied)
		}
	}

	slices.SortFunc(found, func(a, b *model.Ticket) int { return int(a.ID) - int(b.ID) })

	return found, nil
}

func (r *TicketRepository) EndWait(
	_ context.Context,
	ticket *model.Ticket,
	from uint,
	release bool,
	now time.Time,
	history []model.HistoryEntry,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.tickets[ticket.ID]
	if !ok || stored.StateID != from || stored.PendingUntil == nil || stored.PendingUntil.After(now) ||
		(release && !stored.Locked) {
		return false, nil
	}

	stored.StateID, stored.ClosedAt, stored.PendingUntil, stored.UpdatedAt = ticket.StateID, ticket.ClosedAt, nil, ticket.UpdatedAt
	stored.UpdateDue = ticket.UpdateDue
	if release {
		stored.Locked, stored.LockedAt = false, nil
	}

	r.tickets[ticket.ID] = stored
	r.addHistory(history)

	return true, nil
}

func (r *TicketRepository) Remind(
	_ context.Context,
	id uint,
	pendingUntil time.Time,
	reminded *time.Time,
	now time.Time,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.tickets[id]
	if !ok || stored.PendingUntil == nil || !stored.PendingUntil.Equal(pendingUntil) ||
		(reminded == nil) != (stored.RemindedAt == nil) ||
		(reminded != nil && !reminded.Equal(*stored.RemindedAt)) {
		return false, nil
	}

	at := now
	stored.RemindedAt = &at
	r.tickets[id] = stored

	return true, nil
}

func (r *TicketRepository) OwedTickets(_ context.Context) ([]*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var owed []*model.Ticket

	for _, ticket := range r.tickets {
		if ticket.ServiceLevelID == nil || ticket.ClosedAt != nil {
			continue
		}

		if (ticket.FirstResponseDue != nil && ticket.FirstResponseAt == nil) || ticket.UpdateDue != nil ||
			ticket.SolutionDue != nil {
			found := ticket
			found.Escalations = maps.Clone(ticket.Escalations)
			owed = append(owed, &found)
		}
	}

	slices.SortFunc(owed, func(a, b *model.Ticket) int { return cmp.Compare(a.ID, b.ID) })

	return owed, nil
}

func (r *TicketRepository) Escalate(
	_ context.Context,
	ticket *model.Ticket,
	told map[model.TicketEvent]time.Time,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.tickets[ticket.ID]
	if !ok || !maps.EqualFunc(stored.Escalations, ticket.Escalations, time.Time.Equal) {
		return false, nil
	}

	stored.Escalations = maps.Clone(told)
	r.tickets[ticket.ID] = stored

	return true, nil
}

func (r *TicketRepository) FreeLock(
	_ context.Context,
	id uint,
	lockedBy time.Time,
	working []uint,
	now time.Time,
	history []model.HistoryEntry,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	stored, ok := r.tickets[id]
	if !ok || !stored.Locked || !slices.Contains(working, stored.StateID) ||
		stored.LockedAt == nil || stored.LockedAt.After(lockedBy) {
		return false, nil
	}

	stored.Locked, stored.LockedAt, stored.UpdatedAt = false, nil, now
	r.tickets[id] = stored
	r.addHistory(history)

	return true, nil
}

func (r *TicketRepository) LockedTickets(_ context.Context) ([]*model.Ticket, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	found := make([]*model.Ticket, 0)

	for _, ticket := range r.tickets {
		if ticket.Locked {
			copied := ticket
			found = append(found, &copied)
		}
	}

	slices.SortFunc(found, func(a, b *model.Ticket) int { return int(a.ID) - int(b.ID) })

	return found, nil
}

func (r *TicketRepository) Matching(
	_ context.Context,
	filter model.TicketFilter,
	now time.Time,
	limit int,
) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	ids := make([]uint, 0)

	for _, ticket := range r.tickets {
		if filter.Matches(&ticket, now) {
			ids = append(ids, ticket.ID)
		}
	}

	slices.Sort(ids)

	if len(ids) > limit {
		ids = ids[:limit]
	}

	return ids, nil
}
