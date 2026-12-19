package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// MailFilterRepository keeps the mail filters. A name is one filter's, because
// the names order the run and two alike would leave the order to chance.
type MailFilterRepository interface {
	// List is every filter, in no order: the run orders them, see
	// model.SortMailFilters.
	List(ctx context.Context) ([]*model.MailFilter, error)

	GetByID(ctx context.Context, id uint) (*model.MailFilter, error)
	Save(ctx context.Context, filter *model.MailFilter) (*model.MailFilter, error)
	Update(ctx context.Context, filter *model.MailFilter) (*model.MailFilter, error)
	Delete(ctx context.Context, id uint) error
}
