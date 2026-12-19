package service

import (
	"context"
	"errors"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// mailTokenMargin is how much of an access token's life must be left for it to
// be handed out again rather than got anew: enough for a sign-in that starts
// now to be over before the token runs out under it.
const mailTokenMargin = time.Minute

// mailAccess is an access token got for a profile, when it runs out, and the
// refresh token it was got with: one got with another belongs to a sign-in
// replaced since - through this service, or past it by a restore, which writes
// the table without asking it.
type mailAccess struct {
	token, refreshToken string
	expiry              time.Time
}

// AccessToken is a token the profile's provider takes for the mail now: the one
// got last while it has mailTokenMargin left, else one got anew with the
// refresh token. A provider that hands out a new refresh token with it may stop
// taking the old one once it has been used, so the new one is kept before the
// access token is handed out.
//
// One renewal at a time, and nothing else writes a refresh token meanwhile:
// two renewals with the same token can leave the second refused, and a renewal
// finishing after a new sign-in, or after a change that took the sign-in away,
// would write the old sign-in back over it.
func (s *MailOAuthApplicationService) AccessToken(ctx context.Context, id uint) (string, error) {
	s.access.Lock()
	defer s.access.Unlock()

	profile, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}

	if !profile.Authorized() {
		return "", apperror.Invalidf("nobody has signed in at the provider through the profile %q", profile.Name).
			WithCode("mailOAuthNotSignedIn", profile.Name)
	}

	refresh, err := s.secrets.Open(profile.RefreshToken)
	if err != nil {
		return "", apperror.Internal(err)
	}

	if got, ok := s.tokens[id]; ok && got.refreshToken == refresh && s.now().Add(mailTokenMargin).Before(got.expiry) {
		return got.token, nil
	}

	if s.client == nil {
		return "", apperror.Internal(errors.New("no way to reach a mail provider is attached"))
	}

	secret, err := s.secrets.Open(profile.ClientSecret)
	if err != nil {
		return "", apperror.Internal(err)
	}

	access, keep, expiry, err := s.client.Refresh(ctx, *profile, secret, refresh)
	if err != nil {
		return "", apperror.Invalidf("%v", err).WithCode("mailOAuthRefreshFailed", profile.Name)
	}

	if keep != refresh {
		sealed, err := s.secrets.Seal(keep)
		if err != nil {
			return "", apperror.Internal(err)
		}

		if err := s.profiles.SetRefreshToken(ctx, id, sealed, profile.AuthorizedAt); err != nil {
			return "", err
		}
	}

	s.tokens[id] = mailAccess{token: access, refreshToken: keep, expiry: expiry}

	return access, nil
}

// setRefreshToken writes a profile's refresh token as SetRefreshToken does,
// while no renewal runs.
func (s *MailOAuthApplicationService) setRefreshToken(ctx context.Context, id uint, sealed string, at *time.Time) error {
	s.access.Lock()
	defer s.access.Unlock()

	return s.profiles.SetRefreshToken(ctx, id, sealed, at)
}
