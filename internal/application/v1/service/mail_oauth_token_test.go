package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
)

// signInThrough finishes a sign-in at provider through the profile given, which
// leaves refresh as its refresh token.
func signInThrough(t *testing.T, profiles *service.MailOAuthApplicationService, provider *fakeMailProvider, id uint,
	refresh string,
) {
	t.Helper()

	provider.refresh = refresh

	if _, err := profiles.BeginSignIn(context.Background(), id, 7, "https://desk.example/mail-oauth/done"); err != nil {
		t.Fatal(err)
	}

	if _, err := profiles.FinishSignIn(context.Background(), id, 7, provider.state, "code"); err != nil {
		t.Fatal(err)
	}
}

// An access token is got with the profile's refresh token and handed out again
// while more than a minute of it is left; then one is got anew. A refresh token
// the provider hands out in place of the old one is kept, sealed, with the
// moment of the sign-in it renews, and the next renewal uses it.
func TestAnAccessTokenIsGotWithTheRefreshTokenAndKeptWhileItLasts(t *testing.T) {
	ctx := context.Background()
	profiles, table, secrets := newMailOAuthFixture(t)
	provider := &fakeMailProvider{}
	clock := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	profiles.WithClient(provider).WithClock(func() time.Time { return clock })

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatal(err)
	}

	signInThrough(t, profiles, provider, made.ID, "refresh-token-1")
	signedInAt := clock

	provider.expires = clock.Add(time.Hour)

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-1" {
		t.Fatalf("the first token was %q, %v; want access-1", token, err)
	}

	clock = clock.Add(58 * time.Minute)

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-1" ||
		len(provider.renewedWith) != 1 {
		t.Errorf("two minutes before it ran out the token was %q, %v, after %d renewals; want access-1 again",
			token, err, len(provider.renewedWith))
	}

	clock = clock.Add(90 * time.Second)
	provider.expires = clock.Add(time.Hour)
	provider.rotate = "refresh-token-2"

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-2" {
		t.Fatalf("thirty seconds before it ran out the token was %q, %v; want a new one", token, err)
	}

	stored, _ := table.GetByID(ctx, made.ID)
	if opened, err := secrets.Open(stored.RefreshToken); err != nil || opened != "refresh-token-2" ||
		stored.RefreshToken == "refresh-token-2" || stored.AuthorizedAt == nil || !stored.AuthorizedAt.Equal(signedInAt) {
		t.Errorf("after the provider handed out another refresh token the table holds %q (opens to %q, %v) "+
			"signed in at %v; want the new one sealed, signed in at %v",
			stored.RefreshToken, opened, err, stored.AuthorizedAt, signedInAt)
	}

	clock = clock.Add(2 * time.Hour)
	provider.rotate = ""

	if _, err := profiles.AccessToken(ctx, made.ID); err != nil {
		t.Fatal(err)
	}

	if want := []string{"refresh-token-1", "refresh-token-1", "refresh-token-2"}; !slices.Equal(provider.renewedWith, want) {
		t.Errorf("the provider was asked with %v, want %v", provider.renewedWith, want)
	}
}

// No access token is got through a profile nobody has signed in through, nor
// once a change has taken the sign-in away, whatever was got before; one the
// provider refuses is a refusal of its own; and neither a new sign-in nor a
// refresh token written past the service, as a restore writes one, is answered
// with a token got under the sign-in it replaced.
func TestAnAccessTokenIsGotOnlyUnderTheSignInThatStands(t *testing.T) {
	ctx := context.Background()
	profiles, table, secrets := newMailOAuthFixture(t)
	provider := &fakeMailProvider{}
	clock := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	profiles.WithClient(provider).WithClock(func() time.Time { return clock })
	provider.expires = clock.Add(time.Hour)

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatal(err)
	}

	_, err = profiles.AccessToken(ctx, made.ID)
	refusedWith(t, err, "mailOAuthNotSignedIn")

	signInThrough(t, profiles, provider, made.ID, "refresh-token-1")

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-1" {
		t.Fatalf("the first token was %q, %v", token, err)
	}

	signInThrough(t, profiles, provider, made.ID, "refresh-token-2")

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-2" {
		t.Errorf("after signing in again the token was %q, %v; want one got under the new sign-in", token, err)
	}

	restored, err := secrets.Seal("refresh-token-3")
	if err != nil {
		t.Fatal(err)
	}

	if err := table.SetRefreshToken(ctx, made.ID, restored, &clock); err != nil {
		t.Fatal(err)
	}

	if token, err := profiles.AccessToken(ctx, made.ID); err != nil || token != "access-3" {
		t.Errorf("after a restore wrote another refresh token the token was %q, %v; want one got under it", token, err)
	}

	provider.renewalRefused = errors.New("invalid_grant: the user revoked the consent")
	clock = clock.Add(2 * time.Hour)

	_, err = profiles.AccessToken(ctx, made.ID)
	refusedWith(t, err, "mailOAuthRefreshFailed")

	if stored, _ := table.GetByID(ctx, made.ID); !stored.Authorized() {
		t.Error("a refused renewal took the sign-in away; it is the provider's to say, and a person's to repair")
	}

	provider.renewalRefused = nil
	clock = clock.Add(-2 * time.Hour)

	if _, err := profiles.Update(ctx, made.ID, command.MailOAuthProfileCommand{ClientID: ptr("client-2")}); err != nil {
		t.Fatal(err)
	}

	_, err = profiles.AccessToken(ctx, made.ID)
	refusedWith(t, err, "mailOAuthNotSignedIn")
}
