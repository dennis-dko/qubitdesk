package service_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// The outgoing server is kept with its password sealed, keeps the password when
// saved or checked without one, keeps none once it signs in to nothing, and is
// checked whole: a port, a way of reaching it, an address to send from, and the
// clear only on this machine. Without a host it sends nothing and is no server
// to check.
func TestTheOutgoingServerIsKeptSealedAndCheckedWhole(t *testing.T) {
	ctx := context.Background()
	settings := newStubSettings()

	secrets, err := security.NewSealer(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", security.KeyBytes))))
	if err != nil {
		t.Fatal(err)
	}

	var checked string

	outgoing := service.NewOutgoingMailApplicationService(settings, secrets,
		func(_ context.Context, _ model.OutgoingMail, password string) error {
			checked = password
			return nil
		})

	full := command.OutgoingMailCommand{
		Host: "smtp.example.com", Port: 587, Security: "starttls", Username: "desk@example.com",
		Password: "smtp-password", From: " Desk@Example.com ",
	}

	if saved, err := outgoing.Save(ctx, full); err != nil || saved.From != "desk@example.com" {
		t.Fatalf("saving the server answered %+v, %v; want it kept, sending from the address in small letters", saved, err)
	}

	if raw, _ := settings.Get(ctx, model.SettingOutgoingMail); strings.Contains(raw, "smtp-password") {
		t.Errorf("the server is stored with its password as typed: %s", raw)
	}

	kept := full
	kept.Password = ""

	if err := outgoing.Check(ctx, kept); err != nil || checked != "smtp-password" {
		t.Errorf("checking without a password answered %v and tried %q; want the stored one tried", err, checked)
	}

	if _, err := outgoing.Save(ctx, kept); err != nil {
		t.Fatal(err)
	}

	if read, err := outgoing.OutgoingMail(ctx); err != nil || read.Password != "smtp-password" {
		t.Errorf("saved without a password the server reads %+v, %v; want its password kept", read, err)
	}

	relay := full
	relay.Username, relay.Password = "", "typed-anyway"

	if saved, err := outgoing.Save(ctx, relay); err != nil || saved.Password != "" {
		t.Errorf("a server signed in to by nobody was kept as %+v, %v; want no password", saved, err)
	}

	_, err = outgoing.Save(ctx, command.OutgoingMailCommand{Host: "smtp.example.com", Security: "ssl", From: "nobody"})
	invalidFields(t, err, "port", "security", "from")

	plain := full
	plain.Security = "none"

	_, err = outgoing.Save(ctx, plain)
	refusedWith(t, err, "mailPlainNotLocal")

	plain.Host = "127.0.0.1"
	if _, err := outgoing.Save(ctx, plain); err != nil {
		t.Errorf("a server in the clear on this machine was refused: %v", err)
	}

	if saved, err := outgoing.Save(ctx, command.OutgoingMailCommand{}); err != nil || saved.Sends() {
		t.Errorf("a server without a host was kept as %+v, %v; want one that sends nothing", saved, err)
	}

	invalidFields(t, outgoing.Check(ctx, command.OutgoingMailCommand{}), "host")
}
