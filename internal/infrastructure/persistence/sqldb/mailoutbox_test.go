package sqldb_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// An article written to go out by mail is put into the outbox with it, in one
// go: the minute's sending finds it once its attempt is due, and what each
// attempt came to - tried again later, refused for good, taken - is read back
// on the article. Deleting the ticket takes what waits with it.
func TestAnArticleWaitsInTheOutboxUntilItIsSent(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	outbox := sqldb.NewMailOutboxRepository(tables.db, sqldb.DialectSQLite)

	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	ticket := tables.create(t, "Printer", at, 0)

	write := func(subject string) *model.Article {
		t.Helper()

		due := at
		written, err := tables.tickets.AddArticle(ctx, &model.Article{
			TicketID: ticket.ID, Sender: model.SenderAgent, Channel: model.ChannelEmail, CustomerVisible: true,
			Subject: subject, Body: "It is fixed.", From: "desk@example.com", To: "carl@example.com",
			MessageID: "<" + subject + "@example.com>", CreatedAt: at,
			Sending: &model.ArticleSending{Bcc: "boss@example.com", NextAttemptAt: &due},
		}, nil, nil, false, nil)
		if err != nil {
			t.Fatalf("write %q: %v", subject, err)
		}

		return written
	}

	refused, taken := write("refused"), write("taken")

	due, err := outbox.Due(ctx, at, 10)
	if err != nil {
		t.Fatal(err)
	}

	if len(due) != 2 || due[0].ID != refused.ID || due[0].Sending.Bcc != "boss@example.com" || due[0].To != "carl@example.com" {
		t.Fatalf("due at their moment: %+v, want both articles, the first first, with their addresses", due)
	}

	later := at.Add(5 * time.Minute)
	if err := outbox.Retry(ctx, refused.ID, 1, later, "the server did not answer"); err != nil {
		t.Fatal(err)
	}

	if err := outbox.Sent(ctx, taken.ID, 1, at); err != nil {
		t.Fatal(err)
	}

	if due, err := outbox.Due(ctx, at, 10); err != nil || len(due) != 0 {
		t.Errorf("due before the next attempt: %+v, %v - want nothing", due, err)
	}

	if due, err := outbox.Due(ctx, later, 10); err != nil || len(due) != 1 || due[0].Sending.Attempts != 1 {
		t.Errorf("due at the next attempt: %+v, %v - want the one tried once", due, err)
	}

	if err := outbox.GiveUp(ctx, refused.ID, 2, "550 no such recipient"); err != nil {
		t.Fatal(err)
	}

	articles, err := tables.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	states := map[string]string{}

	for _, article := range articles {
		if article.Sending != nil {
			states[article.Subject] = string(article.Sending.State()) + " " + article.Sending.LastError
		}
	}

	if states["refused"] != "failed 550 no such recipient" || states["taken"] != "sent " || len(states) != 2 {
		t.Errorf("the articles read back as %v; want the refused one failed with its reason and the other sent",
			states)
	}

	if err := tables.tickets.Delete(ctx, ticket.ID); err != nil {
		t.Fatalf("delete the ticket with what waited in the outbox: %v", err)
	}

	var left int
	if err := tables.db.QueryRow("SELECT COUNT(*) FROM mail_outbox").Scan(&left); err != nil || left != 0 {
		t.Errorf("after the ticket went, %d rows are left in the outbox (%v)", left, err)
	}

	if err := outbox.Sent(ctx, refused.ID, 3, at); err == nil {
		t.Error("an attempt was recorded for an article that is gone")
	}
}

