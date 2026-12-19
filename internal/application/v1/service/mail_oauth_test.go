package service_test

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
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

// fakeMailProvider is a mail provider that hands out what a case says, and remembers
// what it was asked.
type fakeMailProvider struct {
	state, verifier, refresh string
	refused                  error

	// A renewal hands out access-1, access-2 and so on, each running out at
	// expires, keeps rotate in place of the refresh token where it is set, and
	// is remembered by the refresh token it was asked with - unless
	// renewalRefused says no.
	expires        time.Time
	rotate         string
	renewedWith    []string
	renewalRefused error
}

func (p *fakeMailProvider) AuthCodeURL(_ model.MailOAuthProfile, _, _, state, verifier string) string {
	p.state, p.verifier = state, verifier

	return "https://provider.example/authorize?state=" + state
}

func (p *fakeMailProvider) Exchange(_ context.Context, _ model.MailOAuthProfile, _, _, _, verifier string) (string, error) {
	if verifier != p.verifier {
		return "", errors.New("the verifier does not fit the challenge")
	}

	return p.refresh, p.refused
}

func (p *fakeMailProvider) Refresh(
	_ context.Context, _ model.MailOAuthProfile, _, refreshToken string,
) (string, string, time.Time, error) {
	if p.renewalRefused != nil {
		return "", "", time.Time{}, p.renewalRefused
	}

	p.renewedWith = append(p.renewedWith, refreshToken)

	keep := refreshToken
	if p.rotate != "" {
		keep = p.rotate
	}

	return "access-" + strconv.Itoa(len(p.renewedWith)), keep, p.expires, nil
}

// A sign-in at the provider is finished by the account that began it, once,
// for the profile it began it for, and within ten minutes: the refresh token it
// brings is kept sealed. A provider that refuses the code, or gives no refresh
// token, leaves the profile as it was; a retired profile begins nothing.
func TestASignInAtTheProviderIsFinishedByWhoeverBeganIt(t *testing.T) {
	ctx := context.Background()
	profiles, table, secrets := newMailOAuthFixture(t)
	provider := &fakeMailProvider{refresh: "refresh-token-1"}
	clock := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	profiles.WithClient(provider).WithClock(func() time.Time { return clock })

	made, err := profiles.Create(ctx, microsoft())
	if err != nil {
		t.Fatalf("create the profile: %v", err)
	}

	address, err := profiles.BeginSignIn(ctx, made.ID, 7, "https://desk.example/mail-oauth/done")
	if err != nil || !strings.Contains(address, provider.state) || provider.verifier == "" {
		t.Fatalf("beginning answered %q, %v; want the provider's address for a fresh state", address, err)
	}

	_, err = profiles.FinishSignIn(ctx, made.ID, 7, "a-state-nobody-gave", "code")
	refusedWith(t, err, "mailOAuthRoundUnknown")

	_, err = profiles.FinishSignIn(ctx, made.ID, 8, provider.state, "code")
	refusedWith(t, err, "mailOAuthRoundUnknown")

	if _, err := profiles.BeginSignIn(ctx, made.ID, 7, "https://desk.example/mail-oauth/done"); err != nil {
		t.Fatal(err)
	}

	finished, err := profiles.FinishSignIn(ctx, made.ID, 7, provider.state, "code")
	if err != nil || !finished.Authorized() || finished.AuthorizedAt == nil || !finished.AuthorizedAt.Equal(clock) {
		t.Fatalf("finishing answered %+v, %v; want the profile signed in now", finished, err)
	}

	stored, _ := table.GetByID(ctx, made.ID)
	if opened, err := secrets.Open(stored.RefreshToken); err != nil || stored.RefreshToken == "refresh-token-1" ||
		opened != "refresh-token-1" {
		t.Errorf("the refresh token was stored as %q (opens to %q, %v); want it sealed", stored.RefreshToken, opened, err)
	}

	_, err = profiles.FinishSignIn(ctx, made.ID, 7, provider.state, "code")
	refusedWith(t, err, "mailOAuthRoundUnknown")

	if _, err := profiles.BeginSignIn(ctx, made.ID, 7, "https://desk.example/mail-oauth/done"); err != nil {
		t.Fatal(err)
	}

	clock = clock.Add(11 * time.Minute)
	_, err = profiles.FinishSignIn(ctx, made.ID, 7, provider.state, "code")
	refusedWith(t, err, "mailOAuthRoundUnknown")

	for _, c := range []struct {
		refresh string
		refused error
		code    string
	}{
		{"", nil, "mailOAuthNoRefreshToken"},
		{"refresh-token-2", errors.New("invalid_grant"), "mailOAuthExchangeFailed"},
	} {
		provider.refresh, provider.refused = c.refresh, c.refused

		if _, err := profiles.BeginSignIn(ctx, made.ID, 7, "https://desk.example/mail-oauth/done"); err != nil {
			t.Fatal(err)
		}

		_, err = profiles.FinishSignIn(ctx, made.ID, 7, provider.state, "code")
		refusedWith(t, err, c.code)

		if kept, _ := table.GetByID(ctx, made.ID); kept.RefreshToken != stored.RefreshToken {
			t.Errorf("a finish refused with %s changed the refresh token kept", c.code)
		}
	}

	if _, err := profiles.Update(ctx, made.ID, command.MailOAuthProfileCommand{Valid: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	_, err = profiles.BeginSignIn(ctx, made.ID, 7, "https://desk.example/mail-oauth/done")
	refusedWith(t, err, "mailOAuthRetired")
}
