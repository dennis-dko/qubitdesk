package sqldb

import (
	"context"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DashboardWidgetRepository keeps the widgets agents put on their overview in
// dashboard_widgets.
type DashboardWidgetRepository struct{ widgets widgetTable }

// NewDashboardWidgetRepository creates the repository over db.
func NewDashboardWidgetRepository(db DB, dialect string) *DashboardWidgetRepository {
	return &DashboardWidgetRepository{widgetTable{base{db: db, dialect: dialect}, "dashboard_widgets", "user_id"}}
}

var _ repository.DashboardWidgetRepository = (*DashboardWidgetRepository)(nil)

func (r *DashboardWidgetRepository) List(ctx context.Context, userID uint) ([]*model.DashboardWidget, error) {
	return r.widgets.list(ctx, userID)
}

func (r *DashboardWidgetRepository) Save(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	return r.widgets.save(ctx, widget, widget.UserID)
}

func (r *DashboardWidgetRepository) Update(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	return r.widgets.update(ctx, widget, widget.UserID)
}

func (r *DashboardWidgetRepository) Delete(ctx context.Context, id, userID uint) error {
	return r.widgets.delete(ctx, id, userID)
}

func (r *DashboardWidgetRepository) Arrange(ctx context.Context, userID uint, ids []uint) error {
	return r.widgets.arrange(ctx, userID, ids)
}

// RoleDashboardRepository keeps the dashboard each role starts its agents with
// in role_dashboard_widgets.
type RoleDashboardRepository struct{ widgets widgetTable }

// NewRoleDashboardRepository creates the repository over db.
func NewRoleDashboardRepository(db DB, dialect string) *RoleDashboardRepository {
	return &RoleDashboardRepository{widgetTable{base{db: db, dialect: dialect}, "role_dashboard_widgets", "role_id"}}
}

var _ repository.RoleDashboardRepository = (*RoleDashboardRepository)(nil)

func (r *RoleDashboardRepository) List(ctx context.Context, roleID uint) ([]*model.DashboardWidget, error) {
	return r.widgets.list(ctx, roleID)
}

// Replace deletes the role's widgets and writes the ones given in their
// order, in one transaction.
func (r *RoleDashboardRepository) Replace(ctx context.Context, roleID uint, widgets []*model.DashboardWidget) error {
	return r.widgets.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "DELETE FROM role_dashboard_widgets WHERE role_id = ?", roleID); err != nil {
			return apperror.Internal(err)
		}

		for at, widget := range widgets {
			if _, err := tx.exec(ctx, "INSERT INTO role_dashboard_widgets (role_id, search_id, kind, title, "+
				"rows_shown, breakdown, refresh_seconds, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
				roleID, widget.SearchID, string(widget.Kind), widget.Title, widget.Rows, widget.Breakdown,
				widget.RefreshSeconds, at+1); err != nil {
				return apperror.Internal(err)
			}
		}

		return nil
	})
}

// Adopt copies the role's widgets onto the account's overview in their order,
// in one transaction that first asks whether the account has widgets of its
// own already - so that two presses at once make one copy, not two.
func (r *RoleDashboardRepository) Adopt(ctx context.Context, roleID, userID uint) error {
	return r.widgets.withTx(ctx, func(tx base) error {
		var own int

		if err := tx.db.QueryRowContext(ctx, tx.rebind("SELECT COUNT(*) FROM dashboard_widgets WHERE user_id = ?"),
			userID).Scan(&own); err != nil {
			return apperror.Internal(err)
		}

		if own > 0 {
			return nil
		}

		if _, err := tx.exec(ctx, "INSERT INTO dashboard_widgets (user_id, search_id, kind, title, rows_shown, "+
			"breakdown, refresh_seconds, position) SELECT ?, search_id, kind, title, rows_shown, breakdown, "+
			"refresh_seconds, position FROM role_dashboard_widgets WHERE role_id = ?", userID, roleID); err != nil {
			return apperror.Internal(err)
		}

		return nil
	})
}

// widgetTable is one of the two tables widgets are kept in, and the column
// saying whose they are: an account's, or a role's. Both names are the
// constants the two constructors give, and nothing else reaches a statement.
type widgetTable struct {
	base

	table, owner string
}

