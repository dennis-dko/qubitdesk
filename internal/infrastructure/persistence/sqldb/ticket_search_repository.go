package sqldb

import (
	"context"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketSearchRepository keeps saved searches in ticket_searches.
type TicketSearchRepository struct{ base }

// NewTicketSearchRepository creates the repository over db.
func NewTicketSearchRepository(db DB, dialect string) *TicketSearchRepository {
	return &TicketSearchRepository{base{db: db, dialect: dialect}}
}

var _ repository.TicketSearchRepository = (*TicketSearchRepository)(nil)

// searchColumns are a saved search's columns, and the name of the account
// that keeps it.
const searchColumns = "s.id, s.user_id, s.name, s.query, s.shared, s.created_at, u.name"

func (r *TicketSearchRepository) List(ctx context.Context, userID uint) ([]*model.TicketSearch, error) {
	return r.searches(ctx, userID, "s.user_id = ?", userID)
}

func (r *TicketSearchRepository) Shared(ctx context.Context, userID uint) ([]*model.TicketSearch, error) {
	return r.searches(ctx, userID, "s.shared = ? AND s.user_id <> ?", true, userID)
}

func (r *TicketSearchRepository) Get(ctx context.Context, id, userID uint) (*model.TicketSearch, error) {
	found, err := r.searches(ctx, userID, "s.id = ? AND (s.user_id = ? OR s.shared = ?)", id, userID, true)
	if err != nil {
		return nil, err
	}

	if len(found) == 0 {
		return nil, apperror.NotFound("search", strconv.FormatUint(uint64(id), 10))
	}

	return found[0], nil
}

// searches reads the saved searches a condition takes, by name, each with the
// name of the account that keeps it where that is not the reader's.
func (r *TicketSearchRepository) searches(
	ctx context.Context, reader uint, condition string, args ...any,
) ([]*model.TicketSearch, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+searchColumns+" FROM ticket_searches s JOIN users u ON u.id = s.user_id WHERE "+condition+
			" ORDER BY s.name, s.id"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	searches := make([]*model.TicketSearch, 0)

	for rows.Next() {
		var search model.TicketSearch
		if err := rows.Scan(&search.ID, &search.UserID, &search.Name, &search.Query, &search.Shared,
			&search.CreatedAt, &search.OwnerName); err != nil {
			return nil, apperror.Internal(err)
		}

		if search.UserID == reader {
			search.OwnerName = ""
		}

		searches = append(searches, &search)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return searches, nil
}

func (r *TicketSearchRepository) Save(ctx context.Context, search *model.TicketSearch) (*model.TicketSearch, error) {
	id, err := r.insert(ctx,
		"INSERT INTO ticket_searches (user_id, name, query, shared, created_at) VALUES (?, ?, ?, ?, ?)",
		search.UserID, search.Name, search.Query, search.Shared, search.CreatedAt.UTC())
	if err != nil {
		return nil, err
	}

	saved := *search
	saved.ID = id

	return &saved, nil
}

func (r *TicketSearchRepository) Update(ctx context.Context, search *model.TicketSearch) (*model.TicketSearch, error) {
	found, err := r.updateOwned(ctx, "ticket_searches", search.ID, "user_id", search.UserID,
		"UPDATE ticket_searches SET name = ?, query = ?, shared = ? WHERE id = ? AND user_id = ?",
		search.Name, search.Query, search.Shared, search.ID, search.UserID)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, apperror.NotFound("search", strconv.FormatUint(uint64(search.ID), 10))
	}

	return r.Get(ctx, search.ID, search.UserID)
}

// Delete removes one of an account's searches with the widgets showing it,
// whoever's they are - a search shared and put on other agents' overviews, or
// on a role's dashboard, goes from there with it - in one transaction, so that
// no widget is left naming a search that is gone.
func (r *TicketSearchRepository) Delete(ctx context.Context, id, userID uint) error {
	return r.withTx(ctx, func(tx base) error {
		var owned int

		if err := tx.db.QueryRowContext(ctx, tx.rebind(
			"SELECT COUNT(*) FROM ticket_searches WHERE id = ? AND user_id = ?"), id, userID).Scan(&owned); err != nil {
			return apperror.Internal(err)
		}

		if owned == 0 {
			return apperror.NotFound("search", strconv.FormatUint(uint64(id), 10))
		}

		if _, err := tx.exec(ctx, "DELETE FROM dashboard_widgets WHERE search_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if _, err := tx.exec(ctx, "DELETE FROM role_dashboard_widgets WHERE search_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if _, err := tx.exec(ctx, "DELETE FROM ticket_searches WHERE id = ? AND user_id = ?", id, userID); err != nil {
			return apperror.Internal(err)
		}

		return nil
	})
}
