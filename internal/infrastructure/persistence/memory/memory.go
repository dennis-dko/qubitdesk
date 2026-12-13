package memory

import (
	"context"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/dennis-dko/timepulse/internal/domain/model"
	"github.com/dennis-dko/timepulse/internal/domain/repository"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// store is the shared bookkeeping behind the in-memory repositories: a
// monotonic id counter plus a mutex, since handlers run concurrently.
type store[T any] struct {
	mu     sync.RWMutex
	items  map[uint]*T
	nextID uint
	entity string
}

func newStore[T any](entity string) *store[T] {
	return &store[T]{items: make(map[uint]*T), nextID: 1, entity: entity}
}

func (s *store[T]) add(item *T, setID func(*T, uint)) *T {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored := *item
	setID(&stored, s.nextID)
	s.items[s.nextID] = &stored
	s.nextID++

	// Hand back a copy so callers cannot mutate stored state by accident.
	out := stored

	return &out
}

func (s *store[T]) get(id uint) (*T, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	item, ok := s.items[id]
	if !ok {
		return nil, apperror.NotFound(s.entity, strconv.FormatUint(uint64(id), 10))
	}

	out := *item

	return &out, nil
}

func (s *store[T]) all() []*T {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Iterate ids in ascending order so results are stable across calls;
	// ranging a map directly would return a different order each time.
	out := make([]*T, 0, len(s.items))
	for id := uint(1); id < s.nextID; id++ {
		if item, ok := s.items[id]; ok {
			copied := *item
			out = append(out, &copied)
		}
	}

	return out
}

func (s *store[T]) update(id uint, item *T) (*T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.items[id]; !ok {
		return nil, apperror.NotFound(s.entity, strconv.FormatUint(uint64(id), 10))
	}

	stored := *item
	s.items[id] = &stored
	out := stored

	return &out, nil
}

// change applies apply to the stored item while holding the lock, so two
// changes at once each keep the other's.
func (s *store[T]) change(id uint, apply func(*T) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.items[id]
	if !ok {
		return apperror.NotFound(s.entity, strconv.FormatUint(uint64(id), 10))
	}

	return apply(item)
}

func (s *store[T]) delete(id uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.items[id]; !ok {
		return apperror.NotFound(s.entity, strconv.FormatUint(uint64(id), 10))
	}

	delete(s.items, id)

	return nil
}

// TimerRepository is an in-memory repository.TimerRepository.
//
// Keyed by user rather than by an id of its own, because a person has at most one
// clock running - which is what the real table says too, with user_id as its
// primary key.
type TimerRepository struct {
	mu     sync.RWMutex
	timers map[uint]model.RunningTimer
}

// NewTimerRepository creates an empty one.
func NewTimerRepository() *TimerRepository {
	return &TimerRepository{timers: map[uint]model.RunningTimer{}}
}

var _ repository.TimerRepository = (*TimerRepository)(nil)

func (r *TimerRepository) Get(_ context.Context, userID uint) (*model.RunningTimer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	timer, running := r.timers[userID]
	if !running {
		// Nothing running is a normal state, not an error.
		return nil, nil
	}

	found := timer

	return &found, nil
}

func (r *TimerRepository) Start(_ context.Context, timer *model.RunningTimer) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.timers[timer.UserID] = *timer

	return nil
}

func (r *TimerRepository) MoveStart(_ context.Context, userID uint, startedAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	timer, running := r.timers[userID]
	if !running {
		return nil
	}

	timer.StartedAt = startedAt
	r.timers[userID] = timer

	return nil
}

func (r *TimerRepository) Clear(_ context.Context, userID uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.timers, userID)

	return nil
}

func (r *TimerRepository) CountByProject(_ context.Context, projectID uint) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var count int

	for _, timer := range r.timers {
		if timer.ProjectID != nil && *timer.ProjectID == projectID {
			count++
		}
	}

	return count, nil
}

// ProjectRepository is an in-memory repository.ProjectRepository.
type ProjectRepository struct{ store *store[model.Project] }

// NewProjectRepository creates an empty in-memory project repository.
func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{store: newStore[model.Project]("project")}
}

var _ repository.ProjectRepository = (*ProjectRepository)(nil)

func (r *ProjectRepository) Save(_ context.Context, project *model.Project) (*model.Project, error) {
	return r.store.add(project, func(p *model.Project, id uint) { p.ID = id }), nil
}

func (r *ProjectRepository) GetByID(_ context.Context, id uint) (*model.Project, error) {
	return r.store.get(id)
}

func (r *ProjectRepository) GetAll(_ context.Context) ([]*model.Project, error) {
	return r.store.all(), nil
}

