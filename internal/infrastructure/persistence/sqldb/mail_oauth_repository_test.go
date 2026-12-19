package sqldb_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// A sign-in profile is kept whole over the real table: a person's change
// leaves the refresh token alone, which only a sign-in at the provider writes;
// a name is one profile's; once a key is configured both its secrets are
// sealed with every other secret; and once deleted it is not found.
func TestASignInProfileIsKeptInItsTable(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	profiles := sqldb.NewMailOAuthProfileRepository(db, sqldb.DialectSQLite)

	made, err := profiles.Save(ctx, &model.MailOAuthProfile{
		Name: "Google", AuthURL: "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token", ClientID: "client-1", ClientSecret: "plain-secret",
		Scope: "https://mail.google.com/", PKCE: true, Valid: true,
	})
	if err != nil {
		t.Fatalf("save the profile: %v", err)
	}

	if made.Authorized() || made.AuthorizedAt != nil || made.ClientSecret != "plain-secret" || !made.PKCE {
		t.Fatalf("the profile was read back as %+v", made)
	}

	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	if err := profiles.SetRefreshToken(ctx, made.ID, "plain-refresh-token", &at); err != nil {
		t.Fatalf("store the refresh token: %v", err)
	}

	made.Name, made.Valid = "Google Workspace", false
	if _, err := profiles.Update(ctx, made); err != nil {
		t.Fatalf("change the profile: %v", err)
	}

	read, err := profiles.GetByID(ctx, made.ID)
	if err != nil || read.Name != "Google Workspace" || read.Valid || read.RefreshToken != "plain-refresh-token" ||
		read.AuthorizedAt == nil || !read.AuthorizedAt.Equal(at) {
		t.Fatalf("after a person's change the profile reads %+v (%v); want the sign-in kept", read, err)
	}

	_, err = profiles.Save(ctx, &model.MailOAuthProfile{Name: "Google Workspace", AuthURL: read.AuthURL,
		TokenURL: read.TokenURL, ClientID: "client-2"})
	if detail, ok := apperror.Detail(err); !ok || detail.Code != "mailOAuthNameTaken" {
		t.Errorf("a second profile of the same name answered %v, want mailOAuthNameTaken", err)
	}

	secrets, err := security.NewSealer(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", security.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, secrets); err != nil {
		t.Fatalf("seal the stored secrets: %v", err)
	}

	sealed, err := profiles.GetByID(ctx, made.ID)
	if err != nil || !security.IsSealed(sealed.ClientSecret) || !security.IsSealed(sealed.RefreshToken) {
		t.Fatalf("after sealing the profile holds %q and %q (%v); want both sealed",
			sealed.ClientSecret, sealed.RefreshToken, err)
	}

	if opened, err := secrets.Open(sealed.RefreshToken); err != nil || opened != "plain-refresh-token" {
		t.Errorf("the sealed refresh token opens to %q (%v)", opened, err)
	}

	if err := profiles.SetRefreshToken(ctx, made.ID, "", nil); err != nil {
		t.Fatalf("take the sign-in away: %v", err)
	}

	if gone, _ := profiles.GetByID(ctx, made.ID); gone.Authorized() || gone.AuthorizedAt != nil {
		t.Errorf("the sign-in taken away leaves %+v", gone)
	}

	if err := profiles.Delete(ctx, made.ID); err != nil {
		t.Fatalf("delete the profile: %v", err)
	}

	if _, err := profiles.GetByID(ctx, made.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("a deleted profile answered %v, want it not found", err)
	}
}
