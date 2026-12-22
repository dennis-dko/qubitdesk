package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A ticket for a contact is for one of the contact's organisations: a contact
// newly chosen brings its primary along, another of its organisations can be
// chosen, and one it does not belong to is refused - whether the organisation
// or the contact is what changed. A ticket for nobody may be for any
// organisation, and a change that touches neither leaves what stands.
func TestATicketForAContactIsForOneOfItsOrganisations(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	organisation := func(name string) *model.Organisation {
		t.Helper()

		made, err := f.organisations.Save(ctx, &model.Organisation{Name: name, Valid: true})
		if err != nil {
			t.Fatal(err)
		}

		return made
	}

	acme, beta, gamma := organisation("Acme"), organisation("Beta"), organisation("Gamma")

	carl, err := f.contacts.Save(ctx, &model.Contact{
		Name: "Carl", Valid: true, OrganisationID: &acme.ID, OrganisationIDs: []uint{acme.ID, beta.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	ticket := f.open(t, f.agent, f.desk, "Printer jams")

	forCarl, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{ContactID: &carl.ID})
	if err != nil || forCarl.OrganisationID == nil || *forCarl.OrganisationID != acme.ID {
		t.Fatalf("choosing Carl answered %+v, %v; want his primary, Acme", forCarl, err)
	}

	forBeta, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{OrganisationID: &beta.ID})
	if err != nil || forBeta.OrganisationID == nil || *forBeta.OrganisationID != beta.ID {
		t.Fatalf("choosing Beta, Carl's other organisation, answered %+v, %v", forBeta, err)
	}

	_, err = f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{OrganisationID: &gamma.ID})
	refusedWith(t, err, "organisationNotTheContacts")

	other := f.open(t, f.agent, f.desk, "Badge lost")

	forGamma, err := f.tickets.UpdateTicket(ctx, f.agent, other.ID, command.UpdateTicketCommand{OrganisationID: &gamma.ID})
	if err != nil || forGamma.OrganisationID == nil || *forGamma.OrganisationID != gamma.ID {
		t.Fatalf("a ticket for nobody choosing Gamma answered %+v, %v", forGamma, err)
	}

	_, err = f.tickets.UpdateTicket(ctx, f.agent, other.ID, command.UpdateTicketCommand{ContactID: &carl.ID, OrganisationID: &gamma.ID})
	refusedWith(t, err, "organisationNotTheContacts")

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{Title: ptr("Printer jams again")}); err != nil {
		t.Errorf("a change touching neither the contact nor the organisation: %v", err)
	}
}
