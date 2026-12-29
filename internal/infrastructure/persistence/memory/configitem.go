package memory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ConfigItemRepository keeps the configuration items and their versions in
// memory, carrying the newest version onto its item as the database does.
type ConfigItemRepository struct {
	mu          sync.Mutex
	items       *store[model.ConfigItem]
	versions    *store[model.ConfigItemVersion]
	definitions *ClassDefinitionRepository
}

// NewConfigItemRepository creates a store holding no item, which reads what an
// item names under the definitions given.
func NewConfigItemRepository(definitions *ClassDefinitionRepository) *ConfigItemRepository {
	return &ConfigItemRepository{
		items:       newStore[model.ConfigItem]("configitem"),
		versions:    newStore[model.ConfigItemVersion]("configitemversion"),
		definitions: definitions,
	}
}

var _ repository.ConfigItemRepository = (*ConfigItemRepository)(nil)

// itemOrders compare two items by what a listing can be ordered by here. Who
// changed one last is ordered by a name another repository holds, and answering in
// some other order would pass for the right one.
var itemOrders = map[repository.ConfigItemSortKey]func(sort repository.ConfigItemSort, a, b *model.ConfigItem) int{
	repository.ItemsByName: func(_ repository.ConfigItemSort, a, b *model.ConfigItem) int { return byItemName(a, b) },
	repository.ItemsByNumber: func(_ repository.ConfigItemSort, a, b *model.ConfigItem) int {
		return cmp.Compare(a.ID, b.ID)
	},
	repository.ItemsByClass: func(sort repository.ConfigItemSort, a, b *model.ConfigItem) int {
		return cmp.Compare(slices.Index(sort.Order, a.ClassID), slices.Index(sort.Order, b.ClassID))
	},
	repository.ItemsByDeploymentState: func(sort repository.ConfigItemSort, a, b *model.ConfigItem) int {
		return cmp.Compare(slices.Index(sort.Order, a.DeploymentStateID), slices.Index(sort.Order, b.DeploymentStateID))
	},
	repository.ItemsByIncidentState: func(sort repository.ConfigItemSort, a, b *model.ConfigItem) int {
		return cmp.Compare(slices.Index(sort.Order, a.IncidentStateID), slices.Index(sort.Order, b.IncidentStateID))
	},
	repository.ItemsByChanged: func(_ repository.ConfigItemSort, a, b *model.ConfigItem) int {
		return a.ChangedAt.Compare(b.ChangedAt)
	},
}

// byItemName compares two items by name, and by id where they are called the same.
func byItemName(a, b *model.ConfigItem) int {
	return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
}

func (r *ConfigItemRepository) List(
	_ context.Context,
	filter repository.ConfigItemFilter,
) ([]*model.ConfigItem, uint, error) {
	order, known := itemOrders[filter.Sort.By]
	if !known {
		return nil, 0, apperror.Internal(fmt.Errorf("the in-memory items cannot be ordered by %q", filter.Sort.By))
	}

	items := r.allowed(filter)

	slices.SortFunc(items, func(a, b *model.ConfigItem) int {
		if filter.Sort.Descending {
			return cmp.Or(order(filter.Sort, b, a), byItemName(a, b))
		}

		return cmp.Or(order(filter.Sort, a, b), byItemName(a, b))
	})

	total := uint(len(items))
	page := max(filter.Page, 1)
	from := min((page-1)*filter.Limit, len(items))
	to := min(from+filter.Limit, len(items))

	return items[from:to], total, nil
}

func (r *ConfigItemRepository) Breakdown(
	_ context.Context,
	filter repository.ConfigItemFilter,
) ([]model.ConfigItemCount, error) {
	return model.CountItems(r.allowed(filter)), nil
}

