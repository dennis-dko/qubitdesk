package sqldb_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

func aSealer(t *testing.T) *security.Sealer {
	t.Helper()

	raw := make([]byte, security.KeyBytes)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("no randomness: %v", err)
	}

	sealer, err := security.NewSealer(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatalf("build a sealer: %v", err)
	}

	return sealer
}

// storedSecret reads the column rather than the value, which is the only way to
// see whether anything was actually encrypted: every read path decrypts.
func storedSecret(t *testing.T, db *sql.DB, id uint) string {
	t.Helper()

	var raw string
	if err := db.QueryRow("SELECT totp_secret FROM users WHERE id = ?", id).Scan(&raw); err != nil {
		t.Fatalf("read the column: %v", err)
	}

	return raw
}

// Turning encryption on has to reach what was already there.
//
// A second factor is enrolled once and then read for years. A key that applied
// only to what is written next would leave every enrolled account exactly as
// exposed as before, while the configuration said otherwise - so "encryption is
// on" would be true of almost nothing.
func TestSealStoredSecretsBringsWhatWasThereUnderTheKey(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	roles := sqldb.NewRoleRepository(db, sqldb.DialectSQLite)

	role, err := roles.GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatalf("read seeded role: %v", err)
	}

	// Written the way an installation without a key wrote it: in the clear.
	plain := sqldb.NewUserRepository(db, sqldb.DialectSQLite)

	saved, err := plain.Save(ctx, &model.User{
		Name: "Enrolled", Email: "enrolled@example.com", RoleID: role.ID,
		TOTPSecret: "JBSWY3DPEHPK3PXP", TOTPEnabled: true,
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	if got := storedSecret(t, db, saved.ID); got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the fixture is not what this test is about: the column holds %q", got)
	}

	sealer := aSealer(t)

	moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer)
	if err != nil {
		t.Fatalf("bring under the key: %v", err)
	}

	if moved != 1 {
		t.Errorf("moved %d values, want the one that was in the clear", moved)
	}

	stored := storedSecret(t, db, saved.ID)

	if stored == "JBSWY3DPEHPK3PXP" {
		t.Error("the second factor is still readable in the column")
	}

	if !security.IsSealed(stored) {
		t.Errorf("the column holds %q, which carries no marker", stored)
	}

	// And it still works: a repository with the key reads back what was enrolled.
	sealed := sqldb.NewUserRepository(db, sqldb.DialectSQLite).WithSecrets(sealer)

	back, err := sealed.GetByID(ctx, saved.ID)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if back.TOTPSecret != "JBSWY3DPEHPK3PXP" {
		t.Errorf("read back %q, want the enrolled secret", back.TOTPSecret)
	}
}

// The second start moves nothing.
//
// It reads the column rather than the value for exactly this reason: every read
// path decrypts, so a pass that asked the repository would be handed plaintext
// either way and would rewrite every row on every start - which is a new nonce
// for every secret, every boot, and a count that always lies.
func TestASecondPassMovesNothing(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	roles := sqldb.NewRoleRepository(db, sqldb.DialectSQLite)

	role, err := roles.GetByName(ctx, model.RoleTicketAgentBase)
	if err != nil {
		t.Fatalf("read seeded role: %v", err)
	}

	sealer := aSealer(t)

	users := sqldb.NewUserRepository(db, sqldb.DialectSQLite).WithSecrets(sealer)

	saved, err := users.Save(ctx, &model.User{
		Name: "Enrolled", Email: "enrolled@example.com", RoleID: role.ID,
		TOTPSecret: "JBSWY3DPEHPK3PXP", TOTPEnabled: true,
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	before := storedSecret(t, db, saved.ID)

	moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}

	if moved != 0 {
		t.Errorf("a value already under the key was moved %d time(s)", moved)
	}

	if after := storedSecret(t, db, saved.ID); after != before {
		t.Error("an already-encrypted secret was rewritten, so every start would " +
			"churn every row")
	}
}

// The credentials kept inside the settings are brought under the key as well: the
// directory's bind password, and the client secret of the provider people sign in
// through. Each is one field of a setting stored as JSON, and only that field is
// sealed - the rest is a setting worth being able to read when something is wrong
// with it.
func TestTheCredentialsInTheSettingsAreBroughtUnderTheKey(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	settings := sqldb.NewSettingsRepository(db, sqldb.DialectSQLite)

	for key, value := range map[string]any{
		model.SettingLDAPSettings: model.LDAPConfig{Host: "ldap.example.com", BindPassword: "the-bind-password"},
		model.SettingOpenID:       model.OpenIDConfig{Issuer: "https://id.example.com", ClientSecret: "the-client-secret"},
		model.SettingOutgoingMail: model.OutgoingMail{Host: "smtp.example.com", Port: 587,
			Security: model.MailSecurityStartTLS, Username: "desk", Password: "the-mail-password", From: "desk@example.com"},
	} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("encode %s: %v", key, err)
		}

		if err := settings.Set(ctx, key, string(raw)); err != nil {
			t.Fatalf("store %s in the clear: %v", key, err)
		}
	}

	sealer := aSealer(t)

	moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer)
	if err != nil {
		t.Fatalf("bring under the key: %v", err)
	}

	if moved != 3 {
		t.Errorf("moved %d values, want the bind password, the client secret and the mail server's password", moved)
	}

	for key, kept := range map[string]struct{ secret, rest string }{
		model.SettingLDAPSettings: {"the-bind-password", "ldap.example.com"},
		model.SettingOpenID:       {"the-client-secret", "https://id.example.com"},
		model.SettingOutgoingMail: {"the-mail-password", "smtp.example.com"},
	} {
		raw, err := settings.Get(ctx, key)
		if err != nil {
			t.Fatalf("read %s: %v", key, err)
		}

		if strings.Contains(raw, kept.secret) {
			t.Errorf("%s still holds its credential in the clear: %s", key, raw)
		}

		if !strings.Contains(raw, kept.rest) {
			t.Errorf("%s lost the rest of the setting: %s", key, raw)
		}
	}

	if again, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer); err != nil || again != 0 {
		t.Errorf("a second pass moved %d, %v - want nothing", again, err)
	}
}

