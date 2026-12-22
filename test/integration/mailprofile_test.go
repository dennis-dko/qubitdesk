//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/imaptest"
	"github.com/dennis-dko/qubitdesk/test/oidctest"
	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// profileSignedInAt sets up a sign-in profile for provider and signs in at the
// provider through it, as somebody does on its card; it answers the profile.
func profileSignedInAt(t *testing.T, admin *client, provider *oidctest.Provider) uint {
	t.Helper()

	var profile mailOAuthResponse

	admin.must(admin.api(http.MethodPost, "/mail-oauth-profiles", map[string]any{
		"name": "Provider", "authUrl": provider.URL + "/authorize", "tokenUrl": provider.URL + "/token",
		"clientId": oidctest.ClientID, "clientSecret": oidctest.ClientSecret, "scope": "mail offline_access",
	}), http.StatusCreated).Data(t, &profile)

	path := "/mail-oauth-profiles/" + strconv.FormatUint(uint64(profile.ID), 10)

	var begun struct {
		URL string `json:"url"`
	}

	admin.must(admin.api(http.MethodPost, path+"/authorize", nil), http.StatusCreated, http.StatusOK).Data(t, &begun)

	back := oidctest.Follow(t, begun.URL)
	admin.must(admin.api(http.MethodPost, path+"/finish", map[string]any{
		"state": back.Query().Get("state"), "code": back.Query().Get("code"),
	}), http.StatusCreated, http.StatusOK)

	return profile.ID
}

// A mailbox at a provider that takes no password signs in through a sign-in
// profile over HTTP on every database: set up naming the profile and no
// password, it is tried and read with an access token the provider gave for the
// refresh token the sign-in left - got once for both, because it lasts - and
// what it holds becomes a ticket. Its row names the profile and has no
// password; the mailbox's password is not what opens it, and the profile is
// not deleted from under it.
func TestAMailboxSignsInThroughAProfileOverHTTP(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)
	port := imaptest.Start(t, imaptest.XOAuth2(provider.GaveAccess), imaptest.Holding([]byte(
		"From: Carl <carl@example.com>\r\nTo: desk@example.com\r\nSubject: Printer jams\r\n\r\nIt jams.\r\n"))).Port

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)
	profile := profileSignedInAt(t, admin, provider)

	mailbox := map[string]any{
		"name": "Provider mail", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"security": "none", "queueId": desk, "oauthProfileId": profile,
		"active": false,
	}

	var found struct {
		Messages uint32 `json:"messages"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts/check", mailbox), http.StatusCreated, http.StatusOK).
		Data(t, &found)

	if found.Messages != 1 {
		t.Errorf("trying the mailbox through the profile found %d messages, want the one there", found.Messages)
	}

	var made struct {
		ID             uint  `json:"id"`
		PasswordSet    bool  `json:"passwordSet"`
		OAuthProfileID *uint `json:"oauthProfileId"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", mailbox), http.StatusCreated).Data(t, &made)

	if made.PasswordSet || made.OAuthProfileID == nil || *made.OAuthProfileID != profile {
		t.Errorf("the mailbox was kept as %+v; want it naming profile %d with no password", made, profile)
	}

	var reading struct {
		Opened int      `json:"opened"`
		Failed []string `json:"failed"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts/"+strconv.FormatUint(uint64(made.ID), 10)+"/read", nil),
		http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 1 || len(reading.Failed) != 0 {
		t.Errorf("reading the mailbox through the profile did %+v; want the ticket opened", reading)
	}

	if provider.Refreshed() != 1 {
		t.Errorf("the provider was asked for access %d times; want once, for the trying and the reading",
			provider.Refreshed())
	}

	byPassword := map[string]any{
		"name": "By password", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": desk,
	}

	if refused := admin.api(http.MethodPost, "/mail-accounts/check", byPassword); codeOf(refused) != "mailSignInRefused" {
		t.Errorf("trying the mailbox by its password was answered %d %s; want the sign-in refused",
			refused.Status, refused.Body)
	}

	profilePath := "/mail-oauth-profiles/" + strconv.FormatUint(uint64(profile), 10)
	if refused := admin.api(http.MethodDelete, profilePath, nil); codeOf(refused) != "mailOAuthInUse" {
		t.Errorf("deleting the profile the mailbox signs in through was answered %d %s; want it refused",
			refused.Status, refused.Body)
	}
}

// The outgoing server at a provider that takes no password signs in through a
// sign-in profile over HTTP on every database: kept naming the profile and no
// password, it is tried, and the minute's sending hands an answer by mail to it
// signed in with an access token the provider gave.
func TestTheOutgoingServerSignsInThroughAProfileOverHTTP(t *testing.T) {
	t.Parallel()

	provider := oidctest.Start(t)
	smtp := smtptest.Start(t, "desk@example.com", "desk-password", smtptest.XOAuth2(provider.GaveAccess))

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)
	profile := profileSignedInAt(t, admin, provider)

	server := map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"from": "desk@example.com", "oauthProfileId": profile,
	}

	admin.must(admin.api(http.MethodPost, "/mail-server/check", server), http.StatusCreated, http.StatusOK)

	var kept struct {
		PasswordSet    bool  `json:"passwordSet"`
		OAuthProfileID *uint `json:"oauthProfileId"`
	}

	admin.must(admin.api(http.MethodPut, "/mail-server", server), http.StatusOK).Data(t, &kept)

	if kept.PasswordSet || kept.OAuthProfileID == nil || *kept.OAuthProfileID != profile {
		t.Errorf("the server was kept as %+v; want it naming profile %d with no password", kept, profile)
	}

	var carl, ticket struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl Customer", "email": "carl@example.com",
	}), http.StatusCreated, http.StatusOK).Data(t, &carl)

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer jams", "queueId": desk, "body": "It jams on every page.", "contactId": carl.ID,
	}), http.StatusCreated, http.StatusOK).Data(t, &ticket)

	admin.must(admin.api(http.MethodPost, "/tickets/"+strconv.FormatUint(uint64(ticket.ID), 10)+"/articles",
		map[string]any{"channel": "email", "body": "It is fixed.", "to": "carl@example.com"}),
		http.StatusCreated, http.StatusOK)

	if sent := smtp.WaitFor(t, 1, 90*time.Second)[0]; sent.User != "desk@example.com" ||
		!strings.Contains(string(sent.Data), "It is fixed.") {
		t.Errorf("the server took %q signed in as %q; want the answer, signed in through the profile",
			sent.Data, sent.User)
	}
}
