package sqldb

import (
	"context"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// NotificationMailRepository keeps the notifications going out by mail, beside
// the notifications they are.
type NotificationMailRepository struct{ base }

// NewNotificationMailRepository creates the repository for the given dialect.
func NewNotificationMailRepository(db DB, dialect string) *NotificationMailRepository {
	return &NotificationMailRepository{base{db: db, dialect: dialect}}
}

var _ repository.NotificationMailRepository = (*NotificationMailRepository)(nil)

func (r *NotificationMailRepository) Due(ctx context.Context, now time.Time, limit int) ([]model.NotificationMail, error) {
	// The moment is compared in UTC, as it was written: SQLite compares text.
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT n.id, n.user_id, n.ticket_id, n.definition_id, n.subject, n.body, n.body_html, n.created_at, "+
			"m.to_address, m.attempts, m.next_attempt_at, m.last_error, m.sent_at "+
			"FROM notification_mails m JOIN notifications n ON n.id = m.notification_id "+
			"WHERE m.next_attempt_at IS NOT NULL AND m.next_attempt_at <= ? ORDER BY m.next_attempt_at, m.id LIMIT ?"),
		now.UTC(), limit)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	due := make([]model.NotificationMail, 0)

	for rows.Next() {
		var (
			mail                model.NotificationMail
			created, next, sent dateTime
		)

		n := &mail.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.TicketID, &n.DefinitionID, &n.Subject, &n.Body,
			(*optionalText)(&n.BodyHTML), &created, &mail.To, &mail.Attempts, &next, &mail.LastError, &sent); err != nil {
			return nil, apperror.Internal(err)
		}

		n.CreatedAt = created.Time
		mail.NextAttemptAt = ptr(next)
		mail.SentAt = ptr(sent)
		due = append(due, mail)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return due, nil
}

func (r *NotificationMailRepository) Sent(ctx context.Context, notificationID uint, attempts int, at time.Time) error {
	return r.record(ctx, notificationID,
		"UPDATE notification_mails SET attempts = ?, next_attempt_at = NULL, last_error = '', sent_at = ? "+
			"WHERE notification_id = ?",
		attempts, at.UTC(), notificationID)
}

func (r *NotificationMailRepository) Retry(
	ctx context.Context,
	notificationID uint,
	attempts int,
	next time.Time,
	reason string,
) error {
	return r.record(ctx, notificationID,
		"UPDATE notification_mails SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE notification_id = ?",
		attempts, next.UTC(), cutReason(reason), notificationID)
}

func (r *NotificationMailRepository) GiveUp(ctx context.Context, notificationID uint, attempts int, reason string) error {
	return r.record(ctx, notificationID,
		"UPDATE notification_mails SET attempts = ?, next_attempt_at = NULL, last_error = ? WHERE notification_id = ?",
		attempts, cutReason(reason), notificationID)
}

// record writes what an attempt came to, and answers "not found" for a
// notification that has nothing waiting to go out by mail. Counting the rows
// changed is safe on MySQL, which counts only those, because every attempt
// changes the count of attempts.
func (r *NotificationMailRepository) record(ctx context.Context, notificationID uint, query string, args ...any) error {
	changed, err := r.exec(ctx, query, args...)
	if err != nil {
		return apperror.Internal(err)
	}

	if changed == 0 {
		return apperror.NotFound("notification", strconv.FormatUint(uint64(notificationID), 10))
	}

	return nil
}
