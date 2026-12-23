package service

import (
	"context"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// sorted checks what a listing is ordered by, and completes it for a state, a
// type and a queue: those are ordered by what the page writes for them, a word
// in the caller's language or a queue's whole path, neither of which a ticket
// is kept with.
func (s *TicketApplicationService) sorted(
	ctx context.Context,
	caller *Principal,
	sort repository.TicketSort,
) (repository.TicketSort, error) {
	if !slices.Contains(repository.TicketSortKeys(), sort.By) {
		return sort, apperror.InvalidFields("sort")
	}

	read := languageOf(caller)
	written := map[uint]string{}

	switch sort.By {
	case repository.SortByState:
		states, err := s.states.GetAll(ctx)
		if err != nil {
			return sort, err
		}

		for _, state := range states {
			written[state.ID] = catalogWord(read, "status.", state.Name)
		}
	case repository.SortByType:
		types, err := s.types.GetAll(ctx)
		if err != nil {
			return sort, err
		}

		for _, kind := range types {
			written[kind.ID] = catalogWord(read, "tickettype.", kind.Name)
		}
	case repository.SortByQueue:
		queues, err := s.queues.GetAll(ctx)
		if err != nil {
			return sort, err
		}

		for _, queue := range queues {
			written[queue.ID] = strings.Join(pathOf(queue, queues), " › ")
		}
	default:
		return sort, nil
	}

	sort.Order = inReadingOrder(written, read)

	return sort, nil
}

// pathOf are the names from the top of queue's tree down to it.
func pathOf(queue *model.Queue, queues []*model.Queue) []string {
	names := []string{queue.Name}
	passed := []uint{queue.ID}

	for parent := queue.ParentID; parent != nil && !slices.Contains(passed, *parent); {
		at := slices.IndexFunc(queues, func(other *model.Queue) bool { return other.ID == *parent })
		if at < 0 {
			break
		}

		names = append([]string{queues[at].Name}, names...)
		passed = append(passed, *parent)
		parent = queues[at].ParentID
	}

	return names
}

// inReadingOrder are the ids in the order a reader of the language looks up what
// is written for them, a number by its value, as the page orders the tables it
// sorts itself.
func inReadingOrder(written map[uint]string, read string) []uint {
	ids := slices.Sorted(maps.Keys(written))
	collator := collate.New(language.Make(read), collate.Numeric)

	slices.SortStableFunc(ids, func(a, b uint) int { return collator.CompareString(written[a], written[b]) })

	return ids
}
