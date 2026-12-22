package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketSearchApplicationService keeps the searches an agent saved. A search is
// the agent's own: another account's is not found unless that account shares
// it, and then it is read and run, never changed; the application, which is no
// account, has none. A shared search runs as whoever runs it, through the
// listing and its rules, so sharing one hands nobody a ticket they could not
// find without it.
type TicketSearchApplicationService struct {
	searches repository.TicketSearchRepository
	now      func() time.Time
}

// NewTicketSearchApplicationService wires the saved searches.
func NewTicketSearchApplicationService(searches repository.TicketSearchRepository) *TicketSearchApplicationService {
	return &TicketSearchApplicationService{searches: searches, now: time.Now}
}

// Mine lists the caller's saved searches, by name.
func (s *TicketSearchApplicationService) Mine(ctx context.Context, caller *Principal) ([]*model.TicketSearch, error) {
	if caller == nil || caller.User == nil {
		return []*model.TicketSearch{}, nil
	}

	return s.searches.List(ctx, caller.User.ID)
}

// Offered lists the searches the caller may run: their own, by name, and then
// those the other agents share, by name.
func (s *TicketSearchApplicationService) Offered(ctx context.Context, caller *Principal) ([]*model.TicketSearch, error) {
	mine, err := s.Mine(ctx, caller)
	if err != nil || caller == nil || caller.User == nil {
		return mine, err
	}

	shared, err := s.searches.Shared(ctx, caller.User.ID)
	if err != nil {
		return nil, err
	}

	return append(mine, shared...), nil
}

// Get reads a search the caller may run: their own, or one another agent
// shares.
func (s *TicketSearchApplicationService) Get(ctx context.Context, caller *Principal, id uint) (*model.TicketSearch, error) {
	if caller == nil || caller.User == nil {
		return nil, apperror.NotFound("search", "")
	}

	return s.searches.Get(ctx, id, caller.User.ID)
}

// Save keeps a search under a name of the caller's, refusing a name they gave
// another search already and a search past the most one account keeps. The
// query is the caller's handler's to have read the listing's way first.
func (s *TicketSearchApplicationService) Save(
	ctx context.Context,
	caller *Principal,
	name, query string,
	shared bool,
) (*model.TicketSearch, error) {
	if caller == nil || caller.User == nil {
		return nil, apperror.Conflictf("only an account keeps searches")
	}

	name = strings.TrimSpace(name)

	if err := checkedSearch(name, query); err != nil {
		return nil, err
	}

	mine, err := s.searches.List(ctx, caller.User.ID)
	if err != nil {
		return nil, err
	}

	if len(mine) >= model.MaxTicketSearches {
		return nil, apperror.Conflictf("an account keeps at most %d searches", model.MaxTicketSearches).
			WithCode("ticketSearchLimit", model.MaxTicketSearches)
	}

	if err := nameFree(mine, name, 0); err != nil {
		return nil, err
	}

	return s.searches.Save(ctx, &model.TicketSearch{
		UserID: caller.User.ID, Name: name, Query: query, Shared: shared, CreatedAt: s.now().UTC(),
	})
}

// Change renames one of the caller's searches, gives it another query, or
// shares it or stops sharing it; another account's is not found, shared or
// not. The query is the caller's handler's to have read the listing's way
// first, as Save's is.
func (s *TicketSearchApplicationService) Change(
	ctx context.Context,
	caller *Principal,
	id uint,
	cmd command.TicketSearchCommand,
) (*model.TicketSearch, error) {
	if caller == nil || caller.User == nil {
		return nil, apperror.NotFound("search", "")
	}

	mine, err := s.searches.List(ctx, caller.User.ID)
	if err != nil {
		return nil, err
	}

	at := slices.IndexFunc(mine, func(search *model.TicketSearch) bool { return search.ID == id })
	if at < 0 {
		return nil, apperror.NotFound("search", strconv.FormatUint(uint64(id), 10))
	}

	search := mine[at]

	if cmd.Name != nil {
		search.Name = strings.TrimSpace(*cmd.Name)
	}

	if cmd.Query != nil {
		search.Query = *cmd.Query
	}

	if cmd.Shared != nil {
		search.Shared = *cmd.Shared
	}

	if err := checkedSearch(search.Name, search.Query); err != nil {
		return nil, err
	}

	if err := nameFree(mine, search.Name, search.ID); err != nil {
		return nil, err
	}

	return s.searches.Update(ctx, search)
}

// checkedSearch refuses a name a search cannot be kept under and a query too
// long for its column.
func checkedSearch(name, query string) error {
	var invalid []string

	if name == "" || model.TooLong(name, model.MaxTicketSearchName) {
		invalid = append(invalid, "name")
	}

	if model.TooLong(query, model.MaxTicketSearchQuery) {
		invalid = append(invalid, "query")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}

// nameFree refuses a name one of the account's other searches has, whatever
// its case.
func nameFree(mine []*model.TicketSearch, name string, id uint) error {
	for _, search := range mine {
		if search.ID != id && strings.EqualFold(search.Name, name) {
			return apperror.Conflictf("a search called %q is kept already", name).
				WithCode("ticketSearchNameTaken", name)
		}
	}

	return nil
}

// Delete removes one of the caller's searches; another account's is not found.
func (s *TicketSearchApplicationService) Delete(ctx context.Context, caller *Principal, id uint) error {
	if caller == nil || caller.User == nil {
		return apperror.NotFound("search", "")
	}

	return s.searches.Delete(ctx, id, caller.User.ID)
}

// ShippedSearches are the searches the help desk QubitDesk follows shares with
// every agent from its first day: Ticket Substitute, the tickets whose owner or
// responsible agent is away and names whoever runs it to cover.
func ShippedSearches() []model.TicketSearch {
	return []model.TicketSearch{{Name: "Ticket Substitute", Query: "covering=true", Shared: true}}
}

// ShipShared keeps the shipped searches in the name of owner, the built-in
// administrator, which nobody erases. A search of the name owner keeps already
// is left as it is, so asking twice keeps each once.
func (s *TicketSearchApplicationService) ShipShared(ctx context.Context, owner uint) error {
	kept, err := s.searches.List(ctx, owner)
	if err != nil {
		return err
	}

	for _, shipped := range ShippedSearches() {
		if slices.ContainsFunc(kept, func(search *model.TicketSearch) bool { return search.Name == shipped.Name }) {
			continue
		}

		shipped.UserID, shipped.CreatedAt = owner, s.now()

		if _, err := s.searches.Save(ctx, &shipped); err != nil {
			return err
		}
	}

	return nil
}
