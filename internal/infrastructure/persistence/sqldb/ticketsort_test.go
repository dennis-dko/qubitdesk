package sqldb_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// A listing runs by whatever it is ordered by, either way: a title and a name
// case aside, the free tickets before the locked ones, a state, a type and a
// queue as the order names them. Tickets alike in it run as the list does, the
// one changed last first, and one that has none of it comes last both ways.
func TestAListingIsOrderedByEveryKey(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)

	made := func(statement string, args ...any) uint {
		t.Helper()

		var id uint

		if err := tables.db.QueryRow(statement+" RETURNING id", args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}

		return id
	}

	now := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	account := func(name string) *uint {
		id := made("INSERT INTO users (name, email, role_id, password_hash) VALUES (?, ?, 1, 'x')", name, name+"@example.com")
		return &id
	}
	contact := func(name string) *uint {
		id := made("INSERT INTO contacts (name, last_name, email, created_at) VALUES (?, ?, ?, ?)", name, name, name+"@acme.example", now)
		return &id
	}
	organisation := func(name string) *uint {
		id := made("INSERT INTO organisations (name, created_at) VALUES (?, ?)", name, now)
		return &id
	}

	anna, bernd := account("Anna"), account("bernd")
	adam, zoe := contact("adam"), contact("Zoe")
	acme, zeta := organisation("acme"), organisation("Zeta")

	printers, err := sqldb.NewQueueRepository(tables.db, sqldb.DialectSQLite).
		Save(ctx, &model.Queue{Name: "Printers", Valid: true, FollowUp: model.FollowUpReopen})
	if err != nil {
		t.Fatalf("make a queue: %v", err)
	}

	var incident, fresh uint

	for query, into := range map[string]*uint{
		"SELECT id FROM ticket_types WHERE name = 'incident'": &incident,
		"SELECT id FROM ticket_states WHERE name = 'new'":     &fresh,
	} {
		if err := tables.db.QueryRow(query).Scan(into); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}

	day := func(d, hour int) *time.Time {
		at := time.Date(2026, 11, d, hour, 0, 0, 0, time.UTC)
		return &at
	}

	for _, ticket := range []*model.Ticket{
		{
			Title: "beta", UpdatedAt: *day(20, 10), QueueID: printers.ID, StateID: tables.open, TypeID: tables.unsorted,
			ResponsibleID: anna, ContactID: zoe, PendingUntil: day(12, 0),
		},
		{
			Title: "Alpha", UpdatedAt: *day(20, 12), QueueID: tables.desk, StateID: tables.closed, TypeID: incident,
			Locked: true, OwnerID: bernd, OrganisationID: acme, ClosedAt: day(14, 0),
		},
		{
			Title: "delta", UpdatedAt: *day(20, 11), QueueID: tables.desk, StateID: tables.closed, TypeID: tables.unsorted,
			OwnerID: anna, ContactID: adam, OrganisationID: zeta, ClosedAt: day(13, 0),
		},
		{
			Title: "Gamma", UpdatedAt: *day(20, 9), QueueID: printers.ID, StateID: fresh, TypeID: incident,
			Locked: true, OwnerID: anna, ResponsibleID: bernd, OrganisationID: acme, PendingUntil: day(11, 0),
		},
	} {
		ticket.PriorityID, ticket.Channel, ticket.CreatedAt = tables.normal, model.ChannelPhone, now

		if _, err := tables.tickets.Create(ctx, ticket, &model.Article{
			Sender: model.SenderAgent, Channel: model.ChannelPhone, Body: "What was said.", CreatedAt: now,
		}, 0, func(uint) string { return ticket.Title }); err != nil {
			t.Fatalf("create %q: %v", ticket.Title, err)
		}
	}

	states := []uint{tables.closed, tables.open, fresh}

	for _, tc := range []struct {
		by                    repository.TicketSortKey
		order                 []uint
		ascending, descending []string
	}{
		{repository.SortByNumber, nil, []string{"beta", "Alpha", "delta", "Gamma"}, []string{"Gamma", "delta", "Alpha", "beta"}},
		{repository.SortByTitle, nil, []string{"Alpha", "beta", "delta", "Gamma"}, []string{"Gamma", "delta", "beta", "Alpha"}},
		{repository.SortByLocked, nil, []string{"delta", "beta", "Alpha", "Gamma"}, []string{"Alpha", "Gamma", "delta", "beta"}},
		{repository.SortByOwner, nil, []string{"delta", "Gamma", "Alpha", "beta"}, []string{"Alpha", "delta", "Gamma", "beta"}},
		{repository.SortByResponsible, nil, []string{"beta", "Gamma", "Alpha", "delta"}, []string{"Gamma", "beta", "Alpha", "delta"}},
		{repository.SortByContact, nil, []string{"delta", "beta", "Alpha", "Gamma"}, []string{"beta", "delta", "Alpha", "Gamma"}},
		{repository.SortByOrganisation, nil, []string{"Alpha", "Gamma", "delta", "beta"}, []string{"delta", "Alpha", "Gamma", "beta"}},
		{repository.SortByClosed, nil, []string{"delta", "Alpha", "beta", "Gamma"}, []string{"Alpha", "delta", "beta", "Gamma"}},
		{repository.SortByPending, nil, []string{"Gamma", "beta", "Alpha", "delta"}, []string{"beta", "Gamma", "Alpha", "delta"}},
		{repository.SortByState, states, []string{"Alpha", "delta", "beta", "Gamma"}, []string{"Gamma", "beta", "Alpha", "delta"}},
		{
			repository.SortByType, []uint{incident, tables.unsorted},
			[]string{"Alpha", "Gamma", "delta", "beta"}, []string{"delta", "beta", "Alpha", "Gamma"},
		},
		{
			repository.SortByQueue, []uint{printers.ID, tables.desk},
			[]string{"beta", "Gamma", "Alpha", "delta"}, []string{"Alpha", "delta", "beta", "Gamma"},
		},
	} {
		for ascending, want := range map[bool][]string{true: tc.ascending, false: tc.descending} {
			tickets, _, err := tables.tickets.List(ctx, repository.TicketFilter{
				QueueIDs: []uint{tables.desk, printers.ID}, Limit: 50,
				Sort: repository.TicketSort{By: tc.by, Ascending: ascending, Order: tc.order},
			})
			if err != nil {
				t.Fatalf("order by %q: %v", tc.by, err)
			}

			got := make([]string, 0, len(tickets))
			for _, ticket := range tickets {
				got = append(got, ticket.Title)
			}

			if !slices.Equal(got, want) {
				t.Errorf("ordered by %q (ascending %t) the listing is %q, want %q", tc.by, ascending, got, want)
			}
		}
	}
}
