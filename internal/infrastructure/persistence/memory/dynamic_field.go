package memory

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DynamicFieldRepository keeps the dynamic fields in memory, with the
// database's one rule about them - no two share a name. How many records hold
// a field's values is whatever a test says with UseInRecords, for the reason a
// queue's tickets are.
type DynamicFieldRepository struct {
	items *store[model.DynamicField]

	mu   sync.Mutex
	used map[uint]int
}

// NewDynamicFieldRepository creates an empty repository.
func NewDynamicFieldRepository() *DynamicFieldRepository {
	return &DynamicFieldRepository{items: newStore[model.DynamicField]("field"), used: map[uint]int{}}
}

var _ repository.DynamicFieldRepository = (*DynamicFieldRepository)(nil)

// UseInRecords says that count records hold a value of the field.
func (r *DynamicFieldRepository) UseInRecords(fieldID uint, count int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.used[fieldID] = count
}

func (r *DynamicFieldRepository) GetAll(_ context.Context) ([]*model.DynamicField, error) {
	fields := r.items.all()

	slices.SortFunc(fields, func(a, b *model.DynamicField) int {
		return cmp.Or(cmp.Compare(a.Object, b.Object), cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name))
	})

	return fields, nil
}

func (r *DynamicFieldRepository) GetByID(_ context.Context, id uint) (*model.DynamicField, error) {
	return r.items.get(id)
}

func (r *DynamicFieldRepository) Save(_ context.Context, field *model.DynamicField) (*model.DynamicField, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, other := range r.items.all() {
		if other.Name == field.Name {
			return nil, apperror.Conflictf("a field named %q exists already", field.Name).
				WithCode("fieldNameTaken", field.Name)
		}
	}

	return r.items.add(field, func(f *model.DynamicField, id uint) { f.ID = id }), nil
}

func (r *DynamicFieldRepository) Update(_ context.Context, field *model.DynamicField) (*model.DynamicField, error) {
	return r.items.update(field.ID, field)
}

func (r *DynamicFieldRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

func (r *DynamicFieldRepository) CountValues(_ context.Context, id uint) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.used[id], nil
}
