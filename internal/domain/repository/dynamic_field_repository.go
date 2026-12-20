package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// DynamicFieldRepository keeps the dynamic fields an installation adds to its
// records. Their values are kept with each record, by the record's own
// repository and in its transaction.
type DynamicFieldRepository interface {
	// GetAll reads every field, by the kind of record it is kept on, then in
	// its order.
	GetAll(ctx context.Context) ([]*model.DynamicField, error)
	GetByID(ctx context.Context, id uint) (*model.DynamicField, error)
	Save(ctx context.Context, field *model.DynamicField) (*model.DynamicField, error)
	Update(ctx context.Context, field *model.DynamicField) (*model.DynamicField, error)
	Delete(ctx context.Context, id uint) error

	// CountValues reports how many records hold a value of the field, so that
	// a field in use is retired rather than deleted.
	CountValues(ctx context.Context, id uint) (int, error)
}
