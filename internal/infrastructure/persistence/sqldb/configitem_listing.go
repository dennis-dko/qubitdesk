package sqldb

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

func (r *ConfigItemRepository) List(
	ctx context.Context,
	filter repository.ConfigItemFilter,
) ([]*model.ConfigItem, uint, error) {
	skipped := (max(filter.Page, 1) - 1) * filter.Limit

	if filter.ContactID != 0 || filter.OrganisationID != 0 {
		named, err := r.naming(ctx, filter)
		if err != nil {
			return nil, 0, err
		}

		first := min(skipped, len(named))

		return named[first:min(first+filter.Limit, len(named))], uint(len(named)), nil
	}

	condition, args := itemsAllowed(filter)

	var total uint

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM config_items WHERE "+condition), args...).Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	order, places := itemOrder(filter.Sort)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT "+configItemColumns+" FROM config_items WHERE "+condition+
		" ORDER BY "+order+" LIMIT ? OFFSET ?"), slices.Concat(args, places, []any{filter.Limit, skipped})...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]*model.ConfigItem, 0)

	for rows.Next() {
		item, scanErr := scanConfigItem(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	return items, total, nil
}

func (r *ConfigItemRepository) Breakdown(
	ctx context.Context,
	filter repository.ConfigItemFilter,
) ([]model.ConfigItemCount, error) {
	if filter.ContactID != 0 || filter.OrganisationID != 0 {
		named, err := r.naming(ctx, filter)

		return model.CountItems(named), err
	}

	condition, args := itemsAllowed(filter)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT class_id, deployment_state_id, incident_state_id, COUNT(*) "+
		"FROM config_items WHERE "+condition+" GROUP BY class_id, deployment_state_id, incident_state_id "+
		"ORDER BY class_id, deployment_state_id, incident_state_id"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	counts := make([]model.ConfigItemCount, 0)

	for rows.Next() {
		var count model.ConfigItemCount

		if err := rows.Scan(&count.ClassID, &count.DeploymentStateID, &count.IncidentStateID, &count.Items); err != nil {
			return nil, apperror.Internal(err)
		}

		counts = append(counts, count)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return counts, nil
}

// itemsAllowed is the condition a filter's items meet and its arguments, but for
// whom they name, which naming reads.
func itemsAllowed(filter repository.ConfigItemFilter) (string, []any) {
	where := []string{"1 = 1"}

	var args []any

	for _, narrowed := range []struct {
		column string
		ids    []uint
	}{
		{"class_id", filter.ClassIDs}, {"deployment_state_id", filter.DeploymentStateIDs},
		{"incident_state_id", filter.IncidentStateIDs},
	} {
		if len(narrowed.ids) > 0 {
			where = append(where, narrowed.column+" IN "+marks(len(narrowed.ids)))
			args = append(args, arguments(narrowed.ids)...)
		}
	}

	if search := strings.TrimSpace(filter.Search); search != "" {
		where = append(where, "(LOWER(name) LIKE ? ESCAPE '!' OR number LIKE ? ESCAPE '!')")
		pattern := "%" + strings.ToLower(likeLiteral(search)) + "%"
		args = append(args, pattern, pattern)
	}

	return strings.Join(where, " AND "), args
}

// itemTie is the order of items alike in what a listing is ordered by.
const itemTie = "LOWER(name), id"

// itemOrder is the ORDER BY a sort asks for with its arguments, chosen from a
// fixed set rather than written from it.
func itemOrder(sort repository.ConfigItemSort) (string, []any) {
	direction := "ASC"
	if sort.Descending {
		direction = "DESC"
	}

	switch sort.By {
	case repository.ItemsByNumber:
		return "id " + direction, nil
	case repository.ItemsByClass:
		return placedOrder("class_id", sort.Order, direction, itemTie)
	case repository.ItemsByDeploymentState:
		return placedOrder("deployment_state_id", sort.Order, direction, itemTie)
	case repository.ItemsByIncidentState:
		return placedOrder("incident_state_id", sort.Order, direction, itemTie)
	case repository.ItemsByChanged:
		return "changed_at " + direction + ", " + itemTie, nil
	case repository.ItemsByChangedBy:
		const who = "(SELECT LOWER(u.name) FROM users u WHERE u.id = config_items.changed_by)"

		return "CASE WHEN " + who + " IS NULL THEN 1 ELSE 0 END, " + who + " " + direction + ", " + itemTie, nil
	}

	return "LOWER(name) " + direction + ", id " + direction, nil
}