const widgetColumns = "id, search_id, kind, title, rows_shown, breakdown, refresh_seconds, position"

func (w widgetTable) list(ctx context.Context, ownerID uint) ([]*model.DashboardWidget, error) {
	rows, err := w.db.QueryContext(ctx, w.rebind(
		"SELECT "+widgetColumns+" FROM "+w.table+" WHERE "+w.owner+" = ? ORDER BY position, id"), ownerID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	widgets := make([]*model.DashboardWidget, 0)

	for rows.Next() {
		var (
			widget model.DashboardWidget
			kind   string
		)

		if err := rows.Scan(&widget.ID, &widget.SearchID, &kind, &widget.Title, &widget.Rows, &widget.Breakdown,
			&widget.RefreshSeconds, &widget.Position); err != nil {
			return nil, apperror.Internal(err)
		}

		widget.Kind = model.WidgetKind(kind)
		w.own(&widget, ownerID)
		widgets = append(widgets, &widget)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return widgets, nil
}

// own says whose a widget read from the table is.
func (w widgetTable) own(widget *model.DashboardWidget, ownerID uint) {
	if w.owner == "role_id" {
		widget.RoleID = ownerID
	} else {
		widget.UserID = ownerID
	}
}

// save stores the widget after its owner's others, its place counted in the
// transaction that writes it.
func (w widgetTable) save(ctx context.Context, widget *model.DashboardWidget, ownerID uint) (*model.DashboardWidget, error) {
	var saved model.DashboardWidget

	err := w.withTx(ctx, func(tx base) error {
		var last int

		if err := tx.db.QueryRowContext(ctx, tx.rebind(
			"SELECT COALESCE(MAX(position), 0) FROM "+w.table+" WHERE "+w.owner+" = ?"), ownerID).
			Scan(&last); err != nil {
			return apperror.Internal(err)
		}

		saved = *widget
		saved.Position = last + 1

		id, err := tx.insert(ctx, "INSERT INTO "+w.table+" ("+w.owner+", search_id, kind, title, rows_shown, "+
			"breakdown, refresh_seconds, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			ownerID, saved.SearchID, string(saved.Kind), saved.Title, saved.Rows, saved.Breakdown,
			saved.RefreshSeconds, saved.Position)
		if err != nil {
			return apperror.Internal(err)
		}

		saved.ID = id

		return nil
	})
	if err != nil {
		return nil, err
	}

	return &saved, nil
}

func (w widgetTable) update(ctx context.Context, widget *model.DashboardWidget, ownerID uint) (*model.DashboardWidget, error) {
	found, err := w.updateOwned(ctx, w.table, widget.ID, w.owner, ownerID,
		"UPDATE "+w.table+" SET search_id = ?, kind = ?, title = ?, rows_shown = ?, "+
			"breakdown = ?, refresh_seconds = ? WHERE id = ? AND "+w.owner+" = ?",
		widget.SearchID, string(widget.Kind), widget.Title, widget.Rows, widget.Breakdown, widget.RefreshSeconds,
		widget.ID, ownerID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	if !found {
		return nil, apperror.NotFound("widget", strconv.FormatUint(uint64(widget.ID), 10))
	}

	updated := *widget

	return &updated, nil
}

func (w widgetTable) delete(ctx context.Context, id, ownerID uint) error {
	removed, err := w.exec(ctx, "DELETE FROM "+w.table+" WHERE id = ? AND "+w.owner+" = ?", id, ownerID)
	if err != nil {
		return apperror.Internal(err)
	}

	if removed == 0 {
		return apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

// arrange writes each widget's place in one transaction, so that the order is
// never half the old one and half the new.
func (w widgetTable) arrange(ctx context.Context, ownerID uint, ids []uint) error {
	return w.withTx(ctx, func(tx base) error {
		for at, id := range ids {
			if _, err := tx.exec(ctx, "UPDATE "+w.table+" SET position = ? WHERE id = ? AND "+w.owner+" = ?",
				at+1, id, ownerID); err != nil {
				return apperror.Internal(err)
			}
		}

		return nil
	})
}
