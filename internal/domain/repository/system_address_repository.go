package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// SystemAddressRepository keeps the installation's own mail addresses.
type SystemAddressRepository interface {
	GetAll(ctx context.Context) ([]*model.SystemAddress, error)
	GetByID(ctx context.Context, id uint) (*model.SystemAddress, error)
	Save(ctx context.Context, address *model.SystemAddress) (*model.SystemAddress, error)
	Update(ctx context.Context, address *model.SystemAddress) (*model.SystemAddress, error)
	Delete(ctx context.Context, id uint) error

	// CountForQueue reports how many addresses take mail into the queue, so
	// that a queue they name is not deleted from under them.
	CountForQueue(ctx context.Context, queueID uint) (int, error)
}
