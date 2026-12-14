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

// PictureRepository keeps each account's picture in a SQL database.
type PictureRepository struct {
	base
}

// NewPictureRepository creates a picture repository for the given dialect.
func NewPictureRepository(db DB, dialect string) *PictureRepository {
	return &PictureRepository{base{db: db, dialect: dialect}}
}

var _ repository.PictureRepository = (*PictureRepository)(nil)

func (r *PictureRepository) ForUser(ctx context.Context, userID uint) (*model.Picture, error) {
	row := r.db.QueryRowContext(ctx,
		r.rebind("SELECT user_id, image, updated_at FROM user_pictures WHERE user_id = ?"), userID)

	var (
		picture   model.Picture
		updatedAt dateTime
	)

	err := row.Scan(&picture.UserID, &picture.Image, &updatedAt)
	if problem := problemReading(err, "picture", strconv.FormatUint(uint64(userID), 10)); problem != nil {
		return nil, problem
	}

	picture.UpdatedAt = updatedAt.Time

	return &picture, nil
}

func (r *PictureRepository) SourceOf(ctx context.Context, userID uint) (*model.Picture, error) {
	row := r.db.QueryRowContext(ctx,
		r.rebind("SELECT user_id, image, source, crop, updated_at FROM user_pictures WHERE user_id = ?"), userID)

	var (
		picture   model.Picture
		source    sql.NullString
		crop      string
		updatedAt dateTime
	)

	err := row.Scan(&picture.UserID, &picture.Image, &source, &crop, &updatedAt)
	if problem := problemReading(err, "picture", strconv.FormatUint(uint64(userID), 10)); problem != nil {
		return nil, problem
	}

	picture.Source = source.String
	picture.Crop = model.ParseCrop(crop)
	picture.UpdatedAt = updatedAt.Time

	return &picture, nil
}

func (r *PictureRepository) ChangedAt(ctx context.Context, userID uint) (time.Time, bool, error) {
	row := r.db.QueryRowContext(ctx, r.rebind("SELECT updated_at FROM user_pictures WHERE user_id = ?"), userID)

	var updatedAt dateTime

	if err := row.Scan(&updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, false, nil
		}

		return time.Time{}, false, apperror.Internal(err)
	}

	return updatedAt.Time, true, nil
}

// Replace stores the picture over the one its owner had, in one statement in each
// engine's own words, as a calendar feed is replaced.
func (r *PictureRepository) Replace(ctx context.Context, picture *model.Picture) error {
	query := `INSERT INTO user_pictures (user_id, image, source, crop, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET image = EXCLUDED.image, source = EXCLUDED.source,
			crop = EXCLUDED.crop, updated_at = EXCLUDED.updated_at`

	if r.dialect == DialectMySQL {
		query = `INSERT INTO user_pictures (user_id, image, source, crop, updated_at) VALUES (?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE image = VALUES(image), source = VALUES(source),
				crop = VALUES(crop), updated_at = VALUES(updated_at)`
	}

	if _, err := r.exec(ctx, query, picture.UserID, picture.Image, picture.Source, picture.Crop.String(),
		picture.UpdatedAt); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

func (r *PictureRepository) Delete(ctx context.Context, userID uint) (bool, error) {
	affected, err := r.exec(ctx, "DELETE FROM user_pictures WHERE user_id = ?", userID)
	if err != nil {
		return false, apperror.Internal(err)
	}

	return affected > 0, nil
}
