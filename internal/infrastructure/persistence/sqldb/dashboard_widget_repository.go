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
type DashboardWidgetRepository struct{ base }

// NewDashboardWidgetRepository creates the repository over db.
func NewDashboardWidgetRepository(db DB, dialect string) *DashboardWidgetRepository {
	return &DashboardWidgetRepository{base{db: db, dialect: dialect}}
}

var _ repository.DashboardWidgetRepository = (*DashboardWidgetRepository)(nil)

const widgetColumns = "id, user_id, search_id, kind, title, rows_shown, breakdown, refresh_seconds, position"

func (r *DashboardWidgetRepository) List(ctx context.Context, userID uint) ([]*model.DashboardWidget, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+widgetColumns+" FROM dashboard_widgets WHERE user_id = ? ORDER BY position, id"), userID)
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

		if err := rows.Scan(&widget.ID, &widget.UserID, &widget.SearchID, &kind, &widget.Title, &widget.Rows,
			&widget.Breakdown, &widget.RefreshSeconds, &widget.Position); err != nil {
			return nil, apperror.Internal(err)
		}

		widget.Kind = model.WidgetKind(kind)
		widgets = append(widgets, &widget)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return widgets, nil
}

// Save stores the widget after the account's others, its place counted in the
// statement that writes it.
func (r *DashboardWidgetRepository) Save(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	var saved model.DashboardWidget

	err := r.withTx(ctx, func(tx base) error {
		var last int

		if err := tx.db.QueryRowContext(ctx, tx.rebind(
			"SELECT COALESCE(MAX(position), 0) FROM dashboard_widgets WHERE user_id = ?"), widget.UserID).
			Scan(&last); err != nil {
			return apperror.Internal(err)
		}

		saved = *widget
		saved.Position = last + 1

		id, err := tx.insert(ctx, "INSERT INTO dashboard_widgets (user_id, search_id, kind, title, rows_shown, "+
			"breakdown, refresh_seconds, position) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			saved.UserID, saved.SearchID, string(saved.Kind), saved.Title, saved.Rows, saved.Breakdown,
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

func (r *DashboardWidgetRepository) Update(ctx context.Context, widget *model.DashboardWidget) (*model.DashboardWidget, error) {
	changed, err := r.exec(ctx, "UPDATE dashboard_widgets SET search_id = ?, kind = ?, title = ?, rows_shown = ?, "+
		"breakdown = ?, refresh_seconds = ? WHERE id = ? AND user_id = ?",
		widget.SearchID, string(widget.Kind), widget.Title, widget.Rows, widget.Breakdown, widget.RefreshSeconds,
		widget.ID, widget.UserID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	if changed == 0 {
		return nil, apperror.NotFound("widget", strconv.FormatUint(uint64(widget.ID), 10))
	}

	updated := *widget

	return &updated, nil
}

func (r *DashboardWidgetRepository) Delete(ctx context.Context, id, userID uint) error {
	removed, err := r.exec(ctx, "DELETE FROM dashboard_widgets WHERE id = ? AND user_id = ?", id, userID)
	if err != nil {
		return apperror.Internal(err)
	}

	if removed == 0 {
		return apperror.NotFound("widget", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

// Arrange writes each widget's place in one transaction, so that the order is
// never half the old one and half the new.
func (r *DashboardWidgetRepository) Arrange(ctx context.Context, userID uint, ids []uint) error {
	return r.withTx(ctx, func(tx base) error {
		for at, id := range ids {
			if _, err := tx.exec(ctx, "UPDATE dashboard_widgets SET position = ? WHERE id = ? AND user_id = ?",
				at+1, id, userID); err != nil {
				return apperror.Internal(err)
			}
		}

		return nil
	})
}
