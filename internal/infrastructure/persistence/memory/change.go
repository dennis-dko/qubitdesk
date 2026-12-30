package memory

import (
	"context"
	"slices"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ChangeRepository keeps the changes in memory, with the state machine and the
// matrix a test gives it, and beside the store of their work orders.
type ChangeRepository struct {
	mu          sync.Mutex
	changes     *store[model.Change]
	orders      *WorkOrderRepository
	transitions []model.StateTransition
	matrix      []model.CIPEntry
}

// NewChangeRepository creates a store holding no change, following the state
// machine and the matrix given.
func NewChangeRepository(
	orders *WorkOrderRepository,
	transitions []model.StateTransition,
	matrix []model.CIPEntry,
) *ChangeRepository {
	return &ChangeRepository{changes: newStore[model.Change]("change"), orders: orders, transitions: transitions,
		matrix: matrix}
}

var _ repository.ChangeRepository = (*ChangeRepository)(nil)

func (r *ChangeRepository) GetByID(_ context.Context, id uint) (*model.Change, error) {
	return r.changes.get(id)
}

func (r *ChangeRepository) Create(
	ctx context.Context,
	change *model.Change,
	orders []*model.WorkOrder,
	numberOf func(id uint) string,
) (*model.Change, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	kept := *change
	stored := r.changes.add(&kept, func(c *model.Change, id uint) { c.ID = id })
	stored.Number = numberOf(stored.ID)

	for _, order := range orders {
		begun := *order
		begun.ChangeID = stored.ID

		if _, err := r.orders.Create(ctx, &begun); err != nil {
			return nil, err
		}
	}

	return r.changes.update(stored.ID, stored)
}

func (r *ChangeRepository) Update(_ context.Context, change *model.Change) (*model.Change, error) {
	kept := *change

	return r.changes.update(change.ID, &kept)
}

func (r *ChangeRepository) Delete(ctx context.Context, id uint) error {
	if err := r.changes.delete(id); err != nil {
		return err
	}

	for _, order := range r.ordersOf(id) {
		if err := r.orders.Delete(ctx, order.ID); err != nil {
			return err
		}
	}

	return nil
}

// ordersOf are the work orders of a change, in no order.
func (r *ChangeRepository) ordersOf(id uint) []*model.WorkOrder {
	return slices.DeleteFunc(r.orders.orders.all(), func(order *model.WorkOrder) bool { return order.ChangeID != id })
}

func (r *ChangeRepository) Transitions(_ context.Context) ([]model.StateTransition, error) {
	return slices.Clone(r.transitions), nil
}

func (r *ChangeRepository) Priority(_ context.Context, categoryID, impactID uint) (uint, error) {
	for _, entry := range r.matrix {
		if entry.CategoryID == categoryID && entry.ImpactID == impactID {
			return entry.PriorityID, nil
		}
	}

	return 0, apperror.NotFound("change", "matrix")
}
