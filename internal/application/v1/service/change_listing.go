package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ChangeListFilter is what a listing of changes asks for.
type ChangeListFilter struct {
	Search string

	// IDs asks for these changes, and the others for changes in one of these states,
	// of one of these categories, impacts or priorities.
	IDs         []uint
	StateIDs    []uint
	CategoryIDs []uint
	ImpactIDs   []uint
	PriorityIDs []uint

	// Unfinished leaves out the changes whose state ends them.
	Unfinished bool

	ManagerID uint
	BuilderID uint

	// Mine asks for the changes the caller manages or builds.
	Mine bool

	// AgentID asks for the changes with a work order given to that account, and
	// beside Unfinished for those with one still to be done: a change stays open for
	// as long as anybody has something to do in it, and what somebody asks for as
	// theirs to do is no longer theirs once they have done it.
	AgentID uint

	Sort repository.ChangeSort

	Limit int
	Page  int
}

// ChangeStanding is how many changes are in one state, and whether that state ends a
// change.
type ChangeStanding struct {
	StateID uint
	Ends    bool
	Changes uint
}

// List is one page of the changes the filter allows, in the order it says, and how
// many it allows altogether.
func (s *ChangeApplicationService) List(
	ctx context.Context,
	caller *Principal,
	filter ChangeListFilter,
) ([]*model.Change, uint, error) {
	limit, err := pageAsked(filter.Limit, filter.Page)
	if err != nil {
		return nil, 0, err
	}

	sort, err := s.sorted(ctx, caller, filter.Sort)
	if err != nil {
		return nil, 0, err
	}

	asked, some, err := s.asked(ctx, caller, filter)
	if err != nil || !some {
		return []*model.Change{}, 0, err
	}

	asked.Sort, asked.Limit, asked.Page = sort, limit, filter.Page

	return s.changes.List(ctx, asked)
}

// Breakdown counts the changes a listing finds by the state they are in: every state
// a change can be in, by its id and with none where it finds none, because whether one
// ends a change is said of them all.
func (s *ChangeApplicationService) Breakdown(
	ctx context.Context,
	caller *Principal,
	filter ChangeListFilter,
) ([]ChangeStanding, error) {
	states, err := s.catalog.Items(ctx, model.CatalogChangeState)
	if err != nil {
		return nil, err
	}

	transitions, err := s.changes.Transitions(ctx)
	if err != nil {
		return nil, err
	}

	asked, some, err := s.asked(ctx, caller, filter)
	if err != nil {
		return nil, err
	}

	found := map[uint]uint{}

	if some {
		counts, err := s.changes.Breakdown(ctx, asked)
		if err != nil {
			return nil, err
		}

		for _, count := range counts {
			found[count.StateID] = count.Changes
		}
	}

	leading := leadingOn(transitions)
	standings := make([]ChangeStanding, 0, len(states))

	for _, state := range states {
		standings = append(standings, ChangeStanding{StateID: state.ID, Ends: !slices.Contains(leading, state.ID),
			Changes: found[state.ID]})
	}

	slices.SortFunc(standings, func(a, b ChangeStanding) int { return int(a.StateID) - int(b.StateID) })

	return standings, nil
}

// asked is what the repository is asked for a listing, and whether there is anything
// to ask it for: nothing is found where no state is as the listing wants it, nor is
// anything a caller's who is no account.
func (s *ChangeApplicationService) asked(
	ctx context.Context,
	caller *Principal,
	filter ChangeListFilter,
) (repository.ChangeFilter, bool, error) {
	asked := repository.ChangeFilter{
		IDs: filter.IDs, StateIDs: filter.StateIDs, CategoryIDs: filter.CategoryIDs, ImpactIDs: filter.ImpactIDs,
		PriorityIDs: filter.PriorityIDs, ManagerID: filter.ManagerID, BuilderID: filter.BuilderID,
		AgentID: filter.AgentID,
	}

	if strings.TrimSpace(filter.Search) != "" {
		hook, err := configured(ctx, s.config, model.ConfigChangeHook)
		if err != nil {
			return asked, false, err
		}

		if asked.Words, err = searchedWords("q", unhooked(filter.Search, hook)); err != nil {
			return asked, false, err
		}
	}

	if filter.Mine {
		if caller.User == nil {
			return asked, false, nil
		}

		asked.ManagerOrBuilderID = caller.User.ID
	}

	if !filter.Unfinished {
		return asked, true, nil
	}

	transitions, err := s.changes.Transitions(ctx)
	if err != nil {
		return asked, false, err
	}

	open := leadingOn(transitions)
	if len(asked.StateIDs) > 0 {
		open = slices.DeleteFunc(open, func(id uint) bool { return !slices.Contains(filter.StateIDs, id) })
	}

	asked.StateIDs = open

	if asked.AgentID != 0 {
		steps, err := s.orders.Transitions(ctx)
		if err != nil {
			return asked, false, err
		}

		asked.AgentStateIDs = leadingOn(steps)
	}

	return asked, len(open) > 0, nil
}

// leadingOn are the states of a state machine something leads out of: the ones that do
// not end what is in them.
func leadingOn(transitions []model.StateTransition) []uint {
	var states []uint

	for _, step := range transitions {
		if step.FromID != nil && !slices.Contains(states, *step.FromID) {
			states = append(states, *step.FromID)
		}
	}

	return states
}

// sorted checks what a listing of changes is ordered by, and completes it for what
// comes of the general catalog.
func (s *ChangeApplicationService) sorted(
	ctx context.Context,
	caller *Principal,
	sort repository.ChangeSort,
) (repository.ChangeSort, error) {
	if !slices.Contains(repository.ChangeSortKeys(), sort.By) {
		return sort, apperror.InvalidFields("sort")
	}

	class, worded := map[repository.ChangeSortKey]string{
		repository.ChangesByState:    model.CatalogChangeState,
		repository.ChangesByPriority: model.CatalogChangePriority,
		repository.ChangesByCategory: model.CatalogChangeCategory,
		repository.ChangesByImpact:   model.CatalogChangeImpact,
	}[sort.By]
	if !worded {
		return sort, nil
	}

	var err error

	sort.Order, err = catalogOrder(ctx, s.catalog, class, caller)

	return sort, err
}
