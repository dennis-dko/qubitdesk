package sqldb_test

import (
	"context"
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
		}, 0, nil, nil, false, nil)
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
