package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// DashboardWidgetRepository keeps the widgets agents put on their overview.
// Every method names the account whose widgets it reads or changes, so that
// one account's widget is not found by another.
type DashboardWidgetRepository interface {
	// List reads an account's widgets in the order they stand.
	List(ctx context.Context, userID uint) ([]*model.DashboardWidget, error)

	// Save stores a new widget after the account's others.
	Save(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error)

	// Update changes one of an account's widgets; another account's is not found.
	Update(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error)

	// Delete removes one of an account's widgets; another account's is not found.
	Delete(ctx context.Context, id, userID uint) error

	// Arrange puts an account's widgets in the order given, which names each
	// of them once.
	Arrange(ctx context.Context, userID uint, ids []uint) error
}
