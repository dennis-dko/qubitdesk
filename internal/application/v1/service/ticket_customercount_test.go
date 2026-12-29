package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A customer's tickets are counted by where they stand - not yet worked on, being
// worked on, waiting for a moment somebody is reminded of - in the queues the caller
// reaches. One that moves on by itself and one that is finished count for nothing, an
// organisation counts what is for it whoever asked, and one there is nothing for is
// counted too.
func TestACustomersTicketsAreCountedByWhereTheyStand(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	acme, err := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	contacts := map[string]*model.Contact{}

	for _, name := range []string{"Ann", "Bob", "Cas"} {
		contact := &model.Contact{Name: name, LastName: name, Valid: true}
		if name != "Cas" {
			contact.OrganisationID, contact.OrganisationIDs = &acme.ID, []uint{acme.ID}
		}

		if contacts[name], err = f.contacts.Save(ctx, contact); err != nil {
			t.Fatal(err)
		}
	}

	for _, ticket := range []struct {
		of    string
		state string
		queue *model.Queue
	}{
		{"Ann", "new", f.desk}, {"Ann", "open", f.desk}, {"Ann", "open", f.readOnly}, {"Ann", "open", f.hidden},
		{"Ann", "pending-reminder", f.desk}, {"Ann", "pending-auto-close", f.desk}, {"Ann", "pending-auto-close", f.desk},
		{"Ann", "closed", f.desk}, {"Bob", "new", f.desk},
	} {
		opened := f.open(t, f.admin, ticket.queue, ticket.of+", "+ticket.state)
		opened.ContactID, opened.OrganisationID = &contacts[ticket.of].ID, &acme.ID
		opened.StateID = f.states[ticket.state].ID

		if _, err := f.repo.Update(ctx, opened, nil); err != nil {
			t.Fatal(err)
		}
	}

	ann, bob, cas := contacts["Ann"].ID, contacts["Bob"].ID, contacts["Cas"].ID

	for _, c := range []struct {
		name   string
		caller *service.Principal
		by     repository.TicketBreakdown
		ids    []uint
		want   []service.CustomerCount
	}{
		{"the contacts, as they were asked for", f.agent, repository.BreakdownContact, []uint{bob, ann, cas},
			[]service.CustomerCount{{ID: bob, New: 1}, {ID: ann, New: 1, Open: 2, Reminder: 1}, {ID: cas}}},
		{"in every queue", f.admin, repository.BreakdownContact, []uint{ann},
			[]service.CustomerCount{{ID: ann, New: 1, Open: 3, Reminder: 1}}},
		{"their organisation", f.agent, repository.BreakdownOrganisation, []uint{acme.ID},
			[]service.CustomerCount{{ID: acme.ID, New: 2, Open: 2, Reminder: 1}}},
		{"nobody", f.agent, repository.BreakdownContact, nil, []service.CustomerCount{}},
	} {
		got, err := f.tickets.CustomerCounts(ctx, c.caller, c.by, c.ids)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v (%v), want %+v", c.name, got, err, c.want)
		}
	}

	if _, err := f.tickets.CustomerCounts(ctx, f.agent, repository.BreakdownOwner, []uint{ann}); apperror.KindOf(err) != apperror.KindInvalid {
		t.Errorf("counting the owners' tickets as customers' answered %v, want it refused", err)
	}

	// Where no state is one of being worked on, nothing is counted as that: an empty
	// list of states would ask for every ticket instead.
	for _, state := range f.states {
		if state.Type == model.StateTypeOpen {
			if err := f.stateRepo.Delete(ctx, state.ID); err != nil {
				t.Fatal(err)
			}
		}
	}

	got, err := f.tickets.CustomerCounts(ctx, f.agent, repository.BreakdownContact, []uint{ann})
	if want := []service.CustomerCount{{ID: ann, New: 1, Reminder: 1}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("with no state of being worked on: %+v (%v), want %+v", got, err, want)
	}
}
