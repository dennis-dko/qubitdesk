package memory

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DashboardWidgetRepository keeps the widgets of the overview in memory.
type DashboardWidgetRepository struct {
	mu      sync.Mutex
	widgets map[uint]model.DashboardWidget
	next    uint
}

// NewDashboardWidgetRepository creates an empty repository.
func NewDashboardWidgetRepository() *DashboardWidgetRepository {
	return &DashboardWidgetRepository{widgets: map[uint]model.DashboardWidget{}, next: 1}
}

var _ repository.DashboardWidgetRepository = (*DashboardWidgetRepository)(nil)

func (r *DashboardWidgetRepository) List(_ context.Context, userID uint) ([]*model.DashboardWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	widgets := make([]*model.DashboardWidget, 0)

	for _, widget := range r.widgets {
		if widget.UserID == userID {
			found := widget
			widgets = append(widgets, &found)
		}
	}

	slices.SortFunc(widgets, func(a, b *model.DashboardWidget) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return widgets, nil
}

func (r *DashboardWidgetRepository) Save(_ context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	saved := *widget
	saved.ID = r.next
	r.next++

	for _, other := range r.widgets {
		if other.UserID == widget.UserID {
			saved.Position = max(saved.Position, other.Position)
		}
	}

	saved.Position++
	r.widgets[saved.ID] = saved

	return &saved, nil
}

func (r *DashboardWidgetRepository) Update(_ context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	kept, ok := r.widgets[widget.ID]
	if !ok || kept.UserID != widget.UserID {
		return nil, apperror.NotFound("widget", strconv.FormatUint(uint64(widget.ID), 10))
	}

	changed := *widget
	changed.Position = kept.Position
	r.widgets[changed.ID] = changed

	return &changed, nil
}

func (r *DashboardWidgetRepository) Delete(_ context.Context, id, userID uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if widget, ok := r.widgets[id]; !ok || widget.UserID != userID {
		return apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	delete(r.widgets, id)

	return nil
}

func (r *DashboardWidgetRepository) Arrange(_ context.Context, userID uint, ids []uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for at, id := range ids {
		if widget, ok := r.widgets[id]; ok && widget.UserID == userID {
			widget.Position = at + 1
			r.widgets[id] = widget
		}
	}

	return nil
}

// RoleDashboardRepository keeps the roles' dashboards in memory, over the
// accounts' widgets a role's are adopted into.
type RoleDashboardRepository struct {
	mu      sync.Mutex
	widgets map[uint]model.DashboardWidget
	next    uint
	own     *DashboardWidgetRepository
}

// NewRoleDashboardRepository creates an empty repository adopting into own.
func NewRoleDashboardRepository(own *DashboardWidgetRepository) *RoleDashboardRepository {
	return &RoleDashboardRepository{widgets: map[uint]model.DashboardWidget{}, next: 1, own: own}
}

var _ repository.RoleDashboardRepository = (*RoleDashboardRepository)(nil)

func (r *RoleDashboardRepository) List(_ context.Context, roleID uint) ([]*model.DashboardWidget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	widgets := make([]*model.DashboardWidget, 0)

	for _, widget := range r.widgets {
		if widget.RoleID == roleID {
			found := widget
			widgets = append(widgets, &found)
		}
	}

	slices.SortFunc(widgets, func(a, b *model.DashboardWidget) int {
		if c := cmp.Compare(a.Position, b.Position); c != 0 {
			return c
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return widgets, nil
}

func (r *RoleDashboardRepository) Replace(_ context.Context, roleID uint, widgets []*model.DashboardWidget) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for id, widget := range r.widgets {
		if widget.RoleID == roleID {
			delete(r.widgets, id)
		}
	}

	for at, widget := range widgets {
		kept := *widget
		kept.ID, kept.UserID, kept.RoleID, kept.Position = r.next, 0, roleID, at+1
		r.next++
		r.widgets[kept.ID] = kept
	}

	return nil
}

func (r *RoleDashboardRepository) Adopt(ctx context.Context, roleID, userID uint) error {
	mine, err := r.own.List(ctx, userID)
	if err != nil || len(mine) > 0 {
		return err
	}

	role, err := r.List(ctx, roleID)
	if err != nil {
		return err
	}

	for _, widget := range role {
		copied := *widget
		copied.ID, copied.RoleID, copied.UserID = 0, 0, userID

		if _, err := r.own.Save(ctx, &copied); err != nil {
			return err
		}
	}

	return nil
}
