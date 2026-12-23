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

// MailOAuthProfileRepository keeps the profiles in mail_oauth_profiles.
type MailOAuthProfileRepository struct{ base }

// NewMailOAuthProfileRepository creates the repository for the given dialect.
func NewMailOAuthProfileRepository(db DB, dialect string) *MailOAuthProfileRepository {
	return &MailOAuthProfileRepository{base{db: db, dialect: dialect}}
}

var _ repository.MailOAuthProfileRepository = (*MailOAuthProfileRepository)(nil)

const mailOAuthColumns = "id, name, auth_url, token_url, client_id, client_secret, scope, pkce, valid, invalid_for_now, " +
	"refresh_token, authorized_at"

func (r *MailOAuthProfileRepository) GetAll(ctx context.Context) ([]*model.MailOAuthProfile, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+mailOAuthColumns+" FROM mail_oauth_profiles ORDER BY name, id")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	profiles := make([]*model.MailOAuthProfile, 0)

	for rows.Next() {
		profile, scanErr := scanMailOAuthProfile(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		profiles = append(profiles, profile)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return profiles, nil
}

func (r *MailOAuthProfileRepository) GetByID(ctx context.Context, id uint) (*model.MailOAuthProfile, error) {
	profile, err := scanMailOAuthProfile(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+mailOAuthColumns+" FROM mail_oauth_profiles WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("mailoauth", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return profile, nil
}

func (r *MailOAuthProfileRepository) Save(
	ctx context.Context,
	profile *model.MailOAuthProfile,
) (*model.MailOAuthProfile, error) {
	id, err := r.insert(ctx,
		"INSERT INTO mail_oauth_profiles (name, auth_url, token_url, client_id, client_secret, scope, pkce, valid, invalid_for_now, "+
			"refresh_token) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '')",
		profile.Name, profile.AuthURL, profile.TokenURL, profile.ClientID, profile.ClientSecret, profile.Scope,
		profile.PKCE, profile.Valid, profile.InvalidForNow)
	if err != nil {
		return nil, translateMailOAuthErr(err, profile.Name)
	}

	return r.GetByID(ctx, id)
}

func (r *MailOAuthProfileRepository) Update(
	ctx context.Context,
	profile *model.MailOAuthProfile,
) (*model.MailOAuthProfile, error) {
	found, err := r.update(ctx, "mail_oauth_profiles",
		"UPDATE mail_oauth_profiles SET name = ?, auth_url = ?, token_url = ?, client_id = ?, client_secret = ?, "+
			"scope = ?, pkce = ?, valid = ?, invalid_for_now = ? WHERE id = ?",
		profile.ID,
		profile.Name, profile.AuthURL, profile.TokenURL, profile.ClientID, profile.ClientSecret, profile.Scope,
		profile.PKCE, profile.Valid, profile.InvalidForNow, profile.ID)
	if err != nil {
		return nil, translateMailOAuthErr(err, profile.Name)
	}

	if !found {
		return nil, apperror.NotFound("mailoauth", strconv.FormatUint(uint64(profile.ID), 10))
	}

	return r.GetByID(ctx, profile.ID)
}

func (r *MailOAuthProfileRepository) SetRefreshToken(ctx context.Context, id uint, sealed string, at *time.Time) error {
	var moment any
	if at != nil {
		moment = at.UTC()
	}

	found, err := r.update(ctx, "mail_oauth_profiles",
		"UPDATE mail_oauth_profiles SET refresh_token = ?, authorized_at = ? WHERE id = ?", id, sealed, moment, id)
	if err != nil {
		return apperror.Internal(err)
	}

	if !found {
		return apperror.NotFound("mailoauth", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *MailOAuthProfileRepository) Delete(ctx context.Context, id uint) error {
	affected, err := r.exec(ctx, "DELETE FROM mail_oauth_profiles WHERE id = ?", id)
	if err != nil {
		return apperror.Internal(err)
	}

	if affected == 0 {
		return apperror.NotFound("mailoauth", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func scanMailOAuthProfile(row interface{ Scan(dest ...any) error }) (*model.MailOAuthProfile, error) {
	var (
		profile    model.MailOAuthProfile
		authorized dateTime
	)

	if err := row.Scan(&profile.ID, &profile.Name, &profile.AuthURL, &profile.TokenURL, &profile.ClientID,
		&profile.ClientSecret, &profile.Scope, &profile.PKCE, &profile.Valid, &profile.InvalidForNow, &profile.RefreshToken,
		&authorized); err != nil {
		return nil, err
	}

	profile.AuthorizedAt = ptr(authorized)

	return &profile, nil
}

func translateMailOAuthErr(err error, name string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a sign-in profile named %q already exists", name).
			WithCode("mailOAuthNameTaken", name)
	}

	return apperror.Internal(err)
}
