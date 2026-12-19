package memory

import (
	"context"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// MailOAuthProfileRepository keeps sign-in profiles in memory, with the
// database's rule that a name is one profile's.
type MailOAuthProfileRepository struct {
	items *store[model.MailOAuthProfile]
}

// NewMailOAuthProfileRepository creates an empty profile repository.
func NewMailOAuthProfileRepository() *MailOAuthProfileRepository {
	return &MailOAuthProfileRepository{items: newStore[model.MailOAuthProfile]("mailoauth")}
}

var _ repository.MailOAuthProfileRepository = (*MailOAuthProfileRepository)(nil)

func (r *MailOAuthProfileRepository) GetAll(context.Context) ([]*model.MailOAuthProfile, error) {
	return r.items.all(), nil
}

func (r *MailOAuthProfileRepository) GetByID(_ context.Context, id uint) (*model.MailOAuthProfile, error) {
	return r.items.get(id)
}

func (r *MailOAuthProfileRepository) Save(
	_ context.Context,
	profile *model.MailOAuthProfile,
) (*model.MailOAuthProfile, error) {
	if err := r.nameTaken(profile); err != nil {
		return nil, err
	}

	kept := *profile
	kept.RefreshToken, kept.AuthorizedAt = "", nil

	return r.items.add(&kept, func(p *model.MailOAuthProfile, id uint) { p.ID = id }), nil
}

func (r *MailOAuthProfileRepository) Update(
	_ context.Context,
	profile *model.MailOAuthProfile,
) (*model.MailOAuthProfile, error) {
	if err := r.nameTaken(profile); err != nil {
		return nil, err
	}

	var updated *model.MailOAuthProfile

	err := r.items.change(profile.ID, func(stored *model.MailOAuthProfile) error {
		token, at := stored.RefreshToken, stored.AuthorizedAt
		*stored = *profile
		stored.RefreshToken, stored.AuthorizedAt = token, at

		copied := *stored
		updated = &copied

		return nil
	})

	return updated, err
}

func (r *MailOAuthProfileRepository) SetRefreshToken(_ context.Context, id uint, sealed string, at *time.Time) error {
	return r.items.change(id, func(stored *model.MailOAuthProfile) error {
		stored.RefreshToken, stored.AuthorizedAt = sealed, at

		return nil
	})
}

func (r *MailOAuthProfileRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

func (r *MailOAuthProfileRepository) nameTaken(profile *model.MailOAuthProfile) error {
	for _, other := range r.items.all() {
		if other.ID != profile.ID && other.Name == profile.Name {
			return apperror.Conflictf("a sign-in profile named %q already exists", profile.Name).
				WithCode("mailOAuthNameTaken", profile.Name)
		}
	}

	return nil
}
