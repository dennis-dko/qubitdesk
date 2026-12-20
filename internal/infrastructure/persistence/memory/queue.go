package memory

import (
	"context"
	"slices"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// QueueRepository keeps queues in memory, with the database's one rule about
// them: no two share a name. How many tickets a queue holds is whatever a test
// says with UseInTickets, for the reason the catalog's counts are.
type QueueRepository struct {
	items *store[model.Queue]

	mu        sync.Mutex
	tickets   map[uint]int
	followers map[uint][]uint
}

// NewQueueRepository creates an empty queue repository.
func NewQueueRepository() *QueueRepository {
	return &QueueRepository{items: newStore[model.Queue]("queue"), tickets: map[uint]int{}, followers: map[uint][]uint{}}
}

// Follow makes the agent with userID one who chose the queue as theirs.
func (r *QueueRepository) Follow(queueID, userID uint) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.followers[queueID] = append(r.followers[queueID], userID)
}

func (r *QueueRepository) Followers(_ context.Context, id uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.followers[id]), nil
}

func (r *QueueRepository) FollowedBy(_ context.Context, userID uint) ([]uint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	followed := make([]uint, 0)

	for queueID, followers := range r.followers {
		if slices.Contains(followers, userID) {
			followed = append(followed, queueID)
		}
	}

	slices.Sort(followed)

	return followed, nil
}

func (r *QueueRepository) SetFollowed(_ context.Context, userID uint, queueIDs []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for queueID, followers := range r.followers {
		r.followers[queueID] = slices.DeleteFunc(followers, func(id uint) bool { return id == userID })
	}

	for _, queueID := range queueIDs {
		r.followers[queueID] = append(r.followers[queueID], userID)
	}

	return nil
}

var _ repository.QueueRepository = (*QueueRepository)(nil)

// UseInTickets makes the queue with this id look as if it held count tickets.
func (r *QueueRepository) UseInTickets(id uint, count int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.tickets[id] = count
}

func (r *QueueRepository) GetAll(_ context.Context) ([]*model.Queue, error) {
	return r.items.all(), nil
}

func (r *QueueRepository) GetByID(_ context.Context, id uint) (*model.Queue, error) {
	return r.items.get(id)
}

func (r *QueueRepository) Save(_ context.Context, queue *model.Queue) (*model.Queue, error) {
	if err := r.taken(queue); err != nil {
		return nil, err
	}

	stored := *queue
	stored.Access = slices.Clone(queue.Access)

	return r.items.add(&stored, func(q *model.Queue, id uint) { q.ID = id }), nil
}

func (r *QueueRepository) Update(_ context.Context, queue *model.Queue) (*model.Queue, error) {
	if err := r.taken(queue); err != nil {
		return nil, err
	}

	stored := *queue
	stored.Access = slices.Clone(queue.Access)

	return r.items.update(queue.ID, &stored)
}

func (r *QueueRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

func (r *QueueRepository) CountTickets(_ context.Context, id uint) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.tickets[id], nil
}

func (r *QueueRepository) CountChildren(_ context.Context, id uint) (int, error) {
	children := 0

	for _, queue := range r.items.all() {
		if queue.ParentID != nil && *queue.ParentID == id {
			children++
		}
	}

	return children, nil
}

// taken refuses a queue whose name another queue has, as the table's unique
// column does.
func (r *QueueRepository) taken(queue *model.Queue) error {
	for _, other := range r.items.all() {
		if other.ID != queue.ID && other.Name == queue.Name {
			return apperror.Conflictf("a queue named %q already exists", queue.Name).
				WithCode("queueNameTaken", queue.Name)
		}
	}

	return nil
}

// CountForSystemAddress reports how many queues send from the address.
func (r *QueueRepository) CountForSystemAddress(_ context.Context, addressID uint) (int, error) {
	count := 0

	for _, queue := range r.items.all() {
		if queue.SystemAddressID != nil && *queue.SystemAddressID == addressID {
			count++
		}
	}

	return count, nil
}