// The key that signs a push to a browser is brought under the key as well. It is
// made the first time a browser subscribes, and one made before SECRET_KEY was
// configured was left in the clear for good - while .env.example says the key
// encrypts "the key that signs a push to a browser".
func TestAPushKeyFromBeforeTheKeyIsBroughtUnderIt(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	settings := sqldb.NewSettingsRepository(db, sqldb.DialectSQLite)
	if err := settings.Set(ctx, model.SettingWebPushKey, "the-private-push-key"); err != nil {
		t.Fatalf("store the push key in the clear: %v", err)
	}

	sealer := aSealer(t)

	moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer)
	if err != nil || moved != 1 {
		t.Fatalf("brought %d values under the key (%v), want the push key", moved, err)
	}

	raw, err := settings.Get(ctx, model.SettingWebPushKey)
	if err != nil || !security.IsSealed(raw) {
		t.Fatalf("the push key is stored as %q (%v), want it sealed", raw, err)
	}

	if opened, err := sealer.Open(raw); err != nil || opened != "the-private-push-key" {
		t.Errorf("the sealed push key opens to %q (%v), want the key it was", opened, err)
	}
}

// A mailbox's password written before the key was configured is brought under
// it, as every other credential is, and a second key opens it after a restore
// has sealed it again.
func TestAMailboxPasswordIsBroughtUnderTheKey(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	accounts := sqldb.NewMailAccountRepository(db, sqldb.DialectSQLite)

	var desk uint
	if err := db.QueryRow("SELECT id FROM queues WHERE name = 'Service Desk'").Scan(&desk); err != nil {
		t.Fatal(err)
	}

	made, err := accounts.Save(ctx, &model.MailAccount{
		Name: "Support", Host: "imap.example.com", Port: 993, Username: "support@example.com",
		Password: "mail-password", Security: model.MailSecurityTLS, Folder: "INBOX", QueueID: desk, Active: true,
	})
	if err != nil {
		t.Fatalf("store a mailbox with its password in the clear: %v", err)
	}

	sealer := aSealer(t)

	if moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer); err != nil || moved != 1 {
		t.Fatalf("brought %d values under the key (%v), want the mailbox's password", moved, err)
	}

	stored, err := accounts.GetByID(ctx, made.ID)
	if err != nil || !security.IsSealed(stored.Password) {
		t.Fatalf("the password is stored as %q (%v), want it sealed", stored.Password, err)
	}

	if opened, err := sealer.Open(stored.Password); err != nil || opened != "mail-password" {
		t.Errorf("the sealed password opens to %q (%v), want the password it was", opened, err)
	}

	other := aSealer(t)

	if moved, err := sqldb.RekeyStoredSecrets(ctx, db, sqldb.DialectSQLite, sealer, other); err != nil || moved < 1 {
		t.Fatalf("sealed %d values again (%v), want the mailbox's password among them", moved, err)
	}

	rekeyed, _ := accounts.GetByID(ctx, made.ID)
	if opened, err := other.Open(rekeyed.Password); err != nil || opened != "mail-password" {
		t.Errorf("under the second key the password opens to %q (%v)", opened, err)
	}
}

// An installation with no key is left exactly as it was.
func TestWithoutAKeyNothingIsTouched(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	none, err := security.NewSealer("")
	if err != nil {
		t.Fatalf("build: %v", err)
	}

	moved, err := sqldb.SealStoredSecrets(ctx, db, sqldb.DialectSQLite, none)
	if err != nil {
		t.Fatalf("pass: %v", err)
	}

	if moved != 0 {
		t.Errorf("moved %d values on an installation with no key", moved)
	}
}
