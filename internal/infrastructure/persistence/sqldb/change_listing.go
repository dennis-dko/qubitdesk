package sqldb

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (r *ChangeRepository) List(ctx context.Context, filter repository.ChangeFilter) ([]*model.Change, uint, error) {
	condition, args := changesAllowed(filter)

	var total uint

	if err := r.db.QueryRowContext(ctx, r.rebind("SELECT COUNT(*) FROM changes WHERE "+condition), args...).
		Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	order, places := changeOrder(filter.Sort)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT "+changeColumns+" FROM changes WHERE "+condition+
		" ORDER BY "+order+" LIMIT ? OFFSET ?"),
		slices.Concat(args, places, []any{filter.Limit, (max(filter.Page, 1) - 1) * filter.Limit})...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	changes := make([]*model.Change, 0, filter.Limit)

	for rows.Next() {
		change, scanErr := scanChange(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		changes = append(changes, change)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	return changes, total, nil
}

func (r *ChangeRepository) Breakdown(ctx context.Context, filter repository.ChangeFilter) ([]model.ChangeCount, error) {
	condition, args := changesAllowed(filter)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT state_id, COUNT(*) FROM changes WHERE "+condition+
		" GROUP BY state_id ORDER BY state_id"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	counts := make([]model.ChangeCount, 0)

	for rows.Next() {
		var count model.ChangeCount

		if err := rows.Scan(&count.StateID, &count.Changes); err != nil {
			return nil, apperror.Internal(err)
		}

		counts = append(counts, count)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return counts, nil
}

// changesAllowed is the condition a filter's changes meet and its arguments.
func changesAllowed(filter repository.ChangeFilter) (string, []any) {
	where := []string{"1 = 1"}

	var args []any

	for _, narrowed := range []struct {
		column string
		ids    []uint
	}{
		{"id", filter.IDs}, {"state_id", filter.StateIDs}, {"category_id", filter.CategoryIDs},
		{"impact_id", filter.ImpactIDs}, {"priority_id", filter.PriorityIDs},
	} {
		if len(narrowed.ids) > 0 {
			where = append(where, narrowed.column+" IN "+marks(len(narrowed.ids)))
			args = append(args, arguments(narrowed.ids)...)
		}
	}

	if filter.ManagerID != 0 {
		where = append(where, "manager_id = ?")
		args = append(args, filter.ManagerID)
	}

	if filter.BuilderID != 0 {
		where = append(where, "builder_id = ?")
		args = append(args, filter.BuilderID)
	}

	if either := filter.ManagerOrBuilderID; either != 0 {
		where = append(where, "(manager_id = ? OR builder_id = ?)")
		args = append(args, either, either)
	}

	if filter.AgentID != 0 {
		given := "SELECT 1 FROM work_orders w WHERE w.change_id = changes.id AND w.agent_id = ?"
		args = append(args, filter.AgentID)

		if len(filter.AgentStateIDs) > 0 {
			given += " AND w.state_id IN " + marks(len(filter.AgentStateIDs))
			args = append(args, arguments(filter.AgentStateIDs)...)
		}

		where = append(where, "EXISTS ("+given+")")
	}

	for _, word := range filter.Words {
		where = append(where, "(LOWER(title) LIKE ? ESCAPE '!' OR number LIKE ? ESCAPE '!' OR "+
			"LOWER(description) LIKE ? ESCAPE '!' OR LOWER(justification) LIKE ? ESCAPE '!')")
		pattern := likePattern(word)
		args = append(args, pattern, pattern, pattern, pattern)
	}

	return strings.Join(where, " AND "), args
}

// changeMayLack is what a change may say nothing of, by what a listing is ordered by.
var changeMayLack = map[repository.ChangeSortKey]string{
	repository.ChangesByManager:      "(SELECT LOWER(u.name) FROM users u WHERE u.id = changes.manager_id)",
	repository.ChangesByBuilder:      "(SELECT LOWER(u.name) FROM users u WHERE u.id = changes.builder_id)",
	repository.ChangesByRequested:    "requested_at",
	repository.ChangesByPlannedStart: onceAllPlanned("MIN(w.planned_start_at)"),
	repository.ChangesByPlannedEnd:   onceAllPlanned("MAX(w.planned_end_at)"),
}

// onceAllPlanned is a moment read off a change's work orders as model.ScheduleOf
// reads it: there is none until every one of them is planned.
func onceAllPlanned(moment string) string {
	return "(SELECT CASE WHEN COUNT(*) = COUNT(w.planned_start_at) THEN " + moment + " END FROM work_orders w " +
		"WHERE w.change_id = changes.id)"
}

// changeTie is the order of changes alike in what a listing is ordered by.
const changeTie = "changed_at DESC, id DESC"

// changeOrder is the ORDER BY a sort asks for with its arguments, chosen from a
// fixed set rather than written from it.
func changeOrder(sort repository.ChangeSort) (string, []any) {
	direction := "DESC"
	if sort.Ascending {
		direction = "ASC"
	}

	if asked, may := changeMayLack[sort.By]; may {
		return "CASE WHEN " + asked + " IS NULL THEN 1 ELSE 0 END, " + asked + " " + direction + ", " + changeTie, nil
	}

	switch sort.By {
	case repository.ChangesByNumber:
		return "id " + direction, nil
	case repository.ChangesByTitle:
		return "LOWER(title) " + direction + ", " + changeTie, nil
	case repository.ChangesByState:
		return placedOrder("state_id", sort.Order, direction, changeTie)
	case repository.ChangesByPriority:
		return placedOrder("priority_id", sort.Order, direction, changeTie)
	case repository.ChangesByCategory:
		return placedOrder("category_id", sort.Order, direction, changeTie)
	case repository.ChangesByImpact:
		return placedOrder("impact_id", sort.Order, direction, changeTie)
	case repository.ChangesByWorkOrders:
		return "(SELECT COUNT(*) FROM work_orders w WHERE w.change_id = changes.id) " + direction + ", " + changeTie, nil
	}

	return "changed_at " + direction + ", id " + direction, nil
}
