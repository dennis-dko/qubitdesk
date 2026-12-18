package sqldb

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailOutboxRepository keeps what waits to go out by mail in mail_outbox. Its
// rows are written with their articles, by the ticket repository; this one
// finds the ones due and records how each attempt went.
type MailOutboxRepository struct{ base }

// NewMailOutboxRepository creates the repository over db.
func NewMailOutboxRepository(db DB, dialect string) *MailOutboxRepository {
	return &MailOutboxRepository{base{db: db, dialect: dialect}}
}

var _ repository.MailOutboxRepository = (*MailOutboxRepository)(nil)

// sendingColumns are a sending's, read beside an article's.
const sendingColumns = "o.bcc_addresses, o.attempts, o.next_attempt_at, o.last_error, o.sent_at"

// scanSending reads a sending's columns, in the order sendingColumns names them.
func scanSending(bcc string, attempts int, next, sent dateTime, lastError string) *model.ArticleSending {
	return &model.ArticleSending{
		Bcc: bcc, Attempts: attempts, NextAttemptAt: ptr(next), LastError: lastError, SentAt: ptr(sent),
	}
}

func (r *MailOutboxRepository) Due(ctx context.Context, now time.Time, limit int) ([]*model.Article, error) {
	columns := make([]string, 0)
	for column := range strings.SplitSeq(articleColumns, ", ") {
		columns = append(columns, "a."+column)
	}

	// The moment is compared in UTC, as it was written: SQLite compares text.
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+strings.Join(columns, ", ")+", "+sendingColumns+" FROM mail_outbox o "+
			"JOIN articles a ON a.id = o.article_id "+
			"WHERE o.next_attempt_at IS NOT NULL AND o.next_attempt_at <= ? ORDER BY o.next_attempt_at, o.id LIMIT ?"),
		now.UTC(), limit)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	due := make([]*model.Article, 0)

	for rows.Next() {
		var (
			article                    model.Article
			sender, channel, bcc, last string
			author, contact            sql.NullInt64
			created, next, sent        dateTime
			attempts                   int
		)

		if err := rows.Scan(&article.ID, &article.TicketID, &sender, &channel, &article.CustomerVisible,
			&article.Subject, &article.Body, &author, &contact, &article.From, &article.To, &article.Cc,
			&article.MessageID, &article.InReplyTo, &created, &bcc, &attempts, &next, &last, &sent); err != nil {
			return nil, apperror.Internal(err)
		}

		article.Sender = model.Sender(sender)
		article.Channel = model.Channel(channel)
		article.AuthorID = optionalID(author)
		article.ContactID = optionalID(contact)
		article.CreatedAt = created.Time
		article.Sending = scanSending(bcc, attempts, next, sent, last)

		due = append(due, &article)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return due, nil
}

// AutomaticMailsTo counts in the outbox rather than in the articles: every
// message that went out by mail has its row there, and the outbox is a small
// part of what the articles hold.
func (r *TicketRepository) AutomaticMailsTo(ctx context.Context, address string, since time.Time) (int, error) {
	var count int

	if err := r.db.QueryRowContext(ctx, r.rebind(
		"SELECT COUNT(*) FROM mail_outbox o JOIN articles a ON a.id = o.article_id "+
			"WHERE a.sender = ? AND a.to_addresses = ? AND o.created_at >= ?"),
		string(model.SenderSystem), address, since.UTC()).Scan(&count); err != nil {
		return 0, apperror.Internal(err)
	}

	return count, nil
}

func (r *MailOutboxRepository) Files(ctx context.Context, articleID uint) ([]*model.Attachment, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT a.id, a.article_id, ar.ticket_id, a.filename, a.content_type, a.size, a.content "+
			"FROM attachments a JOIN articles ar ON ar.id = a.article_id WHERE a.article_id = ? ORDER BY a.id"),
		articleID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	files := make([]*model.Attachment, 0)

	for rows.Next() {
		var file model.Attachment

		if err := rows.Scan(&file.ID, &file.ArticleID, &file.TicketID, &file.Filename, &file.ContentType,
			&file.Size, &file.Content); err != nil {
			return nil, apperror.Internal(err)
		}

		files = append(files, &file)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return files, nil
}

func (r *MailOutboxRepository) Sent(ctx context.Context, articleID uint, attempts int, at time.Time) error {
	return r.record(ctx, articleID,
		"UPDATE mail_outbox SET attempts = ?, next_attempt_at = NULL, last_error = '', sent_at = ? WHERE article_id = ?",
		attempts, at.UTC(), articleID)
}

func (r *MailOutboxRepository) Retry(
	ctx context.Context,
	articleID uint,
	attempts int,
	next time.Time,
	reason string,
) error {
	return r.record(ctx, articleID,
		"UPDATE mail_outbox SET attempts = ?, next_attempt_at = ?, last_error = ? WHERE article_id = ?",
		attempts, next.UTC(), cutReason(reason), articleID)
}

func (r *MailOutboxRepository) GiveUp(ctx context.Context, articleID uint, attempts int, reason string) error {
	return r.record(ctx, articleID,
		"UPDATE mail_outbox SET attempts = ?, next_attempt_at = NULL, last_error = ? WHERE article_id = ?",
		attempts, cutReason(reason), articleID)
}

// record writes how an attempt went, and answers "not found" for an article
// that waits for nothing - deleted with its ticket while it was being sent.
func (r *MailOutboxRepository) record(ctx context.Context, articleID uint, query string, args ...any) error {
	changed, err := r.exec(ctx, query, args...)
	if err != nil {
		return err
	}

	if changed == 0 {
		return apperror.NotFound("article", strconv.FormatUint(uint64(articleID), 10))
	}

	return nil
}

// cutReason keeps a reason within its column: a server's answer can run long.
func cutReason(reason string) string {
	const most = 500

	if runes := []rune(reason); len(runes) > most {
		return string(runes[:most])
	}

	return reason
}

// insertSending puts an article written to go out by mail into the outbox, in
// the transaction that writes the article.
func insertSending(ctx context.Context, tx base, articleID uint, sending *model.ArticleSending, at time.Time) error {
	_, err := tx.exec(ctx,
		"INSERT INTO mail_outbox (article_id, bcc_addresses, attempts, next_attempt_at, last_error, sent_at, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)",
		articleID, sending.Bcc, sending.Attempts, utc(sending.NextAttemptAt), cutReason(sending.LastError),
		utc(sending.SentAt), at.UTC())

	return err
}

// utc is a moment in UTC, or none.
func utc(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}

	moment := at.UTC()

	return &moment
}

// sendingsOf reads the sendings of a ticket's articles, by article.
func sendingsOf(ctx context.Context, b base, ticketID uint) (map[uint]*model.ArticleSending, error) {
	rows, err := b.db.QueryContext(ctx, b.rebind(
		"SELECT o.article_id, "+sendingColumns+" FROM mail_outbox o JOIN articles a ON a.id = o.article_id "+
			"WHERE a.ticket_id = ?"), ticketID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	sendings := map[uint]*model.ArticleSending{}

	for rows.Next() {
		var (
			articleID  uint
			bcc, last  string
			attempts   int
			next, sent dateTime
		)

		if err := rows.Scan(&articleID, &bcc, &attempts, &next, &last, &sent); err != nil {
			return nil, apperror.Internal(err)
		}

		sendings[articleID] = scanSending(bcc, attempts, next, sent, last)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return sendings, nil
}
