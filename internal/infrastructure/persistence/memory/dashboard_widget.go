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
