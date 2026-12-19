package service

import (
	"context"
	"errors"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// mailOAuthRoundLifetime is how long a sign-in at a mail provider may take
// between leaving for the provider and coming back, as an OpenID sign-in may.
const mailOAuthRoundLifetime = 10 * time.Minute

// MailOAuthClient reaches the provider a sign-in profile names: where a
// person's sign-in starts, the trade of the code it brings back for a refresh
// token, and the trade of that refresh token for access.
type MailOAuthClient interface {
	AuthCodeURL(profile model.MailOAuthProfile, clientSecret, redirectURI, state, verifier string) string
	Exchange(
		ctx context.Context, profile model.MailOAuthProfile, clientSecret, redirectURI, code, verifier string,
	) (string, error)
	Refresh(
		ctx context.Context, profile model.MailOAuthProfile, clientSecret, refreshToken string,
	) (access, keep string, expiry time.Time, err error)
}

// mailOAuthRound is a sign-in at a provider between leaving and coming back:
// the profile it is for, the account that began it - the only one that may
// finish it - and what the provider has to be shown again on the way back.
type mailOAuthRound struct {
	profileID, userID     uint
	verifier, redirectURI string
}

// WithClient attaches how the providers are reached. Optional for the
// profiles' own administration; without it no sign-in begins.
func (s *MailOAuthApplicationService) WithClient(client MailOAuthClient) *MailOAuthApplicationService {
	s.client = client

	return s
}

// WithClock replaces the clock a round's lifetime is counted by, for a test.
func (s *MailOAuthApplicationService) WithClock(now func() time.Time) *MailOAuthApplicationService {
	s.now = now

	return s
}

// BeginSignIn is where the browser of the account given goes to sign in at the
// provider through a profile still offered. The provider sends it back to
// redirectURI with what FinishSignIn takes, within mailOAuthRoundLifetime.
func (s *MailOAuthApplicationService) BeginSignIn(
	ctx context.Context,
	id, userID uint,
	redirectURI string,
) (string, error) {
	if s.client == nil {
		return "", apperror.Internal(errors.New("no way to reach a mail provider is attached"))
	}

	profile, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}

	if !profile.Valid {
		return "", apperror.Conflictf("the sign-in profile %q is no longer offered", profile.Name).
			WithCode("mailOAuthRetired", profile.Name)
	}

	secret, err := s.secrets.Open(profile.ClientSecret)
	if err != nil {
		return "", apperror.Internal(err)
	}

	round := mailOAuthRound{profileID: id, userID: userID, redirectURI: redirectURI}

	state, err := security.NewSessionToken()
	if err != nil {
		return "", apperror.Internal(err)
	}

	if round.verifier, err = security.NewSessionToken(); err != nil {
		return "", apperror.Internal(err)
	}

	s.rounds.put(state, round, s.now())

	return s.client.AuthCodeURL(*profile, secret, redirectURI, state, round.verifier), nil
}

// FinishSignIn trades what the provider sent the browser back with for the
// refresh token the installation gets access with from then on, and keeps it
// sealed. Only the account that began the round finishes it, once, for the
// profile it began it for; a provider that gives no refresh token - one not
// asked for offline access - leaves the profile as it was.
func (s *MailOAuthApplicationService) FinishSignIn(
	ctx context.Context,
	id, userID uint,
	state, code string,
) (*model.MailOAuthProfile, error) {
	round, found := s.rounds.take(state, s.now())
	if !found || round.profileID != id || round.userID != userID || s.client == nil {
		return nil, apperror.Invalidf("no sign-in of yours at the provider waits for this answer").
			WithCode("mailOAuthRoundUnknown")
	}

	profile, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	secret, err := s.secrets.Open(profile.ClientSecret)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	refresh, err := s.client.Exchange(ctx, *profile, secret, round.redirectURI, code, round.verifier)
	if err != nil {
		return nil, apperror.Invalidf("%v", err).WithCode("mailOAuthExchangeFailed")
	}

	if refresh == "" {
		return nil, apperror.Invalidf("the provider gave no refresh token; ask it for offline access").
			WithCode("mailOAuthNoRefreshToken")
	}

	sealed, err := s.secrets.Seal(refresh)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	now := s.now().UTC()
	if err := s.profiles.SetRefreshToken(ctx, id, sealed, &now); err != nil {
		return nil, err
	}

	return s.profiles.GetByID(ctx, id)
}
