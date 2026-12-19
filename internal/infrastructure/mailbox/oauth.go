package mailbox

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// OAuth reaches the provider a sign-in profile names, through x/oauth2: where a
// person's sign-in starts, the trade of the code that sign-in brings back for a
// refresh token, and the trade of that refresh token for access.
type OAuth struct {
	client *http.Client
}

// NewOAuth makes the provider's client, waiting no longer than timeout for any
// one answer.
func NewOAuth(timeout time.Duration) *OAuth {
	return &OAuth{client: &http.Client{Timeout: timeout}}
}

// AuthCodeURL is where the browser is sent to sign in at the provider, with a
// code challenge made from verifier where the profile sends one. It asks for
// consent every time, because Google hands out a refresh token only with a
// consent given - a second sign-in would otherwise bring none back.
func (o *OAuth) AuthCodeURL(profile model.MailOAuthProfile, clientSecret, redirectURI, state, verifier string) string {
	options := []oauth2.AuthCodeOption{oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent")}
	if profile.PKCE {
		options = append(options, oauth2.S256ChallengeOption(verifier))
	}

	return config(profile, clientSecret, redirectURI).AuthCodeURL(state, options...)
}

// Exchange trades the code a sign-in brought back for the refresh token the
// installation gets access with from then on - "" where the provider gave none,
// which it does when it was not asked for offline access.
func (o *OAuth) Exchange(
	ctx context.Context,
	profile model.MailOAuthProfile,
	clientSecret, redirectURI, code, verifier string,
) (string, error) {
	var options []oauth2.AuthCodeOption
	if profile.PKCE {
		options = append(options, oauth2.VerifierOption(verifier))
	}

	token, err := config(profile, clientSecret, redirectURI).Exchange(o.bound(ctx), code, options...)
	if err != nil {
		return "", fmt.Errorf("the provider did not trade the code: %w", err)
	}

	return token.RefreshToken, nil
}

// Refresh trades a refresh token for access, and answers the refresh token to
// keep from now on: a new one where the provider turned the old one in, as
// Microsoft does, or the old one where it did not.
func (o *OAuth) Refresh(
	ctx context.Context,
	profile model.MailOAuthProfile,
	clientSecret, refreshToken string,
) (access, keep string, expiry time.Time, err error) {
	token, err := config(profile, clientSecret, "").TokenSource(o.bound(ctx),
		&oauth2.Token{RefreshToken: refreshToken}).Token()
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("the provider did not give access: %w", err)
	}

	keep = token.RefreshToken
	if keep == "" {
		keep = refreshToken
	}

	return token.AccessToken, keep, token.Expiry, nil
}

// bound hands x/oauth2 the client with its timeout, which it reads from the
// context.
func (o *OAuth) bound(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, o.client)
}

func config(profile model.MailOAuthProfile, clientSecret, redirectURI string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     profile.ClientID,
		ClientSecret: clientSecret,
		Endpoint:     oauth2.Endpoint{AuthURL: profile.AuthURL, TokenURL: profile.TokenURL},
		RedirectURL:  redirectURI,
		Scopes:       strings.Fields(profile.Scope),
	}
}
