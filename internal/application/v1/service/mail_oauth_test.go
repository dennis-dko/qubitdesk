package service_test

import (
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// newMailOAuthFixture is the profiles' service over an empty table, sealing
// with a key of its own, and the table itself.
func newMailOAuthFixture(t *testing.T) (*service.MailOAuthApplicationService, *memory.MailOAuthProfileRepository, *security.Sealer) {
	t.Helper()

	secrets, err := security.NewSealer(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", security.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}

	profiles := memory.NewMailOAuthProfileRepository()

	return service.NewMailOAuthApplicationService(profiles, secrets), profiles, secrets
}

// microsoft is a profile as Microsoft 365 is set up.
func microsoft() command.MailOAuthProfileCommand {
	return command.MailOAuthProfileCommand{
		Name:         ptr("Microsoft 365"),
		AuthURL:      ptr("https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize"),
		TokenURL:     ptr("https://login.microsoftonline.com/organizations/oauth2/v2.0/token"),
		ClientID:     ptr("client-1"),
		ClientSecret: ptr("application-secret"),
		Scope:        ptr("  https://outlook.office.com/IMAP.AccessAsUser.All   offline_access "),
	}
}

// A profile is kept with its client secret sealed - a reading of the table
// does not show it - and a change that gives no secret keeps it, while one
// that gives it empty takes it away.
func TestASignInProfilesSecretIsSealedAndKept(t *testing.T) {
	ctx := context.Background()
	profiles, table, secrets := newMailOAuthFixture(t)

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatalf("create the profile: %v", err)
	}

	if !made.PKCE || !made.Valid || made.Scope != "https://outlook.office.com/IMAP.AccessAsUser.All offline_access" ||
		made.Authorized() {
		t.Errorf("the profile was kept as %+v; want PKCE on, offered, its scope tidied and nobody signed in", made)
	}

	stored, _ := table.GetByID(ctx, made.ID)
	if stored.ClientSecret == "application-secret" || stored.ClientSecret == "" {
		t.Fatalf("the client secret was stored as %q, want it sealed", stored.ClientSecret)
	}

	if opened, err := secrets.Open(stored.ClientSecret); err != nil || opened != "application-secret" {
		t.Errorf("the sealed secret opens to %q (%v)", opened, err)
	}

	renamed, err := profiles.Update(ctx, made.ID, command.MailOAuthProfileCommand{Name: ptr("Office")})
	if err != nil || renamed.ClientSecret != stored.ClientSecret {
		t.Errorf("a change giving no secret answered %v; want the secret kept", err)
	}

	cleared, err := profiles.Update(ctx, made.ID, command.MailOAuthProfileCommand{ClientSecret: ptr("")})
	if err != nil || cleared.ClientSecret != "" {
		t.Errorf("a change giving the secret empty left %q (%v); want it taken away", cleared.ClientSecret, err)
	}
}

// A profile names a provider at https, or at http on this machine alone, and
// an application; a name is one profile's whatever its case.
func TestASignInProfileNamesAProviderItCanReach(t *testing.T) {
	ctx := context.Background()
	profiles, _, _ := newMailOAuthFixture(t)

	_, err := profiles.Create(ctx, command.MailOAuthProfileCommand{Name: ptr("Half")})
	invalidFields(t, err, "authUrl", "tokenUrl", "clientId")

	for _, address := range []string{
		"http://login.example.com/authorize", "ftp://login.example.com/", "login.example.com/authorize",
		"https://user:secret@login.example.com/authorize", "https://login.example.com/authorize#here",
	} {
		cmd := microsoft()
		cmd.AuthURL = ptr(address)

		_, err := profiles.Create(ctx, cmd)
		invalidFields(t, err, "authUrl")
	}

	local := microsoft()
	local.AuthURL, local.TokenURL = ptr("http://127.0.0.1:8080/authorize"), ptr("http://localhost:8080/token")

	if _, err := profiles.Create(ctx, local); err != nil {
		t.Fatalf("a provider on this machine over http was refused: %v", err)
	}

	again := microsoft()
	again.Name = ptr("MICROSOFT 365")

	_, err = profiles.Create(ctx, again)

	if detail := refusal(t, err, "mailOAuthNameTaken"); !slices.Equal(detail.Values, []any{"Microsoft 365"}) {
		t.Errorf("the refusal names %v, want the profile that has the name", detail.Values)
	}
}

// A sign-in made through a profile is taken away once the provider, the
// application or what it asks for changes, because the refresh token belongs
// to those - and kept when only the name, the secret or PKCE changes.
func TestASignInBelongsToTheProviderAndTheApplicationItWasMadeWith(t *testing.T) {
	ctx := context.Background()
	profiles, table, _ := newMailOAuthFixture(t)

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatalf("create the profile: %v", err)
	}

	signIn := func() {
		at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		if err := table.SetRefreshToken(ctx, made.ID, "sealed-refresh-token", &at); err != nil {
			t.Fatal(err)
		}
	}

	for _, change := range []command.MailOAuthProfileCommand{
		{Name: ptr("Office")}, {ClientSecret: ptr("rotated-secret")}, {PKCE: ptr(false)}, {Valid: ptr(false)},
	} {
		signIn()

		kept, err := profiles.Update(ctx, made.ID, change)
		if err != nil || !kept.Authorized() || kept.AuthorizedAt == nil {
			t.Errorf("a change of %+v took the sign-in away (%v)", change, err)
		}
	}

	for _, change := range []command.MailOAuthProfileCommand{
		{AuthURL: ptr("https://accounts.google.com/o/oauth2/v2/auth")},
		{TokenURL: ptr("https://oauth2.googleapis.com/token")},
		{ClientID: ptr("client-2")},
		{Scope: ptr("https://mail.google.com/")},
	} {
		signIn()

		moved, err := profiles.Update(ctx, made.ID, change)
		if err != nil || moved.Authorized() || moved.AuthorizedAt != nil {
			t.Errorf("a change of %+v kept the sign-in (%v)", change, err)
		}

		stored, _ := table.GetByID(ctx, made.ID)
		if stored.RefreshToken != "" {
			t.Errorf("after a change of %+v the table still holds a refresh token", change)
		}
	}
}
