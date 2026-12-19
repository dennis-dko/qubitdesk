package memory

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailFilterRepository keeps mail filters in memory, with the database's rule
// that a name is one filter's.
type MailFilterRepository struct {
	items *store[model.MailFilter]
}

// NewMailFilterRepository creates an empty mail filter repository.
func NewMailFilterRepository() *MailFilterRepository {
	return &MailFilterRepository{items: newStore[model.MailFilter]("mailfilter")}
}

var _ repository.MailFilterRepository = (*MailFilterRepository)(nil)

func (r *MailFilterRepository) List(context.Context) ([]*model.MailFilter, error) {
	return r.items.all(), nil
}

func (r *MailFilterRepository) GetByID(_ context.Context, id uint) (*model.MailFilter, error) {
	return r.items.get(id)
}

func (r *MailFilterRepository) Save(_ context.Context, filter *model.MailFilter) (*model.MailFilter, error) {
	if err := r.nameTaken(filter); err != nil {
		return nil, err
	}

	kept := *filter
	kept.Conditions = slices.Clone(filter.Conditions)

	return r.items.add(&kept, func(f *model.MailFilter, id uint) { f.ID = id }), nil
}

func (r *MailFilterRepository) Update(_ context.Context, filter *model.MailFilter) (*model.MailFilter, error) {
	if err := r.nameTaken(filter); err != nil {
		return nil, err
	}

	kept := *filter
	kept.Conditions = slices.Clone(filter.Conditions)

	return r.items.update(filter.ID, &kept)
}

func (r *MailFilterRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

// nameTaken refuses a name another filter has, as the database's unique index
// does - case and all, as the index compares on SQLite and PostgreSQL.
func (r *MailFilterRepository) nameTaken(filter *model.MailFilter) error {
	for _, other := range r.items.all() {
		if other.ID != filter.ID && strings.TrimSpace(other.Name) == strings.TrimSpace(filter.Name) {
			return apperror.Conflictf("a mail filter named %q already exists", filter.Name).
				WithCode("mailFilterNameTaken", filter.Name)
		}
	}

	return nil
}
