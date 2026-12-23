package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailAccountRepository keeps the mailboxes in mail_accounts.
type MailAccountRepository struct{ base }

// NewMailAccountRepository creates the repository over db.
func NewMailAccountRepository(db DB, dialect string) *MailAccountRepository {
	return &MailAccountRepository{base{db: db, dialect: dialect}}
}

var _ repository.MailAccountRepository = (*MailAccountRepository)(nil)

const mailAccountColumns = "id, name, host, port, username, password, security, folder, queue_id, active, " +
	"last_fetch_at, last_error, oauth_profile_id, comment"

func scanMailAccount(row interface{ Scan(dest ...any) error }) (*model.MailAccount, error) {
	var (
		account  model.MailAccount
		security string
		fetched  sql.NullTime
		profile  sql.NullInt64
	)

	if err := row.Scan(&account.ID, &account.Name, &account.Host, &account.Port, &account.Username,
		&account.Password, &security, &account.Folder, &account.QueueID, &account.Active, &fetched,
		&account.LastError, &profile, &account.Comment); err != nil {
		return nil, err
	}

	account.Security = model.MailSecurity(security)
	account.OAuthProfileID = optionalID(profile)

	if fetched.Valid {
		at := fetched.Time
		account.LastFetchAt = &at
	}

	return &account, nil
}

func (r *MailAccountRepository) GetAll(ctx context.Context) ([]*model.MailAccount, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+mailAccountColumns+" FROM mail_accounts ORDER BY name")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	accounts := make([]*model.MailAccount, 0)

	for rows.Next() {
		account, scanErr := scanMailAccount(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		accounts = append(accounts, account)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return accounts, nil
}

func (r *MailAccountRepository) GetByID(ctx context.Context, id uint) (*model.MailAccount, error) {
	account, err := scanMailAccount(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+mailAccountColumns+" FROM mail_accounts WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("mailbox", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return account, nil
}

func (r *MailAccountRepository) Save(ctx context.Context, account *model.MailAccount) (*model.MailAccount, error) {
	id, err := r.insert(ctx,
		"INSERT INTO mail_accounts (name, host, port, username, password, security, folder, queue_id, active, "+
			"oauth_profile_id, comment) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		account.Name, account.Host, account.Port, account.Username, account.Password, string(account.Security),
		account.Folder, account.QueueID, account.Active, account.OAuthProfileID, account.Comment)
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

func (r *MailAccountRepository) Update(ctx context.Context, account *model.MailAccount) (*model.MailAccount, error) {
	found, err := r.update(ctx, "mail_accounts",
		"UPDATE mail_accounts SET name = ?, host = ?, port = ?, username = ?, password = ?, security = ?, "+
			"folder = ?, queue_id = ?, active = ?, oauth_profile_id = ?, comment = ? WHERE id = ?",
		account.ID,
		account.Name, account.Host, account.Port, account.Username, account.Password, string(account.Security),
		account.Folder, account.QueueID, account.Active, account.OAuthProfileID, account.Comment, account.ID)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, apperror.NotFound("mailbox", strconv.FormatUint(uint64(account.ID), 10))
	}

	return r.GetByID(ctx, account.ID)
}

func (r *MailAccountRepository) Delete(ctx context.Context, id uint) error {
	removed, err := r.exec(ctx, "DELETE FROM mail_accounts WHERE id = ?", id)
	if err != nil {
		return err
	}

	if removed == 0 {
		return apperror.NotFound("mailbox", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *MailAccountRepository) RecordFetch(ctx context.Context, id uint, at time.Time, failure string) error {
	_, err := r.exec(ctx, "UPDATE mail_accounts SET last_fetch_at = ?, last_error = ? WHERE id = ?",
		at.UTC(), failure, id)

	return err
}
