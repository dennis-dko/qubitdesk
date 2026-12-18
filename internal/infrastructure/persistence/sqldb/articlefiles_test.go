package sqldb_test

import (
	"context"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An article is written with its files in one transaction: they are kept with
// it, and where one of them cannot be written nothing of the article is - no
// text standing without its files, and no answer by mail waiting to go out
// without them.
func TestAnArticleIsWrittenWithItsFilesInOneGo(t *testing.T) {
	ctx := context.Background()
	tables := newTicketTables(t)

	at := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	ticket := tables.create(t, "Printer", at, 0)

	file := func(name, content string) *model.Attachment {
		return &model.Attachment{
			TicketID: ticket.ID, Filename: name, ContentType: "text/plain", Size: len(content), Content: []byte(content),
		}
	}

	article := func(files ...*model.Attachment) *model.Article {
		due := at

		return &model.Article{
			TicketID: ticket.ID, Sender: model.SenderAgent, Channel: model.ChannelEmail, CustomerVisible: true,
			Body: "The log is attached.", To: "carl@example.com", CreatedAt: at,
			Sending: &model.ArticleSending{NextAttemptAt: &due}, Files: files,
		}
	}

	written, err := tables.tickets.AddArticle(ctx, article(file("jam.log", "page 3"), file("note.txt", "roller")),
		0, nil, nil, false, nil)
	if err != nil {
		t.Fatalf("write an article with two files: %v", err)
	}

	kept, err := tables.tickets.Attachments(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(kept) != 2 || kept[0].ArticleID != written.ID || kept[0].Filename != "jam.log" ||
		kept[1].Filename != "note.txt" || written.Files[1].ID != kept[1].ID {
		t.Fatalf("the article keeps %+v; want its two files with it, by the ids it was handed back", kept)
	}

	if read, err := tables.tickets.Attachment(ctx, kept[1].ID); err != nil || string(read.Content) != "roller" {
		t.Errorf("the second file reads %v (%v), want what it was written with", read, err)
	}

	broken := &model.Attachment{TicketID: ticket.ID, Filename: "broken.bin", ContentType: "application/octet-stream"}

	if _, err := tables.tickets.AddArticle(ctx, article(file("fine.txt", "x"), broken), 0, nil, nil, false, nil); err == nil {
		t.Fatal("an article with a file that cannot be written was written")
	}

	articles, err := tables.tickets.Articles(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if kept, _ = tables.tickets.Attachments(ctx, ticket.ID); len(articles) != 2 || len(kept) != 2 {
		t.Errorf("after the refused article the ticket holds %d articles and %d files; want 2 and 2",
			len(articles), len(kept))
	}
}
