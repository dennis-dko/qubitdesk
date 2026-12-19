package repository

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// MailOAuthProfileRepository keeps the profiles the installation signs in to a
// mail provider with. A name is one profile's.
type MailOAuthProfileRepository interface {
	GetAll(ctx context.Context) ([]*model.MailOAuthProfile, error)
	GetByID(ctx context.Context, id uint) (*model.MailOAuthProfile, error)
	Save(ctx context.Context, profile *model.MailOAuthProfile) (*model.MailOAuthProfile, error)

	// Update writes what a person sets on a profile and leaves its refresh
	// token and when it was given alone, which only SetRefreshToken writes - a
	// change made while a sign-in at the provider finishes would otherwise
	// write back the token from before it.
	Update(ctx context.Context, profile *model.MailOAuthProfile) (*model.MailOAuthProfile, error)

	// SetRefreshToken stores the sealed refresh token a sign-in at the provider
	// gave, or a renewal of it, and when; an empty token and no moment take the
	// sign-in away.
	SetRefreshToken(ctx context.Context, id uint, sealed string, at *time.Time) error

	Delete(ctx context.Context, id uint) error
}
