package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An article is unread by everybody but whoever wrote it, until each says they
// have read it: the ones a page showed, so that one arriving meanwhile stays
// unread, or all of them. An article of another ticket named with them stays as
// it was.
func TestAnArticleIsUnreadUntilItsReaderSaysSo(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	ticket := f.open(t, f.admin, f.desk, "Printer jams")
	other := f.open(t, f.admin, f.desk, "Badge lost")

	unread := func(caller *service.Principal, of *model.Ticket) []uint {
		t.Helper()

		articles, err := f.tickets.UnreadArticles(ctx, caller, of.ID)
		if err != nil {
			t.Fatal(err)
		}

		marks, err := f.tickets.Marks(ctx, caller, of)
		if err != nil || marks[of.ID].Unread != uint(len(articles)) {
			t.Errorf("%q is marked %+v (%v), want its %d unread articles", of.Title, marks[of.ID], err, len(articles))
		}

		return articles
	}

	if got := unread(f.admin, ticket); len(got) != 0 {
		t.Errorf("whoever opened the ticket has %v to read of it", got)
	}

	shown := unread(f.agent, ticket)
	if len(shown) != 1 {
		t.Fatalf("the agent has %v to read, want the article the ticket was opened with", shown)
	}

	if _, err := f.tickets.AddArticle(ctx, f.admin, ticket.ID, command.AddArticleCommand{Body: ptr("It jams still.")}); err != nil {
		t.Fatal(err)
	}

	left, err := f.tickets.MarkRead(ctx, f.agent, ticket.ID, append(shown, unread(f.agent, other)...))
	if err != nil || left != 1 {
		t.Errorf("reading what was shown leaves %d unread (%v), want the one that arrived since", left, err)
	}

	if got := unread(f.agent, other); len(got) != 1 {
		t.Errorf("reading one ticket left %v of another to read, want its one article", got)
	}

	left, err = f.tickets.MarkRead(ctx, f.agent, ticket.ID, nil)
	if err != nil || left != 0 || len(unread(f.agent, ticket)) != 0 {
		t.Errorf("reading the whole ticket leaves %d unread (%v)", left, err)
	}
}

// A listing finds the tickets with something unread for whoever asks, and marks
// each with how much that is and whether they watch it. Where nobody is signed
// in nothing is unread to anybody.
func TestAListingFindsWhatItsReaderHasYetToRead(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	theirs := f.open(t, f.agent, f.desk, "Opened by the agent")
	others := f.open(t, f.admin, f.desk, "Opened by the administrator")

	if err := f.tickets.SetWatching(ctx, f.agent, theirs.ID, true); err != nil {
		t.Fatal(err)
	}

	listed := func(caller *service.Principal) []uint {
		t.Helper()

		tickets, _, err := f.tickets.ListTickets(ctx, caller, service.TicketListFilter{Unread: true})
		if err != nil {
			t.Fatal(err)
		}

		ids := make([]uint, 0, len(tickets))
		for _, ticket := range tickets {
			ids = append(ids, ticket.ID)
		}

		return ids
	}

	if got := listed(f.agent); !slices.Equal(got, []uint{others.ID}) {
		t.Errorf("the agent has something to read in the tickets %v, want the administrator's %d", got, others.ID)
	}

	nobody := &service.Principal{Role: f.admin.Role, Permissions: model.AdminPermissions()}
	if got := listed(nobody); len(got) != 0 {
		t.Errorf("nobody signed in has something to read in the tickets %v", got)
	}

	marks, err := f.tickets.Marks(ctx, f.agent, theirs, others)
	if err != nil {
		t.Fatal(err)
	}

	if want := (service.TicketMarks{Watching: true}); marks[theirs.ID] != want {
		t.Errorf("the ticket the agent opened and watches is marked %+v", marks[theirs.ID])
	}

	if want := (service.TicketMarks{Unread: 1}); marks[others.ID] != want {
		t.Errorf("the ticket the administrator opened is marked %+v", marks[others.ID])
	}
}
