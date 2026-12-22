package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// withMailFilters attaches mail filters over the fixture's own tables to its
// ticket service, and answers them.
func withMailFilters(f ticketFixture) *service.MailFilterApplicationService {
	filters := service.NewMailFilterApplicationService(memory.NewMailFilterRepository(), service.MailFilterReferences{
		MacroReferences: service.MacroReferences{
			Catalog: f.catalog, Customers: f.customers, Queues: f.queues, Users: f.users, Roles: f.roles,
		},
		Levels: f.levels,
	})
	f.tickets.WithMailFilters(filters)

	return filters
}

// ticketsIn is every ticket in a queue.
func ticketsIn(t *testing.T, f ticketFixture, queue *model.Queue) []*model.Ticket {
	t.Helper()

	listed, _, err := f.repo.List(context.Background(), repository.TicketFilter{QueueIDs: []uint{queue.ID}, Limit: 50})
	if err != nil {
		t.Fatalf("list the tickets in %s: %v", queue.Name, err)
	}

	return listed
}

// A message a mail filter ignores is not taken in: no ticket, and its sender
// made no contact. One the filter does not take arrives as it would have.
func TestAMessageAMailFilterIgnoresIsNotTakenIn(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	filters := withMailFilters(f)

	if _, err := filters.Create(ctx, command.MailFilterCommand{
		Name: ptr("Newsletters"), Conditions: &[]command.MailConditionCommand{{Header: "List-Id", Pattern: "."}},
		Set: &command.MailFilterSetCommand{Ignore: true},
	}); err != nil {
		t.Fatalf("create the filter: %v", err)
	}

	news := mailFrom("news@shop.example", "n1@shop.example", "This week's offers")
	news.Header = map[string][]string{"List-Id": {"Offers <offers.shop.example>"}}

	outcome, err := f.tickets.Receive(ctx, news, f.desk.ID, nil)
	if err != nil || outcome != service.MailIgnored {
		t.Fatalf("the newsletter answered %q, %v; want it ignored", outcome, err)
	}

	if listed := ticketsIn(t, f, f.desk); len(listed) != 0 {
		t.Errorf("an ignored message opened %d ticket(s)", len(listed))
	}

	if _, err := f.contacts.GetByEmail(ctx, "news@shop.example"); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("the sender of an ignored message was made a contact: %v", err)
	}

	if outcome, err := f.tickets.Receive(ctx, mailFrom("carl@example.com", "m1@example.com", "Printer jams"),
		f.desk.ID, nil); err != nil || outcome != service.MailOpened {
		t.Errorf("a message no filter takes answered %q, %v; want a ticket opened", outcome, err)
	}
}