// An answer turned away for good did not reach whom it was written to, so whoever
// had read it has it to read again, and whoever wrote it to read at all. One that is
// tried again later, or goes out, stays read.
func TestAnAnswerTurnedAwayIsToBeReadAgain(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	author, colleague := twoAccounts(t, tables.db)
	outbox := sqldb.NewMailOutboxRepository(tables.db, sqldb.DialectSQLite)

	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	ticket := tables.create(t, "Printer", at.Add(-time.Hour), 0)

	written := map[string]uint{}

	for _, what := range []string{"taken", "tried again", "turned away"} {
		due := at

		article, err := tables.tickets.AddArticle(ctx, &model.Article{
			TicketID: ticket.ID, Sender: model.SenderAgent, Channel: model.ChannelEmail, CustomerVisible: true,
			Body: "It is fixed.", From: "desk@example.com", To: "carl@example.com", MessageID: "<" + what + "@example.com>",
			AuthorID: &author.ID, CreatedAt: at, Sending: &model.ArticleSending{NextAttemptAt: &due},
		}, nil, nil, false, nil)
		if err != nil {
			t.Fatalf("write the one %s: %v", what, err)
		}

		written[what] = article.ID

		if err := tables.tickets.MarkRead(ctx, colleague.ID, []uint{article.ID}, at); err != nil {
			t.Fatal(err)
		}
	}

	unread := func(user *model.User) []uint {
		t.Helper()

		ids, err := tables.tickets.UnreadArticles(ctx, model.Reader{UserID: user.ID, ReadUntil: at}, ticket.ID)
		if err != nil {
			t.Fatal(err)
		}

		return ids
	}

	if theirs, others := unread(author), unread(colleague); len(theirs) != 0 || len(others) != 0 {
		t.Fatalf("while they wait the author has %v to read and the colleague %v, want nothing", theirs, others)
	}

	if err := outbox.Sent(ctx, written["taken"], 1, at); err != nil {
		t.Fatal(err)
	}

	if err := outbox.Retry(ctx, written["tried again"], 1, at.Add(time.Minute), "421 try again later"); err != nil {
		t.Fatal(err)
	}

	if err := outbox.GiveUp(ctx, written["turned away"], 1, "550 no such recipient"); err != nil {
		t.Fatal(err)
	}

	for who, user := range map[string]*model.User{"author": author, "colleague": colleague} {
		if got := unread(user); len(got) != 1 || got[0] != written["turned away"] {
			t.Errorf("the %s has %v to read, want the one turned away, %d", who, got, written["turned away"])
		}
	}

	if err := tables.tickets.MarkRead(ctx, author.ID, []uint{written["turned away"]}, at.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	if got := unread(author); len(got) != 0 {
		t.Errorf("read, it is unread still: %v", got)
	}
}

// An agent is told of the answers that were not sent which they wrote, and of those
// in the tickets they own, the application's own included: as long as they have not
// read them, and in the queues they reach alone. Each says where it is and why it did
// not go, the latest first and no more than are asked for.
func TestWhatWasNotSentIsListedForItsAuthorAndItsTicketsOwner(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)
	reader, colleague := twoAccounts(t, tables.db)

	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	owned, others := tables.create(t, "Printer", at, 0), tables.create(t, "Badge", at, 0)
	elsewhere := tables.create(t, "Payroll", at, 0)

	var hidden uint
	if err := tables.db.QueryRow("SELECT id FROM queues WHERE name = 'Junk'").Scan(&hidden); err != nil {
		t.Fatal(err)
	}

	owned.OwnerID, others.OwnerID, elsewhere.QueueID = &reader.ID, &colleague.ID, hidden

	for _, ticket := range []*model.Ticket{owned, others, elsewhere} {
		if _, err := tables.tickets.Update(ctx, ticket, nil); err != nil {
			t.Fatal(err)
		}
	}

	soon := at.Add(time.Hour)
	turnedAway := model.ArticleSending{Attempts: 1}

	articles := map[string]uint{}

	for _, written := range []struct {
		why     string
		in      *model.Ticket
		author  *uint
		at      time.Time
		sending model.ArticleSending
	}{
		{"theirs", others, &reader.ID, at, turnedAway},
		{"a receipt", owned, nil, at, turnedAway},
		{"a colleague's", others, &colleague.ID, at, turnedAway},
		{"hidden", elsewhere, &reader.ID, at, turnedAway},
		{"waiting", others, &reader.ID, at, model.ArticleSending{Attempts: 1, NextAttemptAt: &soon}},
		{"gone", others, &reader.ID, at, model.ArticleSending{Attempts: 1, SentAt: &soon}},
		{"from before", others, &reader.ID, at.Add(-time.Second), turnedAway},
		{"opened", others, &reader.ID, at, turnedAway},
		{"in their own", owned, &colleague.ID, at, turnedAway},
	} {
		written.sending.LastError = written.why

		article, err := tables.tickets.AddArticle(ctx, &model.Article{
			TicketID: written.in.ID, Sender: model.SenderAgent, Channel: model.ChannelEmail, Body: "It is fixed.",
			AuthorID: written.author, CreatedAt: written.at, Sending: &written.sending,
		}, nil, nil, false, nil)
		if err != nil {
			t.Fatalf("write the one %s: %v", written.why, err)
		}

		articles[written.why] = article.ID
	}

	if err := tables.tickets.MarkRead(ctx, reader.ID, []uint{articles["opened"]}, at); err != nil {
		t.Fatal(err)
	}

	reading := model.Reader{UserID: reader.ID, ReadUntil: at}

	listed := func(queues []uint, limit int) []model.UnsentArticle {
		t.Helper()

		unsent, err := tables.tickets.NotSent(ctx, reading, queues, limit)
		if err != nil {
			t.Fatal(err)
		}

		return unsent
	}

	why := func(unsent []model.UnsentArticle) string {
		reasons := make([]string, 0, len(unsent))
		for _, article := range unsent {
			reasons = append(reasons, article.LastError)
		}

		return strings.Join(reasons, ", ")
	}

	unsent := listed([]uint{tables.desk}, 10)
	if got := why(unsent); got != "in their own, a receipt, theirs" {
		t.Fatalf("told of %q; want the two in the ticket they own and the one they wrote", got)
	}

	want := model.UnsentArticle{
		ID: articles["theirs"], TicketID: others.ID, TicketTitle: "Badge", LastError: "theirs", CreatedAt: at,
	}
	if got := unsent[2]; got != want {
		t.Errorf("the one they wrote is told as\n%+v, want\n%+v", got, want)
	}

	if got := why(listed([]uint{tables.desk}, 2)); got != "in their own, a receipt" {
		t.Errorf("at most two are told as %q, want the latest two", got)
	}

	if got := why(listed([]uint{tables.desk, hidden}, 10)); got != "in their own, hidden, a receipt, theirs" {
		t.Errorf("reaching the other queue as well they are told of %q", got)
	}

	if got := listed(nil, 10); len(got) != 0 {
		t.Errorf("reaching no queue they are told of %q", why(got))
	}
}

