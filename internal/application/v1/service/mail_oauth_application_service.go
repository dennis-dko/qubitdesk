package service

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// maxOAuthSecretLength bounds a client secret as it is typed; sealed it is
// longer, which its column allows for.
const maxOAuthSecretLength = 500

// MailOAuthApplicationService administers the profiles the installation signs
// in to a mail provider with through OAuth 2. A client secret and a refresh
// token are sealed where the installation has a key and never handed out, and a
// provider's addresses are https - or http on the loopback address alone, where
// nothing crosses a network, as a mailbox is reached in the clear only there.
type MailOAuthApplicationService struct {
	profiles repository.MailOAuthProfileRepository
	secrets  *security.Sealer
	client   MailOAuthClient
	rounds   pendingStore[mailOAuthRound]
	now      func() time.Time

	// access is held while a refresh token is used or written, and tokens are
	// the access tokens got, by profile - see AccessToken.
	access sync.Mutex
	tokens map[uint]mailAccess

	// accounts and outgoing are what signs in through a profile - see WithUsers.
	accounts repository.MailAccountRepository
	outgoing OutgoingServer
}

// NewMailOAuthApplicationService wires the profiles. secrets may be nil, which
// stores the secrets as they are, as an installation without a key stores
// every secret.
func NewMailOAuthApplicationService(
	profiles repository.MailOAuthProfileRepository,
	secrets *security.Sealer,
) *MailOAuthApplicationService {
	return &MailOAuthApplicationService{
		profiles: profiles, secrets: secrets, rounds: pendingStore[mailOAuthRound]{lifetime: mailOAuthRoundLifetime},
		now: time.Now, tokens: map[uint]mailAccess{},
	}
}

// WithUsers attaches what signs in through a profile - the mailboxes and the
// outgoing server - so that a profile one of them still signs in through is not
// deleted from under it. Optional: without them nothing is counted.
func (s *MailOAuthApplicationService) WithUsers(
	accounts repository.MailAccountRepository,
	outgoing OutgoingServer,
) *MailOAuthApplicationService {
	s.accounts, s.outgoing = accounts, outgoing

	return s
}

// List reads every profile, by name.
func (s *MailOAuthApplicationService) List(ctx context.Context) ([]*model.MailOAuthProfile, error) {
	return s.profiles.GetAll(ctx)
}

func (s *MailOAuthApplicationService) Get(ctx context.Context, id uint) (*model.MailOAuthProfile, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.profiles.GetByID(ctx, id)
}

// Create makes a profile, its client secret sealed. Nobody has signed in at the
// provider through it yet.
func (s *MailOAuthApplicationService) Create(
	ctx context.Context,
	cmd command.MailOAuthProfileCommand,
) (*model.MailOAuthProfile, error) {
	var missing []string

	// In the order the form asks for them, which a map would not keep.
	for _, required := range []struct {
		field string
		value *string
	}{
		{"name", cmd.Name}, {"authUrl", cmd.AuthURL}, {"tokenUrl", cmd.TokenURL}, {"clientId", cmd.ClientID},
	} {
		if required.value == nil {
			missing = append(missing, required.field)
		}
	}

	if len(missing) > 0 {
		return nil, apperror.InvalidFields(missing...)
	}

	profile := &model.MailOAuthProfile{PKCE: true, Valid: true}
	if err := s.apply(ctx, profile, cmd); err != nil {
		return nil, err
	}

	return s.profiles.Save(ctx, profile)
}

// Update changes a profile. A sign-in made through it is taken away once the
// provider, the application or what it asks for changes, because the refresh
// token belongs to those; a new client secret for the same application keeps
// it.
func (s *MailOAuthApplicationService) Update(
	ctx context.Context,
	id uint,
	cmd command.MailOAuthProfileCommand,
) (*model.MailOAuthProfile, error) {
	profile, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	was := *profile

	if err := s.apply(ctx, profile, cmd); err != nil {
		return nil, err
	}

	updated, err := s.profiles.Update(ctx, profile)
	if err != nil {
		return nil, err
	}

	moved := was.AuthURL != profile.AuthURL || was.TokenURL != profile.TokenURL ||
		was.ClientID != profile.ClientID || was.Scope != profile.Scope
	if moved && updated.Authorized() {
		if err := s.setRefreshToken(ctx, id, "", nil); err != nil {
			return nil, err
		}

		updated.RefreshToken, updated.AuthorizedAt = "", nil
	}

	return updated, nil
}

// Delete removes a profile nothing signs in through any more. One a mailbox or
// the outgoing server still names is refused with how many of each, and not
// retired in its place: a retired profile goes on signing in what names it, so
// the way out is to switch those to another way of signing in first.
func (s *MailOAuthApplicationService) Delete(ctx context.Context, id uint) error {
	profile, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	mailboxes, servers, err := s.signingInThrough(ctx, id)
	if err != nil {
		return err
	}

	if mailboxes > 0 || servers > 0 {
		return apperror.Conflictf("%d mailbox(es) and %d outgoing server(s) sign in through the sign-in profile %q",
			mailboxes, servers, profile.Name).WithCode("mailOAuthInUse", profile.Name, mailboxes, servers)
	}

	return s.profiles.Delete(ctx, id)
}

