package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// signedIn is a principal as a person signed in through a session is resolved,
// which a personal token, the automation and a test's bare principal are not.
func signedIn(principal *service.Principal) *service.Principal {
	session := *principal
	session.SignedInAt = time.Now().Add(-time.Hour)

	return &session
}

// Whoever is made a ticket's owner by hand becomes its responsible agent too,
// while it has none - given it, locking it, or opening it for them - and the
// history says so. An agent already responsible stays, a change clearing the
// responsible agent is kept to, and a personal token's change - the API - names
// nobody, nor does anything once the installation switches the rule off.
func TestTheOwnerByHandBecomesResponsibleWhereNobodyIs(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	settings := newStubSettings()
	config := service.NewSysConfigService(settings)
	f.tickets.WithConfig(config)

	admin := signedIn(f.admin)
	agent := f.agentUser.ID
	locked := true

	given, err := f.tickets.UpdateTicket(ctx, admin, f.open(t, f.admin, f.desk, "Printer").ID,
		command.UpdateTicketCommand{OwnerID: &agent})
	if err != nil || given.ResponsibleID == nil || *given.ResponsibleID != agent {
		t.Fatalf("giving a ticket to the agent left responsible %v, %v; want the agent", given.ResponsibleID, err)
	}

	history, err := f.tickets.History(ctx, f.admin, given.ID)
	if err != nil {
		t.Fatal(err)
	}

	if last := history[len(history)-1]; last.Event != model.HistoryResponsible || last.NewValue != "Agnes Agent" {
		t.Errorf("the change's history ends with %+v; want the agent made responsible", last)
	}

	taken, err := f.tickets.UpdateTicket(ctx, admin, f.open(t, f.admin, f.desk, "Scanner").ID,
		command.UpdateTicketCommand{Locked: &locked})
	if err != nil || taken.ResponsibleID == nil || *taken.ResponsibleID != f.admin.User.ID {
		t.Errorf("locking a ticket nobody owned left responsible %v, %v; want whoever locked it", taken.ResponsibleID, err)
	}

	opened, err := f.tickets.CreateTicket(ctx, admin, command.CreateTicketCommand{
		Title: ptr("Monitor"), QueueID: &f.desk.ID, Body: ptr("It flickers."), OwnerID: &agent,
	})
	if err != nil || opened.ResponsibleID == nil || *opened.ResponsibleID != agent {
		t.Errorf("opening a ticket for the agent left responsible %v, %v; want the agent", opened.ResponsibleID, err)
	}

	responsible := f.admin.User.ID
	kept, err := f.tickets.UpdateTicket(ctx, admin, f.open(t, f.admin, f.desk, "Keyboard").ID,
		command.UpdateTicketCommand{ResponsibleID: &responsible})
	if err != nil {
		t.Fatal(err)
	}

	if kept, err = f.tickets.UpdateTicket(ctx, admin, kept.ID, command.UpdateTicketCommand{OwnerID: &agent}); err != nil ||
		kept.ResponsibleID == nil || *kept.ResponsibleID != responsible {
		t.Errorf("an owner given to a ticket somebody is responsible for left %v, %v; want them kept", kept.ResponsibleID, err)
	}

	cleared, err := f.tickets.UpdateTicket(ctx, admin, kept.ID,
		command.UpdateTicketCommand{OwnerID: &responsible, ClearResponsible: true})
	if err != nil || cleared.ResponsibleID != nil {
		t.Errorf("a change clearing the responsible agent left %v, %v; want nobody", cleared.ResponsibleID, err)
	}

	byToken, err := f.tickets.UpdateTicket(ctx, f.admin, f.open(t, f.admin, f.desk, "Mouse").ID,
		command.UpdateTicketCommand{OwnerID: &agent})
	if err != nil || byToken.ResponsibleID != nil {
		t.Errorf("an owner given through the API left responsible %v, %v; want nobody", byToken.ResponsibleID, err)
	}

	if _, err := config.Set(ctx, model.ConfigTicketResponsibleAutoSet, false); err != nil {
		t.Fatal(err)
	}

	off, err := f.tickets.UpdateTicket(ctx, admin, f.open(t, f.admin, f.desk, "Headset").ID,
		command.UpdateTicketCommand{OwnerID: &agent})
	if err != nil || off.ResponsibleID != nil {
		t.Errorf("with %s off an owner given by hand left responsible %v, %v; want nobody",
			model.ConfigTicketResponsibleAutoSet, off.ResponsibleID, err)
	}
}
