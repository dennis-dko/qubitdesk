package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ConfigItemFilter narrows a listing of configuration items.
type ConfigItemFilter struct {
	// IDs narrow it to these items, when given.
	IDs []uint

	// ClassIDs narrows it to the items of these classes, when given: a reference
	// to another item may point at items of several.
	ClassIDs []uint

	// DeploymentStateIDs and IncidentStateIDs narrow it to the items in one of
	// these states, when given.
	DeploymentStateIDs []uint
	IncidentStateIDs   []uint

	// Words narrow it to items whose name or number holds every one of them, case
	// aside and not all in the same one. An asterisk in a word stands for whatever
	// is said there.
	Words []string

	// ContactID and OrganisationID narrow it to items that name the contact or the
	// organisation - either of them, where both are given - as the version they
	// stand at says, in an attribute of that type of the definition it was written
	// under.
	ContactID      uint
	OrganisationID uint

	Sort ConfigItemSort

	// Limit and Page choose the page: Limit items, the first page being 1.
	Limit int
	Page  int
}

// ConfigItemSort orders a listing of items; the zero value is by name from the
// first letter. Descending turns that round, and whatever else it runs by.
type ConfigItemSort struct {
	By         ConfigItemSortKey
	Descending bool

	// Order are the ids of every class or state in the order what is written for
	// them reads, for a listing ordered by one of these, as TicketSort's are.
	Order []uint
}

// ConfigItemSortKey is what a listing of items is ordered by.
type ConfigItemSortKey string

// What a listing of items can be ordered by. A class and a state are ordered by
// ConfigItemSort.Order, and who changed an item last by the name shown for them,
// the items of an erased account last whichever way the rest runs. Items alike in
// it come by name and then by id, so that no page shuffles between two reads.
const (
	ItemsByName            ConfigItemSortKey = ""
	ItemsByNumber          ConfigItemSortKey = "number"
	ItemsByClass           ConfigItemSortKey = "class"
	ItemsByDeploymentState ConfigItemSortKey = "deploymentState"
	ItemsByIncidentState   ConfigItemSortKey = "incidentState"
	ItemsByChanged         ConfigItemSortKey = "changed"
	ItemsByChangedBy       ConfigItemSortKey = "changedBy"
)

// ConfigItemSortKeys are what a listing of items can be ordered by.
func ConfigItemSortKeys() []ConfigItemSortKey {
	return []ConfigItemSortKey{
		ItemsByName, ItemsByNumber, ItemsByClass, ItemsByDeploymentState, ItemsByIncidentState, ItemsByChanged,
		ItemsByChangedBy,
	}
}

// ConfigItemRepository keeps the configuration items and their versions. A
// version is written once and never changed: a change to an item is its next
// version.
type ConfigItemRepository interface {
	// List is one page of the items the filter allows, in the order it says, and
	// how many it allows altogether.
	List(ctx context.Context, filter ConfigItemFilter) ([]*model.ConfigItem, uint, error)

	// Breakdown counts the items the filter allows by their class and the two
	// states they are in. Its order and its page say nothing here.
	Breakdown(ctx context.Context, filter ConfigItemFilter) ([]model.ConfigItemCount, error)

	GetByID(ctx context.Context, id uint) (*model.ConfigItem, error)

	// Versions is every version of an item, the newest first.
	Versions(ctx context.Context, itemID uint) ([]*model.ConfigItemVersion, error)

	// Version is one version by its own id.
	Version(ctx context.Context, id uint) (*model.ConfigItemVersion, error)

	// Create writes an item and its first version in one transaction, the item's
	// number given by numberOf from its id, and answers the item as stored.
	Create(
		ctx context.Context,
		item *model.ConfigItem,
		first *model.ConfigItemVersion,
		numberOf func(id uint) string,
	) (*model.ConfigItem, error)

	// AddVersion writes an item's next version and carries what it says - its
	// name and its states - onto the item, in one transaction. One based on
	// another, named by its id, is written only while the item still stands at
	// that one: somebody may have written a newer one since it was read, and then
	// theirs stands and nothing is written. One based on none, 0, is written
	// whatever the item stands at. It answers whether it wrote.
	AddVersion(ctx context.Context, version *model.ConfigItemVersion, basedOn uint) (bool, error)

	// Delete removes an item with every version of it.
	Delete(ctx context.Context, id uint) error
}