// signingInThrough counts the mailboxes and the outgoing servers, of which
// there is one, that name the profile, whether or not they are in use: a
// mailbox not read or a server without a host signs in through it again once
// it is.
func (s *MailOAuthApplicationService) signingInThrough(ctx context.Context, id uint) (int, int, error) {
	var mailboxes, servers int

	if s.accounts != nil {
		accounts, err := s.accounts.GetAll(ctx)
		if err != nil {
			return 0, 0, err
		}

		for _, account := range accounts {
			if account.OAuthProfileID != nil && *account.OAuthProfileID == id {
				mailboxes++
			}
		}
	}

	if s.outgoing != nil {
		server, err := s.outgoing(ctx)
		if err != nil {
			return 0, 0, err
		}

		if server.OAuthProfileID != nil && *server.OAuthProfileID == id {
			servers++
		}
	}

	return mailboxes, servers, nil
}

// apply writes what cmd says onto profile and refuses what a profile cannot
// hold: a provider's address that is not https, or http elsewhere than on this
// machine; a missing name or application; and a name another profile has, case
// aside. A client secret given is sealed; given empty it is taken away.
func (s *MailOAuthApplicationService) apply(
	ctx context.Context,
	profile *model.MailOAuthProfile,
	cmd command.MailOAuthProfileCommand,
) error {
	for field, value := range map[*string]*string{
		&profile.Name: cmd.Name, &profile.AuthURL: cmd.AuthURL, &profile.TokenURL: cmd.TokenURL,
		&profile.ClientID: cmd.ClientID, &profile.Scope: cmd.Scope,
	} {
		if value != nil {
			*field = strings.TrimSpace(*value)
		}
	}

	if cmd.Scope != nil {
		profile.Scope = strings.Join(strings.Fields(profile.Scope), " ")
	}

	if cmd.PKCE != nil {
		profile.PKCE = *cmd.PKCE
	}

	if !applyValidity(&profile.Valid, &profile.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	var invalid []string

	if profile.Name == "" || model.TooLong(profile.Name, model.MaxCatalogNameLength) {
		invalid = append(invalid, "name")
	}

	if !oauthEndpoint(profile.AuthURL) || model.TooLong(profile.AuthURL, model.MaxOAuthURLLength) {
		invalid = append(invalid, "authUrl")
	}

	if !oauthEndpoint(profile.TokenURL) || model.TooLong(profile.TokenURL, model.MaxOAuthURLLength) {
		invalid = append(invalid, "tokenUrl")
	}

	if profile.ClientID == "" || model.TooLong(profile.ClientID, model.MaxOAuthClientLength) {
		invalid = append(invalid, "clientId")
	}

	if model.TooLong(profile.Scope, model.MaxOAuthScopeLength) {
		invalid = append(invalid, "scope")
	}

	if cmd.ClientSecret != nil && model.TooLong(*cmd.ClientSecret, maxOAuthSecretLength) {
		invalid = append(invalid, "clientSecret")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	if err := s.nameIsFree(ctx, profile); err != nil {
		return err
	}

	if cmd.ClientSecret != nil {
		sealed := ""

		if secret := strings.TrimSpace(*cmd.ClientSecret); secret != "" {
			var err error
			if sealed, err = s.secrets.Seal(secret); err != nil {
				return apperror.Internal(err)
			}
		}

		profile.ClientSecret = sealed
	}

	return nil
}

// choosableProfile refuses a sign-in profile that cannot be chosen: one not
// there, or one no longer offered unless named is it already - a profile
// retired since stays where it is named. The refusal names oauthProfileId, the
// field every form chooses a profile in; without profiles nothing is choosable.
func choosableProfile(ctx context.Context, profiles *MailOAuthApplicationService, id uint, named *uint) error {
	if profiles == nil {
		return apperror.InvalidFields("oauthProfileId")
	}

	profile, err := profiles.Get(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return apperror.InvalidFields("oauthProfileId")
	}

	if err != nil {
		return err
	}

	if !profile.Valid && (named == nil || *named != profile.ID) {
		return apperror.InvalidFields("oauthProfileId")
	}

	return nil
}

// nameIsFree refuses a name another profile has, case aside.
func (s *MailOAuthApplicationService) nameIsFree(ctx context.Context, profile *model.MailOAuthProfile) error {
	all, err := s.profiles.GetAll(ctx)
	if err != nil {
		return err
	}

	for _, other := range all {
		if other.ID != profile.ID && strings.EqualFold(other.Name, profile.Name) {
			return apperror.Conflictf("a sign-in profile named %q already exists", other.Name).
				WithCode("mailOAuthNameTaken", other.Name)
		}
	}

	return nil
}

// oauthEndpoint reports whether raw is a provider's address a profile can
// hold: absolute, with a host and no fragment or credentials, over https - or
// http on the loopback address, where nothing crosses a network.
func oauthEndpoint(raw string) bool {
	address, err := url.Parse(raw)
	if err != nil || address.Host == "" || address.Fragment != "" || address.User != nil {
		return false
	}

	switch address.Scheme {
	case "https":
		return true
	case "http":
		return model.Loopback(address.Hostname())
	}

	return false
}
