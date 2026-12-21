package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// A person nobody knew who writes in is made a contact: under the name their
// message gives, divided into a first and a last name, at the organisation whose domains take their address, and the
// ticket is theirs and their organisation's. Their next message finds them
// again; without a name they are named by their address; and a program - a
// bounce, a notice - is made no contact at all.
func TestASenderNobodyKnewIsMadeAContact(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	acme, err := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Domains: []string{"acme.example"}, Valid: true})
	if err != nil {
		t.Fatalf("add Acme: %v", err)
	}

	jane := mailFrom("Jane.Doe@ACME.example", "m1@acme.example", "Printer jams")
	jane.From.Name = " Jane Doe "

	if outcome, err := f.tickets.Receive(ctx, jane, f.desk.ID, nil); err != nil || outcome != service.MailOpened {
		t.Fatalf("Jane's message answered %q, %v; want a ticket opened", outcome, err)
	}

	contact, err := f.contacts.GetByEmail(ctx, "jane.doe@acme.example")
	if err != nil {
		t.Fatalf("Jane was made no contact: %v", err)
	}

	if contact.Name != "Jane Doe" || contact.FirstName != "Jane" || contact.LastName != "Doe" ||
		contact.Email != "jane.doe@acme.example" || !contact.Valid ||
		contact.OrganisationID == nil || *contact.OrganisationID != acme.ID {
		t.Errorf("Jane was made the contact %+v; want her name in its parts, her address and Acme", contact)
	}

	ticket := onlyTicket(t, f)
	if ticket.ContactID == nil || *ticket.ContactID != contact.ID ||
		ticket.OrganisationID == nil || *ticket.OrganisationID != acme.ID {
		t.Errorf("the ticket is for contact %v of organisation %v; want Jane of Acme", ticket.ContactID, ticket.OrganisationID)
	}

	again := mailFrom("jane.doe@acme.example", "m2@acme.example", "And the scanner")
	if _, err := f.tickets.Receive(ctx, again, f.desk.ID, nil); err != nil {
		t.Fatalf("Jane's second message: %v", err)
	}

	nameless := mailFrom("ops@example.org", "m3@example.org", "Backup failed")
	nameless.From.Name = ""

	if _, err := f.tickets.Receive(ctx, nameless, f.desk.ID, nil); err != nil {
		t.Fatalf("a message without a name: %v", err)
	}

	bounce := mailFrom("mailer-daemon@example.org", "m4@example.org", "Undelivered Mail Returned to Sender")
	bounce.Automatic = true

	if _, err := f.tickets.Receive(ctx, bounce, f.desk.ID, nil); err != nil {
		t.Fatalf("a bounce: %v", err)
	}

	contacts, _, err := f.contacts.List(ctx, repository.CustomerFilter{Limit: 10})
	if err != nil {
		t.Fatalf("list the contacts: %v", err)
	}

	names := map[string]string{}
	for _, c := range contacts {
		names[c.Email] = c.Name
	}

	want := map[string]string{"jane.doe@acme.example": "Jane Doe", "ops@example.org": "ops@example.org"}
	if len(names) != len(want) || names["jane.doe@acme.example"] != "Jane Doe" || names["ops@example.org"] != "ops@example.org" {
		t.Errorf("the contacts are %v, want %v - Jane once, the nameless sender by address, the bounce none", names, want)
	}
}