// A message opens the ticket its mail filters choose: in the queue they name,
// starting in their state and waiting as long as they say from the moment it
// arrived, with their priority, owner, organisation and service level - and
// for the contact they name, its sender made none.
func TestAMessageOpensTheTicketItsMailFiltersChoose(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	filters := withMailFilters(f)

	acme, _ := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Valid: true})
	// The filter names Ann and Acme, where she works: a ticket for a contact is
	// for one of the contact's organisations.
	ann, _ := f.contacts.Save(ctx, &model.Contact{
		Name: "Ann", Email: "ann@acme.example", Valid: true, OrganisationID: &acme.ID,
	})
	gold, _ := f.levels.Save(ctx, &model.ServiceLevel{Name: "Gold", Valid: true, FirstResponseMinutes: 60})

	if _, err := filters.Create(ctx, command.MailFilterCommand{
		Name: ptr("Billing"),
		Conditions: &[]command.MailConditionCommand{
			{Header: "From", Pattern: "billing@vendor.example", Address: true},
		},
		Set: &command.MailFilterSetCommand{
			// The administrator works in the queue the filter puts the ticket in,
			// which an owner has to: the agent only reads it.
			QueueID: &f.readOnly.ID, StateID: &f.states["pending-reminder"].ID, PendingMinutes: 60,
			PriorityID: &f.priority["high"].ID, OwnerID: &f.admin.User.ID, ContactID: &ann.ID,
			OrganisationID: &acme.ID, ServiceLevelID: &gold.ID,
		},
	}); err != nil {
		t.Fatalf("create the filter: %v", err)
	}

	before := time.Now().UTC().Add(-time.Second)

	outcome, err := f.tickets.Receive(ctx, mailFrom("billing@vendor.example", "b1@vendor.example", "Invoice 4711"),
		f.desk.ID, nil)
	if err != nil || outcome != service.MailOpened {
		t.Fatalf("the invoice answered %q, %v; want a ticket opened", outcome, err)
	}

	listed := ticketsIn(t, f, f.readOnly)
	if len(listed) != 1 || len(ticketsIn(t, f, f.desk)) != 0 {
		t.Fatalf("the invoice opened %d ticket(s) in Finance, want it there and nowhere else", len(listed))
	}

	ticket := listed[0]
	if ticket.StateID != f.states["pending-reminder"].ID || ticket.PendingUntil == nil ||
		ticket.PendingUntil.Before(before.Add(time.Hour)) || ticket.PendingUntil.After(time.Now().Add(time.Hour)) {
		t.Errorf("the ticket waits in state %d until %v; want the filter's state for an hour", ticket.StateID, ticket.PendingUntil)
	}

	if ticket.PriorityID != f.priority["high"].ID || ticket.OwnerID == nil || *ticket.OwnerID != f.admin.User.ID ||
		ticket.OrganisationID == nil || *ticket.OrganisationID != acme.ID ||
		ticket.ServiceLevelID == nil || *ticket.ServiceLevelID != gold.ID || ticket.FirstResponseDue == nil {
		t.Errorf("the ticket was opened as %+v; want the filter's priority, owner, organisation and service level", ticket)
	}

	if ticket.ContactID == nil || *ticket.ContactID != ann.ID {
		t.Errorf("the ticket is for contact %v, want Ann, whom the filter names", ticket.ContactID)
	}

	if _, err := f.contacts.GetByEmail(ctx, "billing@vendor.example"); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("the sender was made a contact beside the one the filter names: %v", err)
	}
}

// A choice no longer offered when a message arrives is left out for what any
// ticket starts with, and the message arrives all the same: a filter gone
// stale loses nothing.
func TestAMailFiltersChoiceGoneStaleIsLeftOut(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	filters := withMailFilters(f)

	ann, _ := f.contacts.Save(ctx, &model.Contact{Name: "Ann", Email: "ann@acme.example", Valid: true})

	if _, err := filters.Create(ctx, command.MailFilterCommand{
		Name: ptr("Urgent"), Conditions: &[]command.MailConditionCommand{{Header: "Subject", Pattern: "urgent"}},
		Set: &command.MailFilterSetCommand{
			QueueID: &f.readOnly.ID, PriorityID: &f.priority["high"].ID, ContactID: &ann.ID,
		},
	}); err != nil {
		t.Fatalf("create the filter: %v", err)
	}

	high := f.priority["high"]
	high.Valid = false

	if _, err := f.priorities.Update(ctx, high); err != nil {
		t.Fatalf("retire the priority: %v", err)
	}

	f.readOnly.Valid = false
	if _, err := f.queues.Update(ctx, f.readOnly); err != nil {
		t.Fatalf("retire the queue: %v", err)
	}

	ann.Valid = false
	if _, err := f.contacts.Update(ctx, ann); err != nil {
		t.Fatalf("retire the contact: %v", err)
	}

	outcome, err := f.tickets.Receive(ctx, mailFrom("carl@example.com", "u1@example.com", "URGENT: printer"),
		f.desk.ID, nil)
	if err != nil || outcome != service.MailOpened {
		t.Fatalf("the message answered %q, %v; want a ticket opened all the same", outcome, err)
	}

	ticket := onlyTicket(t, f)
	if ticket.PriorityID != f.priority["normal"].ID {
		t.Errorf("the ticket has priority %d, want normal in place of the retired one", ticket.PriorityID)
	}

	carl, err := f.contacts.GetByEmail(ctx, "carl@example.com")
	if err != nil || ticket.ContactID == nil || *ticket.ContactID != carl.ID {
		t.Errorf("the ticket is for contact %v (%v), want its sender in place of the retired one", ticket.ContactID, err)
	}
}
