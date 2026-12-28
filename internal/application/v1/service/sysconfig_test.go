package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// An option nobody changed reads as its default; a value is checked against its
// option; a value equal to the default is the default again rather than a
// stored copy of it; and resetting puts a changed option back.
func TestTheSystemConfigurationKeepsOnlyWhatWasChanged(t *testing.T) {
	ctx := context.Background()
	settings := newStubSettings()
	config := service.NewSysConfigService(settings)

	values, err := config.List(ctx, true)
	if err != nil {
		t.Fatal(err)
	}

	if len(values) != len(model.ConfigOptions()) {
		t.Fatalf("%d options listed, want every one of the %d", len(values), len(model.ConfigOptions()))
	}

	for _, value := range values {
		if value.Modified || value.Value != value.Option.Default {
			t.Errorf("%s reads as %q, modified %t, before anybody changed it", value.Option.Name, value.Value, value.Modified)
		}
	}

	changed, err := config.Set(ctx, model.ConfigTicketHook, "Call#")
	if err != nil || !changed.Modified || changed.Value != "Call#" {
		t.Fatalf("setting the hook answered %+v, %v", changed, err)
	}

	if stored, _ := settings.Get(ctx, model.SysConfigPrefix+model.ConfigTicketHook); stored != "Call#" {
		t.Errorf("the hook was stored as %q", stored)
	}

	if _, err := config.Set(ctx, model.ConfigTicketHook, strings.Repeat("x", 21)); apperror.KindOf(err) != apperror.KindInvalid {
		t.Errorf("a hook too long was answered %v, want it refused as invalid", err)
	}

	if _, err := config.Set(ctx, "Ticket::Nothing", "x"); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("an option that does not exist was answered %v, want not found", err)
	}

	back, err := config.Set(ctx, model.ConfigTicketHook, "Ticket#")
	if err != nil || back.Modified {
		t.Fatalf("setting the hook to its default answered %+v, %v", back, err)
	}

	if _, stored, _ := settings.Lookup(ctx, model.SysConfigPrefix+model.ConfigTicketHook); stored {
		t.Error("setting the hook to its default stored a copy of the default")
	}

	if _, err := config.Set(ctx, model.ConfigTicketHookDivider, ": "); err != nil {
		t.Fatal(err)
	}

	reset, err := config.Reset(ctx, model.ConfigTicketHookDivider)
	if err != nil || reset.Modified || reset.Value != "" {
		t.Fatalf("resetting the divider answered %+v, %v", reset, err)
	}

	if _, stored, _ := settings.Lookup(ctx, model.SysConfigPrefix+model.ConfigTicketHookDivider); stored {
		t.Error("resetting the divider left it stored")
	}
}

// The code that obeys an option reads it in its own type, and is told so where it asks
// for another - or where what is stored is no value of it, rather than being handed a
// nought.
func TestAnOptionIsReadInItsOwnType(t *testing.T) {
	ctx := context.Background()
	settings := newStubSettings()
	config := service.NewSysConfigService(settings)

	reads := func(paper string, pages int) {
		t.Helper()

		if got, err := config.String(ctx, model.ConfigPDFPageSize); err != nil || got != paper {
			t.Errorf("the paper reads as %q, %v; want %q", got, err, paper)
		}

		if got, err := config.Number(ctx, model.ConfigPDFMaxPages); err != nil || got != pages {
			t.Errorf("the most pages read as %d, %v; want %d", got, err, pages)
		}
	}

	reads("A4", 100)

	for name, value := range map[string]any{
		model.ConfigPDFPageSize: "Letter", model.ConfigPDFMaxPages: float64(7), model.ConfigTimeWorkingHours: float64(3),
	} {
		if _, err := config.Set(ctx, name, value); err != nil {
			t.Fatal(err)
		}
	}

	reads("Letter", 7)

	for _, name := range []string{model.ConfigPDFPageSize, model.ConfigTimeWorkingHours} {
		if got, err := config.Number(ctx, name); err == nil {
			t.Errorf("%s is read as the number %d", name, got)
		}
	}

	for _, name := range []string{model.ConfigPDFMaxPages, model.ConfigHelpUserManual} {
		if got, err := config.String(ctx, name); err == nil {
			t.Errorf("%s is read as the text %q", name, got)
		}
	}

	if err := settings.Set(ctx, model.SysConfigPrefix+model.ConfigPDFMaxPages, "many"); err != nil {
		t.Fatal(err)
	}

	if got, err := config.Number(ctx, model.ConfigPDFMaxPages); err == nil {
		t.Errorf("many pages are read as %d", got)
	}
}

// Whoever may not change the installation's settings is listed the external
// options alone: an internal one says how the installation works, which is
// theirs to be subject to and not theirs to read.
func TestOnlyTheExternalOptionsAreListedForEverybody(t *testing.T) {
	values, err := service.NewSysConfigService(newStubSettings()).List(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}

	for _, value := range values {
		if value.Option.Access != model.ConfigExternal {
			t.Errorf("%s is %s and was listed for somebody who may not change the settings",
				value.Option.Name, value.Option.Access)
		}
	}

	if len(values) == len(model.ConfigOptions()) {
		t.Error("every option was listed, so the case has no internal option to hold back")
	}
}
