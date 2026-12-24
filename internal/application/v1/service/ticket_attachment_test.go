package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A file is kept with an article of a ticket the caller works on, under a plain
// name, written into the history and read back whole - and only through its own
// ticket. An article of another ticket, a file of another ticket, a queue the
// caller only reads or does not reach, an empty file and one past the bound are
// refused.
func TestAFileIsKeptWithAnArticleAndReachedThroughItsTicket(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)

	ticket := f.open(t, f.agent, f.desk, "Printer")

	articles, err := f.tickets.Articles(ctx, f.agent, ticket.ID)
	if err != nil || len(articles) == 0 {
		t.Fatalf("the ticket's articles: %v, %v", articles, err)
	}

	first := articles[0].ID
	png := command.AttachedFile{Name: `C:\scans\jam.png`, Type: "image/png", Content: []byte("png bytes")}

	kept, err := f.tickets.AddAttachment(ctx, f.agent, ticket.ID, first, png)
	if err != nil {
		t.Fatal(err)
	}

	if kept.Filename != "jam.png" || kept.ContentType != "image/png" || kept.Size != len(png.Content) || kept.Content != nil {
		t.Errorf("the file was kept as %+v", kept)
	}

	history, err := f.tickets.History(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if last := history[len(history)-1]; last.Event != model.HistoryAttachment || last.NewValue != "jam.png" {
		t.Errorf("the history ends with %+v; want the file attached", last)
	}

	read, err := f.tickets.Attachment(ctx, f.agent, ticket.ID, kept.ID)
	if err != nil || string(read.Content) != "png bytes" {
		t.Fatalf("reading the file back answered %+v, %v", read, err)
	}

	listed, err := f.tickets.Attachments(ctx, f.agent, ticket.ID)
	if err != nil || len(listed) != 1 || listed[0].Content != nil {
		t.Errorf("the ticket's files are listed as %+v, %v; want the one, without its content", listed, err)
	}

	other := f.open(t, f.agent, f.desk, "Scanner")
	readOnly := f.open(t, f.admin, f.readOnly, "Invoice")
	hidden := f.open(t, f.admin, f.hidden, "Board minutes")

	for _, refused := range []struct {
		what string
		err  error
		code string
	}{
		{"a file read through another ticket", errOf(f.tickets.Attachment(ctx, f.agent, other.ID, kept.ID)), ""},
		{"a file kept with another ticket's article", errOf(f.tickets.AddAttachment(ctx, f.agent, other.ID, first, png)), ""},
		{"a file kept in a queue only read", errOf(f.tickets.AddAttachment(ctx, f.agent, readOnly.ID, first, png)), ""},
		{"the files of a ticket out of reach", errOf(f.tickets.Attachments(ctx, f.agent, hidden.ID)), ""},
		{"an empty file", errOf(f.tickets.AddAttachment(ctx, f.agent, ticket.ID, first,
			command.AttachedFile{Name: "empty.txt"})), "noFileUploaded"},
		{"a file past the bound", errOf(f.tickets.AddAttachment(ctx, f.agent, ticket.ID, first,
			command.AttachedFile{Name: "big.bin", Content: make([]byte, model.MaxAttachmentBytes+1)})), "attachmentTooLarge"},
	} {
		if refused.code == "" {
			if apperror.KindOf(refused.err) != apperror.KindNotFound {
				t.Errorf("%s was answered %v, want not found", refused.what, refused.err)
			}

			continue
		}

		if detail, ok := apperror.Detail(refused.err); !ok || detail.Code != refused.code {
			t.Errorf("%s was answered %v, want %s", refused.what, refused.err, refused.code)
		}
	}
}