func (r *ProjectRepository) GetByOwner(_ context.Context, ownerID uint) ([]*model.Project, error) {
	owned := make([]*model.Project, 0)

	for _, project := range r.store.all() {
		if project.OwnerID != nil && *project.OwnerID == ownerID {
			owned = append(owned, project)
		}
	}

	return owned, nil
}

func (r *ProjectRepository) Update(_ context.Context, project *model.Project) (*model.Project, error) {
	return r.store.update(project.ID, project)
}

func (r *ProjectRepository) Delete(_ context.Context, id uint) error {
	return r.store.delete(id)
}

// SessionRepository keeps signed-in sessions in memory.
//
// Written so the unit tests can reach the real sign-in path. Without it,
// AuthService.Authenticate was the only way for a test to turn an address and a
// password into a principal - a second implementation of the password check that
// the application itself never called, so the tests were proving something about
// code nobody ran. Whether a wrong password is refused is a question about
// SessionService, and now they can ask it there.
//
// Keyed by the stored hash rather than by an id, because that is the only way a
// session is ever looked up: the browser presents a token and the hash of it is
// the whole of what identifies the row.
type SessionRepository struct {
	mu       sync.RWMutex
	sessions map[string]*model.Session
}

// NewSessionRepository creates an empty session store.
func NewSessionRepository() *SessionRepository {
	return &SessionRepository{sessions: make(map[string]*model.Session)}
}

var _ repository.SessionRepository = (*SessionRepository)(nil)

func (r *SessionRepository) Save(_ context.Context, session *model.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Copied in, so a caller that reuses its struct cannot rewrite what is stored.
	stored := *session
	r.sessions[session.TokenHash] = &stored

	return nil
}

func (r *SessionRepository) Get(_ context.Context, tokenHash string) (*model.Session, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	session, ok := r.sessions[tokenHash]
	if !ok {
		return nil, apperror.NotFound("session", tokenHash)
	}

	out := *session

	return &out, nil
}

// Touch records that the session was used, for the idle timeout to measure
// against.
func (r *SessionRepository) Touch(_ context.Context, tokenHash string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	session, ok := r.sessions[tokenHash]
	if !ok {
		return apperror.NotFound("session", tokenHash)
	}

	session.LastSeenAt = at

	return nil
}

func (r *SessionRepository) Delete(_ context.Context, tokenHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.sessions, tokenHash)

	return nil
}

func (r *SessionRepository) DeleteForUser(_ context.Context, userID uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for hash, session := range r.sessions {
		if session.UserID == userID {
			delete(r.sessions, hash)
		}
	}

	return nil
}

func (r *SessionRepository) DeleteForUserExcept(
	_ context.Context,
	userID uint,
	keepTokenHash string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for hash, session := range r.sessions {
		if session.UserID == userID && hash != keepTokenHash {
			delete(r.sessions, hash)
		}
	}

	return nil
}

func (r *SessionRepository) DeleteOpenedBy(_ context.Context, tokenID, userID uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for hash, session := range r.sessions {
		if session.APITokenID == tokenID && session.UserID == userID {
			delete(r.sessions, hash)
		}
	}

	return nil
}

func (r *SessionRepository) DeleteExpired(_ context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var removed int64

	now := time.Now()

	for hash, session := range r.sessions {
		if session.Expired(now) {
			delete(r.sessions, hash)

			removed++
		}
	}

	return removed, nil
}

// DirectoryRunRepository keeps what each directory synchronisation changed.
type DirectoryRunRepository struct{ store *store[model.DirectoryRun] }

// NewDirectoryRunRepository creates an empty run store.
func NewDirectoryRunRepository() *DirectoryRunRepository {
	return &DirectoryRunRepository{store: newStore[model.DirectoryRun]("directory run")}
}

var _ repository.DirectoryRunRepository = (*DirectoryRunRepository)(nil)

func (r *DirectoryRunRepository) Record(_ context.Context, run *model.DirectoryRun) error {
	stored := r.store.add(run, func(stored *model.DirectoryRun, id uint) { stored.ID = id })
	run.ID = stored.ID

	return nil
}

// Latest is newest first by when a run happened, and by id within the same
// moment, as the SQL repository orders it.
func (r *DirectoryRunRepository) Latest(_ context.Context, limit int) ([]*model.DirectoryRun, error) {
	runs := r.store.all()

	sort.SliceStable(runs, func(i, j int) bool {
		if !runs[i].RanAt.Equal(runs[j].RanAt) {
			return runs[i].RanAt.After(runs[j].RanAt)
		}

		return runs[i].ID > runs[j].ID
	})

	if len(runs) > limit {
		runs = runs[:limit]
	}

	return runs, nil
}
