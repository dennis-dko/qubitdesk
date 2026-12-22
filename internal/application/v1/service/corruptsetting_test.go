package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/backup"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A settings row that no longer decodes reads as nothing stored, for every
// setting kept as JSON: each one feeds the screen that would repair it, and
// failing on it would lock the administrator out of the one place the repair is
// made. Six readers said so in their comments and no test held any of them to
// it.
func TestACorruptSettingReadsAsNothingStored(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	store := newStubSettings()

	for _, key := range []string{
		model.SettingOperational, model.SettingMaintenance, model.SettingTelemetry,
		model.SettingLDAPSettings, model.SettingOpenID, model.SettingBackupPlan,
	} {
		if err := store.Set(ctx, key, `{"cut off`); err != nil {
			t.Fatalf("store %s: %v", key, err)
		}
	}

	settings := service.NewSettingsService(store, f.roleRepo, f.userRepo)

	if got, err := settings.Operational(ctx); err != nil || got != (model.Operational{}) {
		t.Errorf("the limits read %+v, %v; want none administered", got, err)
	}

	if got, err := settings.Maintenance(ctx); err != nil || got != (model.Maintenance{}) {
		t.Errorf("maintenance reads %+v, %v; want off", got, err)
	}

	if got, err := settings.Telemetry(ctx); err != nil || got != (model.Telemetry{}) {
		t.Errorf("telemetry reads %+v, %v; want none administered", got, err)
	}

	if got, err := settings.LDAP(ctx); err != nil || got != model.DefaultLDAPConfig() {
		t.Errorf("the directory reads %+v, %v; want the defaults", got, err)
	}

	if got, err := settings.OpenID(ctx); err != nil || got != (model.OpenIDConfig{}) {
		t.Errorf("the provider reads %+v, %v; want none", got, err)
	}

	plan, err := service.NewBackupService(store, nil, backup.NewDirectory(tempdir.New(t)), "", nil).Plan(ctx)
	if err != nil || plan != (model.BackupPlan{}).Normalized() {
		t.Errorf("the backup plan reads %+v, %v; want the default one", plan, err)
	}
}

// A setting decodes over its defaults, so a field it was stored without keeps
// its default: a directory configuration saved before the identifier attribute
// existed reads entryUUID for it, not an attribute with no name.
func TestASettingStoredWithoutAFieldKeepsItsDefault(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	store := newStubSettings()

	if err := store.Set(ctx, model.SettingLDAPSettings, `{"Enabled":true,"Host":"ldap.example.org"}`); err != nil {
		t.Fatalf("store the directory: %v", err)
	}

	config, err := service.NewSettingsService(store, f.roleRepo, f.userRepo).LDAP(ctx)
	if err != nil {
		t.Fatalf("read the directory: %v", err)
	}

	defaults := model.DefaultLDAPConfig()
	if config.Host != "ldap.example.org" || config.Port != defaults.Port || config.IDAttribute != defaults.IDAttribute {
		t.Errorf("the directory reads host %q, port %d, id attribute %q; want the stored host and the defaults",
			config.Host, config.Port, config.IDAttribute)
	}
}
