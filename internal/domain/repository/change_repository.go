package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// ChangeFilter narrows a listing of changes.
type ChangeFilter struct {
	// Words narrow it to changes that hold every one of them in the title, the
	// number, the description or the justification, case aside and not all in the same
	// one. An asterisk in a word stands for whatever is said there.
	Words []string

	// IDs narrow it to these changes, and the others to changes in one of these
	// states, of one of these categories, impacts or priorities, when given.
	IDs         []uint
	StateIDs    []uint
	CategoryIDs []uint
	ImpactIDs   []uint
	PriorityIDs []uint

	// ManagerID and BuilderID narrow it to what that account manages or builds, and
	// ManagerOrBuilderID to what it does one or the other of, when given.
	ManagerID          uint
	BuilderID          uint
	ManagerOrBuilderID uint

	// AgentID narrows it to changes with a work order given to that account, and
	// where AgentStateIDs name any, one in one of these states.
	AgentID       uint
	AgentStateIDs []uint

	Sort ChangeSort

	// Limit and Page choose the page: Limit changes, the first page being 1.
	Limit int
	Page  int
}

// ChangeSort orders a listing of changes; the zero value is the one changed last
// first. Ascending runs from the earliest moment, the lowest number or the first
// letter, and its absence the other way, as TicketSort's does.
type ChangeSort struct {
	By        ChangeSortKey
	Ascending bool

	// Order are the ids of every value of the list a state, a priority, a category
	// or an impact is picked from, in the order their words read, for a listing
	// ordered by one of these.
	Order []uint
}

// ChangeSortKey is what a listing of changes is ordered by.
type ChangeSortKey string

// What a listing of changes can be ordered by. What comes of the general catalog is
// ordered by ChangeSort.Order, whoever manages or builds a change by their name, and
// when it is planned as model.ScheduleOf reads it off its work orders. A change that
// says nothing there - unmanaged, planned for no moment - comes last whichever way
// the rest runs. Changes alike in it come the one changed last first, and then by
// id, so that no page shuffles between two reads.
const (
	ChangesByChanged      ChangeSortKey = ""
	ChangesByNumber       ChangeSortKey = "number"
	ChangesByTitle        ChangeSortKey = "title"
	ChangesByState        ChangeSortKey = "state"
	ChangesByPriority     ChangeSortKey = "priority"
	ChangesByCategory     ChangeSortKey = "category"
	ChangesByImpact       ChangeSortKey = "impact"
	ChangesByManager      ChangeSortKey = "manager"
	ChangesByBuilder      ChangeSortKey = "builder"
	ChangesByPlannedStart ChangeSortKey = "plannedStart"
	ChangesByPlannedEnd   ChangeSortKey = "plannedEnd"
	ChangesByRequested    ChangeSortKey = "requested"
	ChangesByWorkOrders   ChangeSortKey = "workOrders"
)

// ChangeSortKeys are what a listing of changes can be ordered by.
func ChangeSortKeys() []ChangeSortKey {
	return []ChangeSortKey{
		ChangesByChanged, ChangesByNumber, ChangesByTitle, ChangesByState, ChangesByPriority, ChangesByCategory,
		ChangesByImpact, ChangesByManager, ChangesByBuilder, ChangesByPlannedStart, ChangesByPlannedEnd,
		ChangesByRequested, ChangesByWorkOrders,
	}
}

// ChangeRepository keeps the changes, the state machine for them and the matrix
// of category and impact.
type ChangeRepository interface {
	// List is one page of the changes the filter allows, in the order it says, and
	// how many it allows altogether.
	List(ctx context.Context, filter ChangeFilter) ([]*model.Change, uint, error)

	// Breakdown counts the changes the filter allows by the state they are in, by its
	// id. Its order and its page say nothing here.
	Breakdown(ctx context.Context, filter ChangeFilter) ([]model.ChangeCount, error)

	GetByID(ctx context.Context, id uint) (*model.Change, error)

	// Create writes a change and numbers it by numberOf from its id, with the work
	// orders it begins with in the order given, all in one transaction.
	Create(ctx context.Context, change *model.Change, orders []*model.WorkOrder,
		numberOf func(id uint) string) (*model.Change, error)

	Update(ctx context.Context, change *model.Change) (*model.Change, error)
	Delete(ctx context.Context, id uint) error

	// Transitions is every step the state machine allows.
	Transitions(ctx context.Context) ([]model.StateTransition, error)

	// Priority is the priority the matrix gives a category and an impact, or
	// not found where it gives none.
	Priority(ctx context.Context, categoryID, impactID uint) (uint, error)
}
