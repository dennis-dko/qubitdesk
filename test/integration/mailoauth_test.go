//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/oidctest"
)

type mailOAuthResponse struct {
	ID              uint   `json:"id"`
	Name            string `json:"name"`
	ClientID        string `json:"clientId"`
	ClientSecretSet bool   `json:"clientSecretSet"`
	Scope           string `json:"scope"`
	PKCE            bool   `json:"pkce"`
	Authorized      bool   `json:"authorized"`
}

// A sign-in profile for a mail provider is kept over HTTP on every database by
// whoever may set communication up: its client secret is never handed out, a
// change that gives none keeps it, a provider's address over http elsewhere
// than on this machine is refused, and nobody else may touch it.
func TestASignInProfileIsKeptOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	created := admin.must(admin.api(http.MethodPost, "/mail-oauth-profiles", map[string]any{
		"name":         "Microsoft 365",
		"authUrl":      "https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize",
		"tokenUrl":     "https://login.microsoftonline.com/organizations/oauth2/v2.0/token",
		"clientId":     "client-1",
		"clientSecret": "application-secret",
		"scope":        "https://outlook.office.com/IMAP.AccessAsUser.All offline_access",
	}), http.StatusCreated)

	if strings.Contains(string(created.Body), "application-secret") {
		t.Fatalf("the answer hands the client secret out: %s", created.Body)
	}

	var profile mailOAuthResponse

	created.Data(t, &profile)

	if !profile.ClientSecretSet || !profile.PKCE || profile.Authorized || profile.ClientID != "client-1" {
		t.Errorf("the profile reads %+v; want a secret set, PKCE on and nobody signed in", profile)
	}

	path := "/mail-oauth-profiles/" + strconv.FormatUint(uint64(profile.ID), 10)

	admin.must(admin.api(http.MethodPut, path, map[string]any{"name": "Office"}), http.StatusOK).Data(t, &profile)

	if profile.Name != "Office" || !profile.ClientSecretSet {
		t.Errorf("a change giving no secret left %+v; want the secret kept", profile)
	}

	if plain := admin.api(http.MethodPost, "/mail-oauth-profiles", map[string]any{
		"name": "Plain", "authUrl": "http://login.example.com/authorize", "tokenUrl": "https://login.example.com/token",
		"clientId": "client-2",
	}); plain.Status != http.StatusBadRequest {
		t.Errorf("a provider over http on another machine was answered %d, want 400", plain.Status)
	}

	agent := a.signInAsAgent(admin, "Agnes Agent", "agnes@example.com")
	if seen := agent.api(http.MethodGet, "/mail-oauth-profiles", nil); seen.Status != http.StatusForbidden {
		t.Errorf("an agent reading the sign-in profiles was answered %d, want 403", seen.Status)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)

	if gone := admin.api(http.MethodGet, path, nil); gone.Status != http.StatusNotFound {
		t.Errorf("a deleted profile was answered %d, want 404", gone.Status)
	}
}

// A sign-in at the provider through a profile goes there and back over HTTP on
// every database: the installation sends the browser to the provider with a
// code challenge, takes the code the provider sends it back with, and keeps the
// refresh token - once; the same answer brought back again finishes nothing.
func TestASignInAtTheProviderGoesThereAndBackOverHTTP(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)
	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var profile mailOAuthResponse

	admin.must(admin.api(http.MethodPost, "/mail-oauth-profiles", map[string]any{
		"name": "Provider", "authUrl": provider.URL + "/authorize", "tokenUrl": provider.URL + "/token",
		"clientId": oidctest.ClientID, "clientSecret": oidctest.ClientSecret, "scope": "mail offline_access",
	}), http.StatusCreated).Data(t, &profile)

	path := "/mail-oauth-profiles/" + strconv.FormatUint(uint64(profile.ID), 10)

	var begun struct {
		URL         string `json:"url"`
		RedirectURI string `json:"redirectUri"`
	}

	admin.must(admin.api(http.MethodPost, path+"/authorize", nil), http.StatusCreated, http.StatusOK).Data(t, &begun)

	if !strings.HasSuffix(begun.RedirectURI, "/mail-oauth/done") || !strings.Contains(begun.URL, "code_challenge=") {
		t.Fatalf("beginning answered %+v; want the provider's address with a challenge and this installation's page",
			begun)
	}

	back := oidctest.Follow(t, begun.URL)
	answer := map[string]any{"state": back.Query().Get("state"), "code": back.Query().Get("code")}

	admin.must(admin.api(http.MethodPost, path+"/finish", answer), http.StatusCreated, http.StatusOK).Data(t, &profile)

	if !profile.Authorized || provider.Exchanged() != 1 {
		t.Errorf("finishing left %+v after %d exchange(s); want it signed in after one", profile, provider.Exchanged())
	}

	if again := admin.api(http.MethodPost, path+"/finish", answer); again.Status != http.StatusBadRequest ||
		codeOf(again) != "mailOAuthRoundUnknown" {
		t.Errorf("the same answer brought back again was answered %d %s", again.Status, again.Body)
	}
}
