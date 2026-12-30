package memory

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (r *ChangeRepository) List(_ context.Context, filter repository.ChangeFilter) ([]*model.Change, uint, error) {
	compare, err := r.comparing(filter.Sort)
	if err != nil {
		return nil, 0, err
	}

	found := r.allowed(filter)

	slices.SortFunc(found, func(a, b *model.Change) int { return cmp.Or(compare(a, b), byChanging(b, a)) })

	return page(found, filter.Page, filter.Limit), uint(len(found)), nil
}

func (r *ChangeRepository) Breakdown(_ context.Context, filter repository.ChangeFilter) ([]model.ChangeCount, error) {
	standing := map[uint]uint{}
	for _, change := range r.allowed(filter) {
		standing[change.StateID]++
	}

	counts := make([]model.ChangeCount, 0, len(standing))
	for _, state := range slices.Sorted(maps.Keys(standing)) {
		counts = append(counts, model.ChangeCount{StateID: state, Changes: standing[state]})
	}

	return counts, nil
}

// comparing compares two changes by what a listing is ordered by, one that says
// nothing there last whichever way the rest runs. Who manages or builds one is ordered
// by a name another repository holds, and is refused: answering in some other order
// would pass for the right one.
func (r *ChangeRepository) comparing(sort repository.ChangeSort) (func(a, b *model.Change) int, error) {
	by := func(compare func(a, b *model.Change) int) func(a, b *model.Change) int {
		if sort.Ascending {
			return compare
		}

		return func(a, b *model.Change) int { return compare(b, a) }
	}

	placed := func(picked func(*model.Change) uint) func(a, b *model.Change) int {
		return by(func(a, b *model.Change) int {
			return cmp.Compare(slices.Index(sort.Order, picked(a)), slices.Index(sort.Order, picked(b)))
		})
	}

	at := func(moment func(*model.Change) *time.Time) func(a, b *model.Change) int {
		return func(a, b *model.Change) int {
			switch first, second := moment(a), moment(b); {
			case first == nil && second == nil:
				return 0
			case first == nil:
				return 1
			case second == nil:
				return -1
			case sort.Ascending:
				return first.Compare(*second)
			default:
				return second.Compare(*first)
			}
		}
	}

	schedule := func(change *model.Change) model.Schedule { return model.ScheduleOf(r.ordersOf(change.ID)) }

	switch sort.By {
	case repository.ChangesByChanged:
		return by(byChanging), nil
	case repository.ChangesByNumber:
		return by(func(a, b *model.Change) int { return cmp.Compare(a.ID, b.ID) }), nil
	case repository.ChangesByTitle:
		return by(func(a, b *model.Change) int {
			return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		}), nil
	case repository.ChangesByState:
		return placed(func(c *model.Change) uint { return c.StateID }), nil
	case repository.ChangesByPriority:
		return placed(func(c *model.Change) uint { return c.PriorityID }), nil
	case repository.ChangesByCategory:
		return placed(func(c *model.Change) uint { return c.CategoryID }), nil
	case repository.ChangesByImpact:
		return placed(func(c *model.Change) uint { return c.ImpactID }), nil
	case repository.ChangesByRequested:
		return at(func(c *model.Change) *time.Time { return c.RequestedAt }), nil
	case repository.ChangesByPlannedStart:
		return at(func(c *model.Change) *time.Time { return schedule(c).PlannedStartAt }), nil
	case repository.ChangesByPlannedEnd:
		return at(func(c *model.Change) *time.Time { return schedule(c).PlannedEndAt }), nil
	case repository.ChangesByWorkOrders:
		return by(func(a, b *model.Change) int {
			return cmp.Compare(schedule(a).WorkOrders, schedule(b).WorkOrders)
		}), nil
	}

	return nil, apperror.Internal(fmt.Errorf("the in-memory changes cannot be ordered by %q", sort.By))
}

// byChanging compares two changes by when each was changed last, and by id where that
// was the same moment.
func byChanging(a, b *model.Change) int {
	return cmp.Or(a.ChangedAt.Compare(b.ChangedAt), cmp.Compare(a.ID, b.ID))
}

// allowed is every change a filter allows, in no order it says.
func (r *ChangeRepository) allowed(filter repository.ChangeFilter) []*model.Change {
	is := func(named *uint, asked uint) bool { return named != nil && *named == asked }

	return slices.DeleteFunc(r.changes.all(), func(change *model.Change) bool {
		for _, narrowed := range []struct {
			picked uint
			ids    []uint
		}{
			{change.ID, filter.IDs}, {change.StateID, filter.StateIDs}, {change.CategoryID, filter.CategoryIDs},
			{change.ImpactID, filter.ImpactIDs}, {change.PriorityID, filter.PriorityIDs},
		} {
			if len(narrowed.ids) > 0 && !slices.Contains(narrowed.ids, narrowed.picked) {
				return true
			}
		}

		given := func(order *model.WorkOrder) bool {
			return is(order.AgentID, filter.AgentID) &&
				(len(filter.AgentStateIDs) == 0 || slices.Contains(filter.AgentStateIDs, order.StateID))
		}

		either := filter.ManagerOrBuilderID

		return (filter.ManagerID != 0 && !is(change.ManagerID, filter.ManagerID)) ||
			(filter.BuilderID != 0 && !is(change.BuilderID, filter.BuilderID)) ||
			(either != 0 && !is(change.ManagerID, either) && !is(change.BuilderID, either)) ||
			(filter.AgentID != 0 && !slices.ContainsFunc(r.ordersOf(change.ID), given)) ||
			slices.ContainsFunc(filter.Words, func(word string) bool { return !changeHolds(change, word) })
	})
}

// changeHolds says whether a change says a word anywhere a search looks for one.
func changeHolds(change *model.Change, word string) bool {
	word = strings.ToLower(word)

	return holds(change.Title, word) || holds(change.Number, word) || holds(change.Description, word) ||
		holds(change.Justification, word)
}
