package service_test

import (
	"context"
	"encoding/base64"
	"strconv"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// The outgoing server signs in through a profile or with a password, never
// both: naming a profile it keeps no password - its old one is dropped - and is
// checked, and handed to whatever sends, with the access token the profile
// gets. It needs the name to sign in as; a password typed beside the profile, a
// profile not there and a retired one are refused, unless the server names the
// retired one already.
func TestTheOutgoingServerSignsInThroughAProfileOrWithAPassword(t *testing.T) {
	ctx := context.Background()
	f := newProfileMailFixture(t)

	secrets, err := security.NewSealer(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", security.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}

	var checked string

	outgoing := service.NewOutgoingMailApplicationService(newStubSettings(), secrets,
		func(_ context.Context, _ model.OutgoingMail, password string) error {
			checked = password
			return nil
		}).WithSignInProfiles(f.profiles)

	byPassword := command.OutgoingMailCommand{
		Host: "smtp.example.com", Port: 587, Security: "starttls", Username: "desk@example.com",
		Password: "smtp-password", From: "desk@example.com",
	}

	if _, err := outgoing.Save(ctx, byPassword); err != nil {
		t.Fatal(err)
	}

	through := byPassword
	through.Password, through.OAuthProfileID = "", &f.signedIn.ID

	saved, err := outgoing.Save(ctx, through)
	if err != nil || saved.Password != "" {
		t.Fatalf("saving the server through the profile answered %+v, %v; want it kept without a password", saved, err)
	}

	if err := outgoing.Check(ctx, through); err != nil || checked != "access-1" {
		t.Errorf("checking it signed in with %q, %v; want the access token", checked, err)
	}

	if sending, err := outgoing.ForSending(ctx); err != nil || sending.Password != "access-1" {
		t.Errorf("the server was handed over for sending with %q, %v; want the access token", sending.Password, err)
	}

	for name, change := range map[string]func(*command.OutgoingMailCommand){
		"a password beside the profile": func(c *command.OutgoingMailCommand) { c.Password = "smtp-password" },
		"no name to sign in as":         func(c *command.OutgoingMailCommand) { c.Username = "" },
		"a profile not there":           func(c *command.OutgoingMailCommand) { c.OAuthProfileID = ptr(uint(999)) },
		"a retired profile":             func(c *command.OutgoingMailCommand) { c.OAuthProfileID = &f.retired.ID },
	} {
		tried := through
		change(&tried)

		want := map[string]string{"a password beside the profile": "password", "no name to sign in as": "username"}[name]
		if want == "" {
			want = "oauthProfileId"
		}

		if _, err := outgoing.Save(ctx, tried); !refusesFields(err, want) {
			t.Errorf("a server with %s answered %v, want %s refused", name, err, want)
		}
	}
}

// The outgoing server keeps the profile it signs in through when the profile
// is retired, and a profile nobody has signed in through fails the sending
// before anything is tried.
func TestTheOutgoingServerKeepsItsProfileAndFailsWithoutASignIn(t *testing.T) {
	ctx := context.Background()
	f := newProfileMailFixture(t)
	settings := newStubSettings()

	outgoing := service.NewOutgoingMailApplicationService(settings, nil,
		func(context.Context, model.OutgoingMail, string) error { return nil }).WithSignInProfiles(f.profiles)

	stored := `{"Host":"smtp.example.com","Port":587,"Security":"starttls","Username":"desk@example.com",` +
		`"From":"desk@example.com","OAuthProfileID":` + strconv.FormatUint(uint64(f.retired.ID), 10) + `}`
	if err := settings.Set(ctx, model.SettingOutgoingMail, stored); err != nil {
		t.Fatal(err)
	}

	kept := command.OutgoingMailCommand{
		Host: "smtp.example.com", Port: 465, Security: "tls", Username: "desk@example.com", From: "desk@example.com",
		OAuthProfileID: &f.retired.ID,
	}

	if _, err := outgoing.Save(ctx, kept); err != nil {
		t.Errorf("a change naming the retired profile the server signs in through answered %v", err)
	}

	_, err := outgoing.ForSending(ctx)
	refusedWith(t, err, "mailOAuthNotSignedIn")
}
