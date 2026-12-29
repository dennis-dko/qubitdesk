package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// listed is the titles a customer's listing finds, in the order it lists them.
func (f portalTickets) listed(t *testing.T, filter service.PortalTicketFilter) []string {
	t.Helper()

	tickets, total, err := f.tickets.PortalTickets(context.Background(), f.customer, filter)
	if err != nil {
		t.Fatalf("list the portal's tickets by %+v: %v", filter, err)
	}

	titles := make([]string, 0, len(tickets))
	for _, ticket := range tickets {
		titles = append(titles, ticket.Title)
	}

	if int(total) != len(titles) {
		t.Errorf("the listing by %+v counts %d tickets and lists %q", filter, total, titles)
	}

	return titles
}

// A customer who sees their organisation's tickets narrows the list to those for
// them, and has the finished ones beside the others where they ask for both.
func TestACustomerNarrowsTheListToTheirOwnAndWidensItToTheFinished(t *testing.T) {
	f := newPortalTickets(t)

	f.carl.SeesOrganisation = true
	if _, err := f.contacts.Update(context.Background(), f.carl); err != nil {
		t.Fatal(err)
	}

	f.forContact(t, f.carl, "Printer jammed")
	f.setState(t, f.forContact(t, f.carl, "Toner ordered"), "closed", nil)
	f.forContact(t, f.cleo, "Badge lost")
	f.setState(t, f.forContact(t, f.cleo, "Door repaired"), "closed", nil)

	for _, tc := range []struct {
		name     string
		finished *bool
		own      bool
		want     []string
	}{
		{"everybody's, still being worked on", ptr(false), false, []string{"Badge lost", "Printer jammed"}},
		{"his own, still being worked on", ptr(false), true, []string{"Printer jammed"}},
		{"everybody's, finished", ptr(true), false, []string{"Door repaired", "Toner ordered"}},
		{"his own, finished", ptr(true), true, []string{"Toner ordered"}},
		{"everybody's, whether finished or not", nil, false, []string{"Badge lost", "Door repaired", "Printer jammed", "Toner ordered"}},
		{"his own, whether finished or not", nil, true, []string{"Printer jammed", "Toner ordered"}},
	} {
		got := f.listed(t, service.PortalTicketFilter{Finished: tc.finished, Own: tc.own})
		slices.Sort(got)

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s are %q; want %q", tc.name, got, tc.want)
		}
	}
}

// A customer's search finds a ticket by what they are shown of it - its title,
// its number and what was written for them to see - and by nothing else: a word
// of an internal note finds nothing, because finding the ticket by it would say
// what the note says.
func TestACustomersSearchReadsOnlyWhatTheyAreShown(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)

	ticket := f.forContact(t, f.carl, "Printer jammed")
	f.forContact(t, f.carl, "Badge lost")

	if _, err := f.tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Body: ptr("Please try another cable."), CustomerVisible: true,
	}); err != nil {
		t.Fatal(err)
	}

	// The note every ticket here was opened with is on record for the agent.
	noted, _, err := f.tickets.ListTickets(ctx, f.agent, service.TicketListFilter{Text: "phone"})
	if err != nil || len(noted) != 2 {
		t.Fatalf("the agent's search for the note's word finds %q, %v; want both tickets", titlesOf(noted), err)
	}

	for words, want := range map[string][]string{
		"JAMMED":                  {"Printer jammed"},
		ticket.Number:             {"Printer jammed"},
		"Ticket#" + ticket.Number: {"Printer jammed"},
		"another cable":           {"Printer jammed"},
		"pri*jam":                 {"Printer jammed"},
		"phone":                   {},
		"printer phone":           {},
		"  ":                      {"Badge lost", "Printer jammed"},
		"printer and more":        {},
	} {
		got := f.listed(t, service.PortalTicketFilter{Text: words})
		slices.Sort(got)

		if !slices.Equal(got, want) {
			t.Errorf("a customer searching for %q finds %q; want %q", words, got, want)
		}
	}
}

