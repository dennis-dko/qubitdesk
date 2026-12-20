package memory

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// SystemAddressRepository keeps the system addresses in memory, with the
// database's one rule about them: no two share an address.
type SystemAddressRepository struct {
	items *store[model.SystemAddress]

	// mu makes a check for the address and the write after it one step, as the
	// table's unique column does.
	mu sync.Mutex
}

// NewSystemAddressRepository creates an empty system address repository.
func NewSystemAddressRepository() *SystemAddressRepository {
	return &SystemAddressRepository{items: newStore[model.SystemAddress]("systemaddress")}
}

var _ repository.SystemAddressRepository = (*SystemAddressRepository)(nil)

func (r *SystemAddressRepository) GetAll(_ context.Context) ([]*model.SystemAddress, error) {
	addresses := r.items.all()
	slices.SortFunc(addresses, func(a, b *model.SystemAddress) int { return strings.Compare(a.Address, b.Address) })

	return addresses, nil
}

func (r *SystemAddressRepository) GetByID(_ context.Context, id uint) (*model.SystemAddress, error) {
	return r.items.get(id)
}

func (r *SystemAddressRepository) Save(_ context.Context, address *model.SystemAddress) (*model.SystemAddress, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.taken(address); err != nil {
		return nil, err
	}

	return r.items.add(address, func(a *model.SystemAddress, id uint) { a.ID = id }), nil
}

func (r *SystemAddressRepository) Update(_ context.Context, address *model.SystemAddress) (*model.SystemAddress, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.taken(address); err != nil {
		return nil, err
	}

	return r.items.update(address.ID, address)
}

func (r *SystemAddressRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

func (r *SystemAddressRepository) CountForQueue(_ context.Context, queueID uint) (int, error) {
	count := 0

	for _, address := range r.items.all() {
		if address.QueueID != nil && *address.QueueID == queueID {
			count++
		}
	}

	return count, nil
}

// taken refuses an address another system address has.
func (r *SystemAddressRepository) taken(address *model.SystemAddress) error {
	for _, other := range r.items.all() {
		if other.ID != address.ID && other.Address == address.Address {
			return apperror.Conflictf("the system address %q exists already", address.Address).
				WithCode("systemAddressTaken", address.Address)
		}
	}

	return nil
}
