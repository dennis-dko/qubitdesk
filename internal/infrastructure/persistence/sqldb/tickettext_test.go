package sqldb_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// A search of what tickets say finds a word in the title, the number, and an
// article's subject, text and addresses, an asterisk in it standing for whatever
// is said there and every other sign for itself. A customer is searched only in
// what they are shown, which a colleague in copy is not. The database and the
// memory the services are tested with find the same.
func TestWhatTicketsSayIsFoundAlikeInBothStores(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

	for store, tickets := range map[string]repository.TicketRepository{
		"the database": tables.tickets, "the memory": memory.NewTicketRepository(),
	} {
		for i, article := range []model.Article{
			{
				Sender: model.SenderCustomer, Channel: model.ChannelEmail, CustomerVisible: true,
				From: "Nina Braun <nina@bakery.example>", To: "desk@example.com", Cc: "boss@bakery.example",
				Subject: "The printer on floor two", Body: "It is 100% stuck.",
			},
			{Sender: model.SenderAgent, Channel: model.ChannelNote, Body: "The supplier owes us a refund."},
		} {
			article.CreatedAt = at.Add(time.Duration(i) * time.Minute)

			if _, err := tickets.Create(ctx, &model.Ticket{
				Title: []string{"Paper jam", "Toner"}[i], QueueID: tables.desk, StateID: tables.open,
				PriorityID: tables.normal, TypeID: tables.unsorted, Channel: article.Channel,
				CreatedAt: article.CreatedAt, UpdatedAt: article.CreatedAt,
			}, &article, 0, func(id uint) string { return fmt.Sprintf("20261221%08d", id) }); err != nil {
				t.Fatalf("%s: %v", store, err)
			}
		}

		for _, tc := range []struct {
			word     string
			customer bool
			want     []string
		}{
			{"NINA@bakery", false, []string{"Paper jam"}},
			{"desk@example", false, []string{"Paper jam"}},
			{"boss@", false, []string{"Paper jam"}},
			{"boss@", true, nil},
			{"printer*two", false, []string{"Paper jam"}},
			{"printer*two", true, []string{"Paper jam"}},
			{"two*printer", false, nil},
			{"printer*stuck", false, nil},
			{"Pap*am", false, []string{"Paper jam"}},
			{"2026*1", false, []string{"Toner", "Paper jam"}},
			{"supplier*refund", false, []string{"Toner"}},
			{"supplier*refund", true, nil},
			{"100%", false, []string{"Paper jam"}},
			{"st%ck", false, nil},
			{"st_ck", false, nil},
			{"*", false, []string{"Toner", "Paper jam"}},
		} {
			found, _, err := tickets.List(ctx, repository.TicketFilter{
				QueueIDs: []uint{tables.desk}, Limit: 50,
				Text: &repository.TicketText{Words: []string{tc.word}, CustomerArticlesOnly: tc.customer},
			})
			if err != nil {
				t.Fatalf("%s: search for %q: %v", store, tc.word, err)
			}

			titles := make([]string, 0, len(found))
			for _, ticket := range found {
				titles = append(titles, ticket.Title)
			}

			if !slices.Equal(titles, tc.want) && len(titles)+len(tc.want) > 0 {
				t.Errorf("%s: %q, for a customer %t, finds %q; want %q", store, tc.word, tc.customer, titles, tc.want)
			}
		}
	}
}