// A customer's list runs in the order they ask for, by what they are shown of a
// ticket. An order by what they are not - who has the ticket, the team it stands
// in - is refused, because the order alone would tell them.
func TestACustomersListIsOrderedOnlyByWhatTheyAreShown(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)
	opened := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)

	for i, title := range []string{"First", "Second", "Third"} {
		f.tickets.WithClock(func() time.Time { return opened.Add(time.Duration(i) * time.Hour) })
		f.forContact(t, f.carl, title)
	}

	f.tickets.WithClock(func() time.Time { return opened.Add(24 * time.Hour) })

	first, _, err := f.tickets.ListTickets(ctx, f.agent, service.TicketListFilter{Text: "First"})
	if err != nil || len(first) != 1 {
		t.Fatalf("find the first ticket: %q, %v", titlesOf(first), err)
	}

	f.setState(t, first[0], "open", nil)

	for _, tc := range []struct {
		name string
		sort repository.TicketSort
		want []string
	}{
		{"changed last first", repository.TicketSort{}, []string{"First", "Third", "Second"}},
		{"opened last first", repository.TicketSort{By: repository.SortByCreated}, []string{"Third", "Second", "First"}},
		{"opened first first", repository.TicketSort{By: repository.SortByCreated, Ascending: true}, []string{"First", "Second", "Third"}},
		{"by state, the new ones first", repository.TicketSort{By: repository.SortByState, Ascending: true}, []string{"Second", "Third", "First"}},
	} {
		if got := f.listed(t, service.PortalTicketFilter{Sort: tc.sort}); !slices.Equal(got, tc.want) {
			t.Errorf("%s the list reads %q; want %q", tc.name, got, tc.want)
		}
	}

	for _, told := range []repository.TicketSortKey{
		repository.SortByOwner, repository.SortByResponsible, repository.SortByQueue, repository.SortByType,
		repository.SortByLocked, repository.SortByPending, "size",
	} {
		_, _, err := f.tickets.PortalTickets(ctx, f.customer, service.PortalTicketFilter{Sort: repository.TicketSort{By: told}})
		if detail, ok := apperror.Detail(err); !ok || !slices.Equal(detail.Fields, []string{"sort"}) {
			t.Errorf("ordering a customer's list by %q answered %v; want it refused", told, err)
		}
	}

	_, _, err = f.tickets.PortalTickets(ctx, f.customer, service.PortalTicketFilter{
		Text: strings.Repeat("word ", service.MaxSearchWords+1),
	})
	if detail, ok := apperror.Detail(err); !ok || !slices.Equal(detail.Fields, []string{"text"}) {
		t.Errorf("a search for more words than one looks for answered %v; want it refused", err)
	}
}

// A customer is shown how urgent their ticket is, in the list and on the ticket.
func TestACustomerIsShownTheirTicketsPriority(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)
	high := f.priority["high"]
	ticket := f.forContact(t, f.carl, "Printer jammed")

	high.Icon = model.Icon{Name: "square", Tone: "orange"}
	if _, err := f.priorities.Update(ctx, high); err != nil {
		t.Fatal(err)
	}

	if _, err := f.tickets.UpdateTicket(ctx, f.agent, ticket.ID, command.UpdateTicketCommand{PriorityID: &high.ID}); err != nil {
		t.Fatal(err)
	}

	tickets, _, err := f.tickets.PortalTickets(ctx, f.customer, service.PortalTicketFilter{})
	if err != nil || len(tickets) != 1 || tickets[0].Priority != high.Name || tickets[0].PriorityIcon != high.Icon {
		t.Errorf("the list reads %+v, %v; want the priority %+v with it", tickets, err, high)
	}

	shown, err := f.tickets.PortalTicketOf(ctx, f.customer, ticket.ID)
	if err != nil || shown.Priority != high.Name || shown.PriorityIcon != high.Icon {
		t.Errorf("the ticket reads %+v, %v; want the priority %+v with it", shown, err, high)
	}
}
