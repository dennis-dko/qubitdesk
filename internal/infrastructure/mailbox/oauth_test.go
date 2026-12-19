package mailbox_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/test/oidctest"
)

// A sign-in at the provider through a profile brings back a code the
// installation trades for a refresh token - only with the verifier its
// challenge was made from - and that refresh token is traded for access and a
// new refresh token, the old one turned in for good.
func TestASignInAtTheProviderBringsARefreshTokenThatGivesAccess(t *testing.T) {
	ctx := context.Background()
	provider := oidctest.Start(t)
	oauth := mailbox.NewOAuth(5 * time.Second)
	profile := model.MailOAuthProfile{
		AuthURL: provider.URL + "/authorize", TokenURL: provider.URL + "/token", ClientID: oidctest.ClientID,
		Scope: "mail offline_access", PKCE: true,
	}
	redirect := "http://localhost:8080/mail-oauth/done"
	verifier := oauth2.GenerateVerifier()

	address := oauth.AuthCodeURL(profile, oidctest.ClientSecret, redirect, "state-1", verifier)

	back := oidctest.Follow(t, address)
	if back.Query().Get("state") != "state-1" || back.Query().Get("code") == "" {
		t.Fatalf("the provider sent the browser back to %s", back)
	}

	if _, err := oauth.Exchange(ctx, profile, oidctest.ClientSecret, redirect, back.Query().Get("code"),
		oauth2.GenerateVerifier()); err == nil {
		t.Fatal("a code was traded with a verifier its challenge was not made from")
	}

	back = oidctest.Follow(t, oauth.AuthCodeURL(profile, oidctest.ClientSecret, redirect, "state-2", verifier))

	refresh, err := oauth.Exchange(ctx, profile, oidctest.ClientSecret, redirect, back.Query().Get("code"), verifier)
	if err != nil || refresh == "" {
		t.Fatalf("trading the code answered %q, %v; want a refresh token", refresh, err)
	}

	access, keep, expiry, err := oauth.Refresh(ctx, profile, oidctest.ClientSecret, refresh)
	if err != nil || !provider.GaveAccess(access) || keep == "" || keep == refresh || !expiry.After(time.Now()) {
		t.Fatalf("the refresh answered access %q, keep %q until %v (%v); want access the provider gave, a new "+
			"refresh token and a time still to come", access, keep, expiry, err)
	}

	if _, _, _, err := oauth.Refresh(ctx, profile, oidctest.ClientSecret, refresh); err == nil {
		t.Error("the refresh token turned in was traded again")
	}

	if _, _, _, err := oauth.Refresh(ctx, profile, oidctest.ClientSecret, keep); err != nil {
		t.Errorf("the refresh token to keep was refused: %v", err)
	}
}
