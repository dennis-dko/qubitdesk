package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// PictureRepository keeps the picture each account is shown by, one at most.
type PictureRepository interface {
	// ForUser returns somebody's picture as the copy the interface draws, or a
	// not-found error when they have none. Without its Source: that is many times
	// the size, and only choosing another part wants it.
	ForUser(ctx context.Context, userID uint) (*model.Picture, error)

	// SourceOf returns somebody's picture with the picture its part was cut from
	// and the part chosen, or a not-found error when they have none.
	SourceOf(ctx context.Context, userID uint) (*model.Picture, error)

	// ChangedAt reports when somebody's picture was last kept, and false when
	// they have none, without reading the picture itself: every page load asks.
	ChangedAt(ctx context.Context, userID uint) (time.Time, bool, error)

	// Replace stores somebody's picture in place of the one they had - its copy,
	// its Source and its Crop together.
	Replace(ctx context.Context, picture *model.Picture) error

	// Delete removes somebody's picture, and reports whether there was one.
	Delete(ctx context.Context, userID uint) (bool, error)
}
