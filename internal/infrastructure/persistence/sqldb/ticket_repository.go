package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// TicketRepository stores the tickets, what is written in them, the time noted on
// them and their history.
type TicketRepository struct {
	base
}

// NewTicketRepository creates a ticket repository for the given dialect.
func NewTicketRepository(db DB, dialect string) *TicketRepository {
	return &TicketRepository{base{db: db, dialect: dialect}}
}

var _ repository.TicketRepository = (*TicketRepository)(nil)

const ticketColumns = "id, number, title, queue_id, state_id, priority_id, type_id, owner_id, responsible_id, " +
	"contact_id, organisation_id, locked, locked_at, channel, created_by, created_at, updated_at, closed_at, " +
	"pending_until, service_level_id, first_response_due, first_response_at, solution_due, update_due, merged_into, " +
	"reminded_at, escalations"

func (r *TicketRepository) Create(
	ctx context.Context,
	ticket *model.Ticket,
	first *model.Article,
	numberOf func(id uint) string,
) (*model.Ticket, error) {
	var id uint

	err := r.withTx(ctx, func(tx base) error {
		newID, err := tx.insert(ctx,
			"INSERT INTO tickets (title, queue_id, state_id, priority_id, type_id, owner_id, responsible_id, "+
				"contact_id, organisation_id, locked, locked_at, channel, created_by, created_at, updated_at, "+
				"closed_at, pending_until, service_level_id, first_response_due, solution_due, update_due) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			ticket.Title, ticket.QueueID, ticket.StateID, ticket.PriorityID, ticket.TypeID,
			ticket.OwnerID, ticket.ResponsibleID, ticket.ContactID, ticket.OrganisationID,
			ticket.Locked, ticket.LockedAt, string(ticket.Channel),
			ticket.CreatedBy, ticket.CreatedAt, ticket.UpdatedAt, ticket.ClosedAt, ticket.PendingUntil,
			ticket.ServiceLevelID, ticket.FirstResponseDue, ticket.SolutionDue, ticket.UpdateDue)
		if err != nil {
			return apperror.Internal(err)
		}

		id = newID

		if _, err := tx.exec(ctx, "UPDATE tickets SET number = ? WHERE id = ?", numberOf(newID), newID); err != nil {
			return apperror.Internal(err)
		}

		first.TicketID = newID

		if err := writeFieldChanges(ctx, tx, newID, ticket.FieldChanges); err != nil {
			return err
		}

		if _, err := insertArticle(ctx, tx, first); err != nil {
			return err
		}

		return insertHistory(ctx, tx, model.OpeningHistory(newID, ticket, first))
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

func (r *TicketRepository) GetByNumber(ctx context.Context, number string) (*model.Ticket, error) {
	ticket, err := scanTicket(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+ticketColumns+" FROM tickets WHERE number = ?"), number))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("ticket", number)
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return ticket, nil
}

func (r *TicketRepository) GetByID(ctx context.Context, id uint) (*model.Ticket, error) {
	ticket, err := scanTicket(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+ticketColumns+" FROM tickets WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("ticket", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if ticket.Fields, err = fieldValues(ctx, r.base, model.FieldOnTicket, id); err != nil {
		return nil, err
	}

	return ticket, nil
}

func (r *TicketRepository) Update(
	ctx context.Context,
	ticket *model.Ticket,
	history []model.HistoryEntry,
) (*model.Ticket, error) {
	err := r.withTx(ctx, func(tx base) error {
		if err := writeTicket(ctx, tx, ticket); err != nil {
			return err
		}

		if err := writeFieldChanges(ctx, tx, ticket.ID, ticket.FieldChanges); err != nil {
			return err
		}

		return insertHistory(ctx, tx, history)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, ticket.ID)
}

func (r *TicketRepository) AddArticle(
	ctx context.Context,
	article *model.Article,
	history []model.HistoryEntry,
	firstResponse *time.Time,
	renewsLock bool,
	updateDue *time.Time,
) (*model.Article, error) {
	var id uint

	err := r.withTx(ctx, func(tx base) error {
		// COALESCE keeps the moment a ticket was first answered: a later answer
		// is not its first.
		found, err := tx.update(ctx, "tickets",
			"UPDATE tickets SET updated_at = ?, first_response_at = COALESCE(first_response_at, ?), update_due = ? "+
				"WHERE id = ?",
			article.TicketID, article.CreatedAt, firstResponse, updateDue, article.TicketID)
		if err != nil {
			return apperror.Internal(err)
		}

		if !found {
			return apperror.NotFound("ticket", strconv.FormatUint(uint64(article.TicketID), 10))
		}

		if renewsLock {
			if _, err := tx.exec(ctx, "UPDATE tickets SET locked_at = ? WHERE id = ? AND locked = ?",
				article.CreatedAt, article.TicketID, true); err != nil {
				return apperror.Internal(err)
			}
		}

		if id, err = insertArticle(ctx, tx, article); err != nil {
			return err
		}

		return insertHistory(ctx, tx, history)
	})
	if err != nil {
		return nil, err
	}

	stored := *article
	stored.ID = id

	return &stored, nil
}

func (r *TicketRepository) AddFollowUp(
	ctx context.Context,
	article *model.Article,
	history []model.HistoryEntry,
	reopen *model.Reopening,
	lock *model.Relocking,
	updateDue *time.Time,
) (*model.Article, []model.HistoryEntry, error) {
	var (
		id      uint
		entries []model.HistoryEntry
	)

	err := r.withTx(ctx, func(tx base) error {
		found, err := tx.update(ctx, "tickets", "UPDATE tickets SET updated_at = ? WHERE id = ?",
			article.TicketID, article.CreatedAt, article.TicketID)
		if err != nil {
			return apperror.Internal(err)
		}

		if !found {
			return apperror.NotFound("ticket", strconv.FormatUint(uint64(article.TicketID), 10))
		}

		entries = slices.Clone(history)
		asMeant := reopen == nil

		if reopen != nil {
			changed, err := tx.exec(ctx,
				"UPDATE tickets SET state_id = ?, pending_until = NULL, closed_at = NULL WHERE id = ? AND state_id = ?",
				reopen.To, article.TicketID, reopen.From)
			if err != nil {
				return apperror.Internal(err)
			}

			if asMeant = changed > 0; asMeant {
				entries = append(entries, reopen.History)
			}
		}

		// What is owed next is counted for the state the answer meant to leave
		// the ticket in, and the lock is decided for it; a move somebody else's
		// change prevented leaves both as their change left them.
		if asMeant {
			if _, err := tx.exec(ctx, "UPDATE tickets SET update_due = ? WHERE id = ?", updateDue, article.TicketID); err != nil {
				return apperror.Internal(err)
			}

			if lock != nil {
				var since *time.Time
				if lock.Locked {
					since = &article.CreatedAt
				}

				changed, err := tx.exec(ctx,
					"UPDATE tickets SET locked = ?, locked_at = ? WHERE id = ? AND owner_id = ? AND locked = ?",
					lock.Locked, since, article.TicketID, lock.OwnerID, !lock.Locked)
				if err != nil {
					return apperror.Internal(err)
				}

				if changed > 0 {
					entries = append(entries, lock.History)
				}
			}
		}

		if id, err = insertArticle(ctx, tx, article); err != nil {
			return err
		}

		return insertHistory(ctx, tx, entries)
	})
	if err != nil {
		return nil, nil, err
	}

	stored := *article
	stored.ID = id

	return &stored, entries, nil
}

const articleColumns = "id, ticket_id, sender, channel, customer_visible, subject, body, body_html, author_id, " +
	"contact_id, from_address, to_addresses, cc_addresses, message_id, in_reply_to, created_at"

// scanArticle reads an article's columns, and into more whatever the query reads
// behind them.
func scanArticle(row interface{ Scan(dest ...any) error }, more ...any) (*model.Article, error) {
	var (
		article         model.Article
		sender, channel string
		author, contact sql.NullInt64
		created         dateTime
	)

	if err := row.Scan(append([]any{
		&article.ID, &article.TicketID, &sender, &channel, &article.CustomerVisible, &article.Subject,
		&article.Body, (*optionalText)(&article.BodyHTML), &author, &contact, &article.From, &article.To,
		&article.Cc, &article.MessageID, &article.InReplyTo, &created,
	}, more...)...); err != nil {
		return nil, err
	}

	article.Sender = model.Sender(sender)
	article.Channel = model.Channel(channel)
	article.AuthorID = optionalID(author)
	article.ContactID = optionalID(contact)
	article.CreatedAt = created.Time

	return &article, nil
}

func (r *TicketRepository) ArticleByMessageID(ctx context.Context, messageID string) (*model.Article, error) {
	article, err := scanArticle(r.db.QueryRowContext(ctx, r.rebind(
		"SELECT "+articleColumns+" FROM articles WHERE message_id = ? ORDER BY id LIMIT 1"), messageID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("article", messageID)
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return article, nil
}

func (r *TicketRepository) Articles(ctx context.Context, ticketID uint) ([]*model.Article, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+articleColumns+" FROM articles WHERE ticket_id = ? ORDER BY created_at, id"), ticketID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	articles := make([]*model.Article, 0)

	for rows.Next() {
		article, err := scanArticle(rows)
		if err != nil {
			return nil, apperror.Internal(err)
		}

		articles = append(articles, article)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	sendings, err := sendingsOf(ctx, r.base, ticketID)
	if err != nil {
		return nil, err
	}

	noted, err := r.minutesNoted(ctx, ticketID)
	if err != nil {
		return nil, err
	}

	for _, article := range articles {
		article.Sending = sendings[article.ID]
		article.Minutes = noted[article.ID]
	}

	return articles, nil
}

// minutesNoted is the time noted with each of a ticket's articles that has any.
func (r *TicketRepository) minutesNoted(ctx context.Context, ticketID uint) (map[uint]int, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT article_id, SUM(minutes) FROM time_accounting WHERE ticket_id = ? AND article_id IS NOT NULL "+
			"GROUP BY article_id"), ticketID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	noted := map[uint]int{}

	for rows.Next() {
		var (
			article uint
			minutes int
		)

		if err := rows.Scan(&article, &minutes); err != nil {
			return nil, apperror.Internal(err)
		}

		noted[article] = minutes
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return noted, nil
}

func (r *TicketRepository) History(ctx context.Context, ticketID uint) ([]model.HistoryEntry, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT id, ticket_id, at, actor_kind, actor_id, event, old_value, new_value "+
			"FROM ticket_history WHERE ticket_id = ? ORDER BY at, id"), ticketID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	history := make([]model.HistoryEntry, 0)

	for rows.Next() {
		var (
			entry        model.HistoryEntry
			at           dateTime
			actor, event string
			actorID      sql.NullInt64
		)

		err := rows.Scan(&entry.ID, &entry.TicketID, &at, &actor, &actorID, &event, &entry.OldValue, &entry.NewValue)
		if err != nil {
			return nil, apperror.Internal(err)
		}

		entry.At = at.Time
		entry.Actor = model.Sender(actor)
		entry.ActorID = optionalID(actorID)
		entry.Event = model.HistoryEvent(event)

		history = append(history, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return history, nil
}

func (r *TicketRepository) AccountedMinutes(ctx context.Context, ticketID uint) (int, error) {
	var minutes int

	err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COALESCE(SUM(minutes), 0) FROM time_accounting WHERE ticket_id = ?"), ticketID).Scan(&minutes)
	if err != nil {
		return 0, apperror.Internal(err)
	}

	return minutes, nil
}

// Delete removes a ticket and everything written in it or about it, in the
// order the keys between them demand, in one transaction: a delete refused half
// way by a key must not leave a ticket without its articles.
func (r *TicketRepository) Delete(ctx context.Context, id uint) error {
	return r.withTx(ctx, func(tx base) error {
		for _, statement := range []string{
			"DELETE FROM time_accounting WHERE ticket_id = ?",
			"DELETE FROM attachments WHERE article_id IN (SELECT id FROM articles WHERE ticket_id = ?)",
			"DELETE FROM mail_outbox WHERE article_id IN (SELECT id FROM articles WHERE ticket_id = ?)",
			"DELETE FROM article_reads WHERE article_id IN (SELECT id FROM articles WHERE ticket_id = ?)",
			"DELETE FROM articles WHERE ticket_id = ?",
			"DELETE FROM ticket_history WHERE ticket_id = ?",
			"DELETE FROM ticket_watchers WHERE ticket_id = ?",
			"DELETE FROM notification_mails WHERE notification_id IN (SELECT id FROM notifications WHERE ticket_id = ?)",
			"DELETE FROM notifications WHERE ticket_id = ?",
		} {
			if _, err := tx.exec(ctx, statement, id); err != nil {
				return apperror.Internal(err)
			}
		}

		if err := deleteLinksOf(ctx, tx, model.LinkTicket, id); err != nil {
			return err
		}

		if err := deleteFieldValues(ctx, tx, model.FieldOnTicket, id); err != nil {
			return err
		}

		affected, err := tx.exec(ctx, "DELETE FROM tickets WHERE id = ?", id)
		if err != nil {
			return apperror.Internal(err)
		}

		if affected == 0 {
			return apperror.NotFound("ticket", strconv.FormatUint(uint64(id), 10))
		}

		return nil
	})
}

func (r *TicketRepository) SetWatching(ctx context.Context, ticketID, userID uint, watching bool) error {
	return r.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "DELETE FROM ticket_watchers WHERE ticket_id = ? AND user_id = ?",
			ticketID, userID); err != nil {
			return apperror.Internal(err)
		}

		if !watching {
			return nil
		}

		if _, err := tx.exec(ctx, "INSERT INTO ticket_watchers (ticket_id, user_id) VALUES (?, ?)",
			ticketID, userID); err != nil {
			return apperror.Internal(err)
		}

		return nil
	})
}

func (r *TicketRepository) Watchers(ctx context.Context, ticketID uint) ([]uint, error) {
	return r.ids(ctx, "SELECT user_id FROM ticket_watchers WHERE ticket_id = ? ORDER BY user_id", ticketID)
}

// insertArticle stores an article, the files it is written with and the time
// noted with it, and answers the article's id. The files are given their ids
// and the article's where they are.
func insertArticle(ctx context.Context, tx base, article *model.Article) (uint, error) {
	id, err := tx.insert(ctx,
		"INSERT INTO articles (ticket_id, sender, channel, customer_visible, subject, body, body_html, author_id, "+
			"contact_id, from_address, to_addresses, cc_addresses, message_id, in_reply_to, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		article.TicketID, string(article.Sender), string(article.Channel), article.CustomerVisible,
		article.Subject, article.Body, nullableText(article.BodyHTML), article.AuthorID, article.ContactID,
		article.From, article.To, article.Cc, article.MessageID, article.InReplyTo, article.CreatedAt)
	if err != nil {
		return 0, apperror.Internal(err)
	}

	if article.Sending != nil {
		if err := insertSending(ctx, tx, id, article.Sending, article.CreatedAt); err != nil {
			return 0, err
		}
	}

	for _, file := range article.Files {
		file.ArticleID = id

		if file.ID, err = tx.insert(ctx,
			"INSERT INTO attachments (article_id, filename, content_type, size, content_id, content) VALUES (?, ?, ?, ?, ?, ?)",
			id, file.Filename, file.ContentType, file.Size, file.ContentID, file.Content); err != nil {
			return 0, apperror.Internal(err)
		}
	}

	if article.Minutes > 0 {
		_, err := tx.exec(ctx,
			"INSERT INTO time_accounting (ticket_id, article_id, minutes, created_by, created_at) VALUES (?, ?, ?, ?, ?)",
			article.TicketID, id, article.Minutes, article.AuthorID, article.CreatedAt)
		if err != nil {
			return 0, apperror.Internal(err)
		}
	}

	return id, nil
}

func insertHistory(ctx context.Context, tx base, history []model.HistoryEntry) error {
	for _, entry := range history {
		_, err := tx.exec(ctx,
			"INSERT INTO ticket_history (ticket_id, at, actor_kind, actor_id, event, old_value, new_value) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?)",
			entry.TicketID, entry.At, string(entry.Actor), entry.ActorID, string(entry.Event),
			cut(entry.OldValue), cut(entry.NewValue))
		if err != nil {
			return apperror.Internal(err)
		}
	}

	return nil
}

func scanTicket(row scanner) (*model.Ticket, error) {
	var (
		ticket                        model.Ticket
		number                        sql.NullString
		owner, responsible, createdBy sql.NullInt64
		contact, organisation, level  sql.NullInt64
		mergedInto                    sql.NullInt64
		escalations                   sql.NullString
		channel                       string
		lockedAt, created, updated    dateTime
		closed, pending, reminded     dateTime
		responseDue, respondedAt      dateTime
		solutionDue, updateDue        dateTime
	)

	err := row.Scan(&ticket.ID, &number, &ticket.Title, &ticket.QueueID, &ticket.StateID, &ticket.PriorityID,
		&ticket.TypeID, &owner, &responsible, &contact, &organisation, &ticket.Locked, &lockedAt, &channel,
		&createdBy,
		&created, &updated, &closed, &pending, &level, &responseDue, &respondedAt, &solutionDue, &updateDue,
		&mergedInto, &reminded, &escalations)
	if err != nil {
		return nil, err
	}

	ticket.Number = number.String
	ticket.OwnerID = optionalID(owner)
	ticket.ResponsibleID = optionalID(responsible)
	ticket.ContactID = optionalID(contact)
	ticket.OrganisationID = optionalID(organisation)
	ticket.CreatedBy = optionalID(createdBy)
	ticket.Channel = model.Channel(channel)
	ticket.LockedAt = ptr(lockedAt)
	ticket.CreatedAt = created.Time
	ticket.UpdatedAt = updated.Time
	ticket.ClosedAt = ptr(closed)
	ticket.PendingUntil = ptr(pending)
	ticket.ServiceLevelID = optionalID(level)
	ticket.FirstResponseDue = ptr(responseDue)
	ticket.FirstResponseAt = ptr(respondedAt)
	ticket.SolutionDue = ptr(solutionDue)
	ticket.UpdateDue = ptr(updateDue)
	ticket.MergedInto = optionalID(mergedInto)
	ticket.RemindedAt = ptr(reminded)

	if ticket.Escalations, err = escalationsOf(escalations); err != nil {
		return nil, err
	}

	return &ticket, nil
}

// optionalID reads a key that may be absent.
func optionalID(id sql.NullInt64) *uint {
	if !id.Valid {
		return nil
	}

	value := uint(id.Int64)

	return &value
}

// cut keeps a history value within its column, VARCHAR(255), by characters
// rather than bytes so a word is not split in the middle of a letter.
func cut(value string) string {
	runes := []rune(value)
	if len(runes) <= 255 {
		return value
	}

	return string(runes[:255])
}
