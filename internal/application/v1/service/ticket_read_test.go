package service_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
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

// An answer the mail server turns away never reached the customer, so it is told to
// whoever can see to that: the agent who wrote it and the one whose ticket it is in,
// each until they have read it there. A colleague beside them finds it unread again in
// the ticket and is told nothing, and nobody is told of a ticket out of their reach.
func TestAnAnswerTurnedAwayIsToldToItsAuthorAndToItsTicketsOwner(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)

	bob, err := f.users.Save(ctx, &model.User{Name: "Bob", Email: "bob@example.com", RoleID: f.agent.Role.ID})
	if err != nil {
		t.Fatal(err)
	}

	colleague := &service.Principal{User: bob, Role: f.agent.Role, Roles: f.agent.Roles, Permissions: f.agent.Permissions}

	ticket := f.open(t, f.admin, f.desk, "Printer jams")
	ticket.OwnerID = &f.admin.User.ID

	placed := func(queue *model.Queue) {
		t.Helper()

		ticket.QueueID = queue.ID
		if _, err := f.repo.Update(ctx, ticket, nil); err != nil {
			t.Fatal(err)
		}
	}

	placed(f.desk)

	answer, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
		Channel: ptr("email"), Body: ptr("It is fixed."), To: ptr("carl@example.com"),
	})
	if err != nil {
		t.Fatal(err)
	}

	told := func(whom string, caller *service.Principal, want int) []model.UnsentArticle {
		t.Helper()

		unsent, err := tickets.NotSent(ctx, caller)
		if err != nil || len(unsent) != want {
			t.Errorf("%s is told of %+v (%v), want %d", whom, unsent, err, want)
		}

		return unsent
	}

	for _, reader := range []*service.Principal{f.agent, colleague, f.admin} {
		if _, err := tickets.MarkRead(ctx, reader, ticket.ID, nil); err != nil {
			t.Fatal(err)
		}
	}

	told("the author of one that waits", f.agent, 0)

	refusing := func(context.Context, model.OutgoingMail, string, string, []string, []byte) error {
		return errors.New("550 no such recipient")
	}

	report, err := service.NewMailOutboxService(f.repo, aServer, mailbox.Compose, mailbox.Recipients, refusing,
		func(error) bool { return false }).WithClock(func() time.Time { return time.Now().Add(time.Second) }).SendDue(ctx)
	if err != nil || report.Failed != 1 {
		t.Fatalf("the sending did %+v (%v), want one given up", report, err)
	}

	for whom, caller := range map[string]*service.Principal{"its author": f.agent, "the ticket's owner": f.admin} {
		if unsent := told(whom, caller, 1); len(unsent) == 1 && unsent[0] != (model.UnsentArticle{
			ID: answer.ID, TicketID: ticket.ID, TicketTitle: "Printer jams",
			LastError: "550 no such recipient", CreatedAt: answer.CreatedAt,
		}) {
			t.Errorf("%s is told %+v", whom, unsent[0])
		}
	}

	told("a colleague", colleague, 0)
	told("nobody", nil, 0)

	marks, err := tickets.Marks(ctx, colleague, ticket)
	if err != nil || marks[ticket.ID].Unread != 1 {
		t.Errorf("the ticket is marked %+v for the colleague who had read it (%v), want the answer unread again", marks, err)
	}

	placed(f.hidden)
	told("its author, of a ticket out of their reach", f.agent, 0)
	placed(f.desk)

	if _, err := tickets.MarkRead(ctx, f.agent, ticket.ID, []uint{answer.ID}); err != nil {
		t.Fatal(err)
	}

	told("its author, who has read it", f.agent, 0)
	told("the owner, who has not", f.admin, 1)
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