// allowed is every item a filter allows, in no order it says.
func (r *ConfigItemRepository) allowed(filter repository.ConfigItemFilter) []*model.ConfigItem {
	return slices.DeleteFunc(r.items.all(), func(item *model.ConfigItem) bool {
		for _, narrowed := range []struct {
			ids []uint
			id  uint
		}{
			{filter.IDs, item.ID}, {filter.ClassIDs, item.ClassID}, {filter.DeploymentStateIDs, item.DeploymentStateID},
			{filter.IncidentStateIDs, item.IncidentStateID},
		} {
			if len(narrowed.ids) > 0 && !slices.Contains(narrowed.ids, narrowed.id) {
				return true
			}
		}

		for _, word := range filter.Words {
			if word = strings.ToLower(word); !holds(item.Name, word) && !holds(item.Number, word) {
				return true
			}
		}

		return (filter.ContactID != 0 || filter.OrganisationID != 0) &&
			!r.names(item, model.AttributeContact, filter.ContactID) &&
			!r.names(item, model.AttributeOrganisation, filter.OrganisationID)
	})
}

// names says whether the version an item stands at names a record of that type.
func (r *ConfigItemRepository) names(item *model.ConfigItem, kind model.AttributeType, id uint) bool {
	version, err := r.versions.get(item.VersionID)
	if err != nil {
		return false
	}

	definition, err := r.definitions.definitions.get(version.DefinitionID)

	return err == nil && definition.Names(version.Data, kind, id)
}

func (r *ConfigItemRepository) GetByID(_ context.Context, id uint) (*model.ConfigItem, error) {
	return r.items.get(id)
}

func (r *ConfigItemRepository) Versions(_ context.Context, itemID uint) ([]*model.ConfigItemVersion, error) {
	versions := slices.DeleteFunc(r.versions.all(), func(version *model.ConfigItemVersion) bool {
		return version.ItemID != itemID
	})

	slices.Reverse(versions)

	return versions, nil
}

func (r *ConfigItemRepository) Version(_ context.Context, id uint) (*model.ConfigItemVersion, error) {
	return r.versions.get(id)
}

func (r *ConfigItemRepository) Create(
	ctx context.Context,
	item *model.ConfigItem,
	first *model.ConfigItemVersion,
	numberOf func(id uint) string,
) (*model.ConfigItem, error) {
	r.mu.Lock()

	kept := *item
	kept.ChangedAt, kept.ChangedBy = item.CreatedAt, item.CreatedBy

	stored := r.items.add(&kept, func(i *model.ConfigItem, id uint) { i.ID = id })
	stored.Number = numberOf(stored.ID)

	if _, err := r.items.update(stored.ID, stored); err != nil {
		r.mu.Unlock()

		return nil, err
	}

	r.mu.Unlock()

	version := *first
	version.ItemID = stored.ID

	if _, err := r.AddVersion(ctx, &version, 0); err != nil {
		return nil, err
	}

	return r.items.get(stored.ID)
}

func (r *ConfigItemRepository) AddVersion(
	_ context.Context,
	version *model.ConfigItemVersion,
	basedOn uint,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	item, err := r.items.get(version.ItemID)
	if err != nil {
		return false, err
	}

	if basedOn != 0 && basedOn != item.VersionID {
		return false, nil
	}

	stored := r.versions.add(version, func(v *model.ConfigItemVersion, id uint) { v.ID = id })

	item.Name, item.DeploymentStateID, item.IncidentStateID = version.Name, version.DeploymentStateID,
		version.IncidentStateID
	item.VersionID, item.VersionCount = stored.ID, item.VersionCount+1
	item.ChangedAt, item.ChangedBy = version.CreatedAt, version.CreatedBy

	_, err = r.items.update(item.ID, item)

	return err == nil, err
}

func (r *ConfigItemRepository) Delete(_ context.Context, id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, err := r.items.get(id); err != nil {
		return err
	}

	for _, version := range r.versions.all() {
		if version.ItemID == id {
			_ = r.versions.delete(version.ID)
		}
	}

	return r.items.delete(id)
}