// A ticket is opened with its files in one go: they are kept with the article it
// starts from and named in its history, and one that is refused refuses the ticket, so
// that none is left standing to be opened a second time.
func TestATicketIsOpenedWithItsFilesOrNotAtAll(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	log := command.AttachedFile{Name: `C:\logs\jam.log`, Type: "text/plain", Content: []byte("page 3")}

	opening := func(files ...command.AttachedFile) command.CreateTicketCommand {
		return command.CreateTicketCommand{
			Title: ptr("Printer jams"), QueueID: &f.desk.ID, Body: ptr("The log is attached."), Files: files,
		}
	}

	ticket, err := f.tickets.CreateTicket(ctx, f.agent, opening(log))
	if err != nil {
		t.Fatalf("open a ticket with a file: %v", err)
	}

	articles, err := f.repo.Articles(ctx, ticket.ID)
	if err != nil || len(articles) != 1 {
		t.Fatalf("the ticket starts with the articles %+v, %v; want one", articles, err)
	}

	kept, err := f.tickets.Attachments(ctx, f.agent, ticket.ID)
	if err != nil || len(kept) != 1 || kept[0].Filename != "jam.log" || kept[0].ArticleID != articles[0].ID {
		t.Errorf("the ticket keeps %+v, %v; want the log with its first article", kept, err)
	}

	history, err := f.tickets.History(ctx, f.agent, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(history) != 2 || history[0].Event != model.HistoryCreated || history[1].Event != model.HistoryAttachment ||
		history[1].NewValue != "jam.log" {
		t.Errorf("the history reads %+v; want the ticket opened and its file attached", history)
	}

	if _, err := f.tickets.CreateTicket(ctx, f.agent, opening(log, command.AttachedFile{Name: "empty.txt"})); errorCode(err) != "noFileUploaded" {
		t.Errorf("a ticket opened with an empty file answered %v, want it refused", err)
	}

	if next, err := f.repo.GetByID(ctx, ticket.ID+1); err == nil {
		t.Errorf("the refused ticket was opened all the same: %+v", next)
	}
}

// What a customer writes in the portal is written with its files the same way, the
// ticket they open and every answer. The answer hands back what was kept of them,
// wherever it landed: a finished ticket's team may open a new one for it.
func TestWhatACustomerWritesIsWrittenWithItsFiles(t *testing.T) {
	ctx := context.Background()
	f := newPortalTickets(t)

	photo := func(name string) []command.AttachedFile {
		return []command.AttachedFile{{Name: name, Type: "image/jpeg", Content: []byte("jpeg")}}
	}

	names := func(ticket uint) []string {
		t.Helper()

		files, err := f.repo.Attachments(ctx, ticket)
		if err != nil {
			t.Fatal(err)
		}

		kept := make([]string, 0, len(files))
		for _, file := range files {
			kept = append(kept, file.Filename)
		}

		return kept
	}

	opened, err := f.tickets.OpenFromPortal(ctx, f.customer, command.PortalTicketCommand{
		Title: ptr("Printer jams"), Body: ptr("See the photo."), Files: photo("display.jpg"),
	})
	if err != nil {
		t.Fatalf("open a ticket with a photo: %v", err)
	}

	answer := func(files []command.AttachedFile) (*model.Article, error) {
		return f.tickets.AnswerFromPortal(ctx, f.customer, opened.ID,
			command.PortalAnswerCommand{Body: ptr("And another."), Files: files})
	}

	handedBack := func(written *model.Article, name string) {
		t.Helper()

		if len(written.Files) != 1 || written.Files[0].ID == 0 || written.Files[0].ArticleID != written.ID ||
			written.Files[0].Filename != name {
			t.Errorf("the answer %d hands back %+v; want %s as it is kept", written.ID, written.Files, name)
		}
	}

	written, err := answer(photo("tray.jpg"))
	if err != nil {
		t.Fatalf("answer with a photo: %v", err)
	}

	handedBack(written, "tray.jpg")

	if got := names(opened.ID); !slices.Equal(got, []string{"display.jpg", "tray.jpg"}) {
		t.Errorf("the ticket keeps %v; want the photo it was opened with and the answer's", got)
	}

	if _, err := answer([]command.AttachedFile{{Name: "empty.jpg"}}); errorCode(err) != "noFileUploaded" {
		t.Errorf("an answer with an empty file answered %v, want it refused", err)
	}

	f.setState(t, opened, "closed", nil)
	f.desk.FollowUp = model.FollowUpNewTicket

	if _, err := f.queues.Update(ctx, f.desk); err != nil {
		t.Fatal(err)
	}

	landed, err := answer(photo("again.jpg"))
	if err != nil || landed.TicketID == opened.ID {
		t.Fatalf("the answer to a finished ticket landed in %+v, %v; want a new one", landed, err)
	}

	handedBack(landed, "again.jpg")

	if got := names(landed.TicketID); !slices.Equal(got, []string{"again.jpg"}) {
		t.Errorf("the ticket the answer opened keeps %v; want its photo", got)
	}
}

// errOf is the error of a call whose value the case does not need.
func errOf[T any](_ T, err error) error { return err }