// What the application sent an address by itself is counted from the outbox:
// its own messages to that address since the moment asked - not an agent's
// answer, not another address's, not one older.
func TestTheAutomaticMailsToAnAddressAreCountedSinceAMoment(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)

	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	ticket := tables.create(t, "Printer", at, 0)

	write := func(sender model.Sender, to string, when time.Time) {
		t.Helper()

		due := when
		if _, err := tables.tickets.AddArticle(ctx, &model.Article{
			TicketID: ticket.ID, Sender: sender, Channel: model.ChannelEmail, CustomerVisible: true,
			Body: "Received.", To: to, CreatedAt: when, Sending: &model.ArticleSending{NextAttemptAt: &due},
		}, nil, nil, false, nil); err != nil {
			t.Fatal(err)
		}
	}

	write(model.SenderSystem, "carl@example.com", at)
	write(model.SenderSystem, "carl@example.com", at.Add(time.Hour))
	write(model.SenderSystem, "carl@example.com", at.Add(-25*time.Hour))
	write(model.SenderAgent, "carl@example.com", at)
	write(model.SenderSystem, "anna@example.com", at)

	if count, err := tables.tickets.AutomaticMailsTo(ctx, "carl@example.com", at.Add(-time.Hour)); err != nil || count != 2 {
		t.Errorf("Carl was sent %d automatic messages since the hour before (%v), want 2", count, err)
	}
}
