package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// TicketSearchRepository keeps the searches agents saved. Every method names the
// account whose searches it reads or changes, so that one account's search is
// not found by another - unless that account shares it, and then only to be
// read and run.
type TicketSearchRepository interface {
	// List reads an account's searches, by name.
	List(ctx context.Context, userID uint) ([]*model.TicketSearch, error)

	// Shared reads the searches the other accounts share, by name, each with
	// the name of the account that keeps it.
	Shared(ctx context.Context, userID uint) ([]*model.TicketSearch, error)

	// Get reads a search the account may run: its own, or one another account
	// shares. Any other is not found.
	Get(ctx context.Context, id, userID uint) (*model.TicketSearch, error)

	// Save stores a new search.
	Save(ctx context.Context, search *model.TicketSearch) (*model.TicketSearch, error)

	// Update changes one of an account's searches - its name, its query and
	// whether it is shared; another account's is not found.
	Update(ctx context.Context, search *model.TicketSearch) (*model.TicketSearch, error)

	// Delete removes one of an account's searches; another account's is not found.
	Delete(ctx context.Context, id, userID uint) error
}
