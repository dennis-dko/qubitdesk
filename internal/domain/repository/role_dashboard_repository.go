package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// RoleDashboardRepository keeps the dashboard each role starts its agents
// with: widgets as an agent's are, held by the role (RoleID) rather than by an
// account, and set whole - an administrator offers a dashboard they arranged
// as theirs to a role, in place of what the role offered before.
type RoleDashboardRepository interface {
	// List reads a role's widgets in the order they stand.
	List(ctx context.Context, roleID uint) ([]*model.DashboardWidget, error)

	// Replace puts widgets in place of a role's, in their order and in one
	// transaction, so that no agent sees half the old dashboard and half the
	// new; none leaves the role offering nothing.
	Replace(ctx context.Context, roleID uint, widgets []*model.DashboardWidget) error

	// Adopt makes a role's widgets an account's own, in their order, while the
	// account has none of its own - in one transaction, so that two presses do
	// not make two copies.
	Adopt(ctx context.Context, roleID, userID uint) error
}
