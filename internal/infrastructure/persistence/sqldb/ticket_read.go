package sqldb

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// notSent is model.Article.NotSent asked of a sending s.
const notSent = "s.sent_at IS NULL AND s.next_attempt_at IS NULL"

// unreadArticle is model.Reader.Misses asked of an article a: written by
// somebody else, or not sent, since the reader's moment, and not opened by them.
// unreadBy is what it is asked with.
const unreadArticle = "a.created_at >= ? AND (a.author_id IS NULL OR a.author_id <> ? " +
	"OR EXISTS (SELECT 1 FROM mail_outbox s WHERE s.article_id = a.id AND " + notSent + ")) " +
	"AND NOT EXISTS (SELECT 1 FROM article_reads r WHERE r.article_id = a.id AND r.user_id = ?)"

func unreadBy(reader model.Reader) []any {
	return []any{reader.ReadUntil.UTC(), reader.UserID, reader.UserID}
}

func (r *TicketRepository) UnreadArticles(ctx context.Context, reader model.Reader, ticketID uint) ([]uint, error) {
	return r.ids(ctx, "SELECT a.id FROM articles a WHERE a.ticket_id = ? AND "+unreadArticle+" ORDER BY a.id",
		append([]any{ticketID}, unreadBy(reader)...)...)
}

func (r *TicketRepository) CountUnread(
	ctx context.Context,
	reader model.Reader,
	ticketIDs []uint,
) (map[uint]uint, error) {
	counted := map[uint]uint{}
	if len(ticketIDs) == 0 {
		return counted, nil
	}

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT a.ticket_id, COUNT(*) FROM articles a WHERE a.ticket_id IN "+
		marks(len(ticketIDs))+" AND "+unreadArticle+" GROUP BY a.ticket_id"),
		append(arguments(ticketIDs), unreadBy(reader)...)...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var ticket, count uint
		if err := rows.Scan(&ticket, &count); err != nil {
			return nil, apperror.Internal(err)
		}

		counted[ticket] = count
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return counted, nil
}

func (r *TicketRepository) NotSent(
	ctx context.Context,
	reader model.Reader,
	queueIDs []uint,
	limit int,
) ([]model.UnsentArticle, error) {
	args := append([]any{reader.UserID, reader.UserID}, arguments(queueIDs)...)
	args = append(append(args, unreadBy(reader)...), limit)

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT a.id, t.id, t.title, s.last_error, a.created_at "+
			"FROM mail_outbox s JOIN articles a ON a.id = s.article_id JOIN tickets t ON t.id = a.ticket_id "+
			"WHERE "+notSent+" AND (a.author_id = ? OR t.owner_id = ?) AND t.queue_id IN "+marks(len(queueIDs))+
			" AND "+unreadArticle+" ORDER BY a.id DESC LIMIT ?"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	unsent := make([]model.UnsentArticle, 0)

	for rows.Next() {
		var (
			article model.UnsentArticle
			created dateTime
		)

		if err := rows.Scan(&article.ID, &article.TicketID, &article.TicketTitle, &article.LastError, &created); err != nil {
			return nil, apperror.Internal(err)
		}

		article.CreatedAt = created.Time
		unsent = append(unsent, article)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return unsent, nil
}

// MarkRead asks the articles for themselves rather than writing the ids it is
// given, so that one deleted since the page showed it is passed over instead of
// refused by its key. One opened twice at once is recorded once, in each
// engine's own words.
func (r *TicketRepository) MarkRead(ctx context.Context, userID uint, articleIDs []uint, at time.Time) error {
	if len(articleIDs) == 0 {
		return nil
	}

	opened := "INTO article_reads (article_id, user_id, read_at) SELECT a.id, u.id, ? FROM articles a, users u " +
		"WHERE u.id = ? AND a.id IN " + marks(len(articleIDs))

	query := "INSERT " + opened + " ON CONFLICT (article_id, user_id) DO NOTHING"
	if r.dialect == DialectMySQL {
		query = "INSERT IGNORE " + opened
	}

	if _, err := r.exec(ctx, query, append([]any{at.UTC(), userID}, arguments(articleIDs)...)...); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

func (r *TicketRepository) WatchedOf(ctx context.Context, userID uint, ticketIDs []uint) ([]uint, error) {
	if len(ticketIDs) == 0 {
		return []uint{}, nil
	}

	return r.ids(ctx, "SELECT ticket_id FROM ticket_watchers WHERE user_id = ? AND ticket_id IN "+marks(len(ticketIDs)),
		append([]any{userID}, arguments(ticketIDs)...)...)
}
