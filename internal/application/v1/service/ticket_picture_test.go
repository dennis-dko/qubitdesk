package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// pictured is a file sent as a picture of the text, which calls it by the id given.
func pictured(name, id, content string) command.AttachedFile {
	return command.AttachedFile{Name: name, Type: "application/octet-stream", ContentID: id, Content: []byte(content)}
}

const (
	pngSign = "\x89PNG\r\n\x1a\n"
	drawing = `<svg xmlns="http://www.w3.org/2000/svg"/>`
)

// A picture sent with an article stands where the text has it, whoever writes the
// article and on whatever road: kept under the type its first bytes say, and part of
// what the article says rather than one of its files, so the history names the files
// beside the text alone.
func TestAPictureStandsWhereTheTextHasIt(t *testing.T) {
	const (
		sent   = `<p>See <img src="cid:jam@page" width="400"> here.</p>`
		kept   = `<p>See <img src="cid:jam@page" alt="jam.png" width="400"> here.</p>`
		spoken = "See [jam.png] here."
	)

	ctx := context.Background()

	for name, write := range articleRequests {
		t.Run(name, func(t *testing.T) {
			f := newPortalTickets(t)

			id, err := write(f, f.forContact(t, f.carl, "Printer").ID, nil, ptr(sent),
				command.AttachedFile{Name: "jam.log", Type: "text/plain", Content: []byte("page 3")}, pictured("jam.png", "jam@page", pngSign))
			if err != nil {
				t.Fatal(err)
			}

			articles, err := f.repo.Articles(ctx, id)
			if err != nil || len(articles) == 0 {
				t.Fatalf("the ticket holds %d articles, %v", len(articles), err)
			}

			if last := articles[len(articles)-1]; last.Body != spoken || last.BodyHTML != kept {
				t.Errorf("it says %q, formatted %q; want %q and %q", last.Body, last.BodyHTML, spoken, kept)
			}

			files, err := f.repo.Attachments(ctx, id)
			if err != nil || len(files) != 2 {
				t.Fatalf("it keeps %d files, %v; want two", len(files), err)
			}

			if files[0].ContentID != "" || files[1].ContentID != "jam@page" || files[1].ContentType != "image/png" {
				t.Errorf("it keeps %+v and %+v; want the log beside the text and the picture in it, as the PNG it is",
					files[0], files[1])
			}

			if named := filesNamed(t, f.repo.History, id); !slices.Equal(named, []string{"jam.log"}) {
				t.Errorf("the history names the files %v; want the log alone", named)
			}
		})
	}
}

// A picture of a message stands where its page has it, also where something the message
// brought was too much to keep and the text says so. One the page has no place for is a
// file beside it.
func TestAMessagesPictureStandsWhereItsPageHasIt(t *testing.T) {
	const page = `<p>See <img src="cid:jam@page" alt="the jam">.</p>`

	ctx := context.Background()
	f := newTicketFixture(t)

	mail := mailFrom("carl@example.com", "m1@example.com", "Printer jams")
	mail.Body, mail.BodyHTML, mail.Cut = "See [the jam].", page, []string{"jam.iso"}
	mail.Files = []model.InboundFile{
		{Name: "tray.png", ContentType: "image/png", ContentID: "tray@page", Content: []byte(pngSign)},
		{Name: "jam.png", ContentType: "application/octet-stream", ContentID: "jam@page", Content: []byte(pngSign)},
	}

	if _, err := f.tickets.Receive(ctx, mail, f.desk.ID, nil); err != nil {
		t.Fatal(err)
	}

	ticket := onlyTicket(t, f)

	articles, err := f.repo.Articles(ctx, ticket.ID)
	if err != nil || len(articles) != 1 || !strings.HasPrefix(articles[0].BodyHTML, page) || !strings.Contains(articles[0].BodyHTML, "jam.iso") {
		t.Fatalf("the ticket says %+v, %v; want the page with its picture, and what was cut", articles, err)
	}

	files, err := f.repo.Attachments(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}

	kept := make([]string, 0, len(files))
	for _, file := range files {
		kept = append(kept, file.Filename+" "+file.ContentType+" "+file.ContentID)
	}

	if !slices.Equal(kept, []string{"tray.png image/png ", "jam.png image/png jam@page"}) {
		t.Errorf("it keeps %q; want the tray beside the text and the jam in it, as the PNG it is", kept)
	}

	if named := filesNamed(t, f.repo.History, ticket.ID); !slices.Equal(named, []string{"tray.png"}) {
		t.Errorf("the history names the files %v; want the tray alone", named)
	}
}

// filesNamed are the files a ticket's history says were attached.
func filesNamed(t *testing.T, history func(context.Context, uint) ([]model.HistoryEntry, error), ticket uint) []string {
	t.Helper()

	entries, err := history(context.Background(), ticket)
	if err != nil {
		t.Fatal(err)
	}

	var named []string

	for _, entry := range entries {
		if entry.Event == model.HistoryAttachment {
			named = append(named, entry.NewValue)
		}
	}

	return named
}

// A file stands in the text only where the text has a place for it and it is a picture
// the page shows: every other one stands beside it, as one sent under no id does. A
// picture nobody sent leaves its words, and nothing of it is kept.
func TestAFileTheTextHasNoPlaceForStandsBesideIt(t *testing.T) {
	const (
		page = `<p>See <img src="cid:jam@page" alt="the jam">.</p>`
		said = `<p>See [the jam].</p>`
	)

	ctx := context.Background()
	f := newTicketFixture(t)

	for name, tc := range map[string]struct {
		page  string
		files []command.AttachedFile
		// markup is what the text is kept as - none where it is words alone - and ids what it
		// calls each file by.
		markup string
		ids    []string
	}{
		"the text names another":                    {page, []command.AttachedFile{pictured("tray.png", "tray@page", pngSign)}, "", []string{""}},
		"the text is words":                         {said, []command.AttachedFile{pictured("jam.png", "jam@page", pngSign)}, "", []string{""}},
		"nobody sent it":                            {page, nil, "", nil},
		"it is no picture":                          {page, []command.AttachedFile{pictured("jam.png", "jam@page", "page 3 jams")}, "", []string{""}},
		"it is a drawing, which can carry a script": {page, []command.AttachedFile{pictured("jam.svg", "jam@page", drawing)}, "", []string{""}},
		"another came under its id": {page, []command.AttachedFile{pictured("jam.png", "jam@page", pngSign), pictured("again.png", "jam@page", pngSign)},
			page, []string{"jam@page", ""}},
		"its id is written as a header writes it": {page, []command.AttachedFile{pictured("jam.png", " <jam@page> ", pngSign)}, page, []string{"jam@page"}},
	} {
		t.Run(name, func(t *testing.T) {
			ticket := f.open(t, f.agent, f.desk, "Printer")

			written, err := f.tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{BodyHTML: &tc.page, Files: tc.files})
			if err != nil {
				t.Fatal(err)
			}

			if written.Body != "See [the jam]." || written.BodyHTML != tc.markup {
				t.Errorf("it says %q, formatted %q; want the picture's words, formatted %q", written.Body, written.BodyHTML, tc.markup)
			}

			files, err := f.repo.Attachments(ctx, ticket.ID)
			if err != nil {
				t.Fatal(err)
			}

			ids := make([]string, 0, len(files))
			beside := make([]string, 0, len(files))

			for _, file := range files {
				if ids = append(ids, file.ContentID); file.ContentID == "" {
					beside = append(beside, file.Filename)
				}
			}

			if !slices.Equal(ids, tc.ids) {
				t.Errorf("its files are called %q, want %q", ids, tc.ids)
			}

			if named := filesNamed(t, f.repo.History, ticket.ID); !slices.Equal(named, beside) {
				t.Errorf("the history names %v, want the files beside the text: %v", named, beside)
			}
		})
	}
}

// A forward takes the pictures of the article's text along where it quotes them, each to
// its place in the quote, and leaves behind what somebody took out of it before sending -
// or never quoted, as the text itself - while the files beside the text always go.
func TestAForwardTakesThePicturesItQuotes(t *testing.T) {
	const (
		page   = `<p>See <img src="cid:jam@page" alt="the jam">.</p>`
		quoted = `<p>Can you have a look?</p><blockquote><p>See <img src="cid:jam@page" alt="the jam">.</p></blockquote>`
	)

	ctx := context.Background()
	f := newTicketFixture(t)
	tickets := f.tickets.WithOutgoing(aServer)

	for name, tc := range map[string]struct {
		words, markup *string
		says          string
		files, ids    []string
	}{
		"quoted with its picture": {nil, ptr(quoted), quoted, []string{"jam.log", "jam.png"}, []string{"", "jam@page"}},
		"the picture taken out": {
			nil, ptr(`<blockquote><p>See it.</p></blockquote>`), `<blockquote><p>See it.</p></blockquote>`, []string{"jam.log"}, []string{""},
		},
		"nothing quoted": {ptr("Can you have a look?"), nil, "", []string{"jam.log"}, []string{""}},
	} {
		t.Run(name, func(t *testing.T) {
			ticket := f.open(t, f.agent, f.desk, "Printer")

			original, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
				BodyHTML: ptr(page), Files: []command.AttachedFile{
					{Name: "jam.log", Type: "text/plain", Content: []byte("page 3")}, pictured("jam.png", "jam@page", pngSign),
				},
			})
			if err != nil {
				t.Fatal(err)
			}

			before := len(filesNamed(t, f.repo.History, ticket.ID))

			forwarded, err := tickets.AddArticle(ctx, f.agent, ticket.ID, command.AddArticleCommand{
				Channel: ptr("email"), To: ptr("vendor@example.com"), Forwards: &original.ID, Body: tc.words, BodyHTML: tc.markup,
			})
			if err != nil {
				t.Fatal(err)
			}

			if forwarded.BodyHTML != tc.says {
				t.Errorf("the forward says %q, want %q", forwarded.BodyHTML, tc.says)
			}

			kept, err := f.repo.Attachments(ctx, ticket.ID)
			if err != nil {
				t.Fatal(err)
			}

			var files, ids []string

			for _, file := range kept {
				if file.ArticleID == forwarded.ID {
					files, ids = append(files, file.Filename), append(ids, file.ContentID)
				}
			}

			if !slices.Equal(files, tc.files) || !slices.Equal(ids, tc.ids) {
				t.Errorf("the forward keeps %v called %q, want %v called %q", files, ids, tc.files, tc.ids)
			}

			if named := filesNamed(t, f.repo.History, ticket.ID)[before:]; !slices.Equal(named, []string{"jam.log"}) {
				t.Errorf("the history names %v as sent along, want the log alone", named)
			}
		})
	}
}

// A picture is a file like any other to the bounds of what an article may bring, and
// one that is refused is said so rather than read as a text with nothing in it.
func TestAPictureIsBoundedAsAnyFileIs(t *testing.T) {
	f := newTicketFixture(t)
	ticket := f.open(t, f.agent, f.desk, "Printer")

	_, err := f.tickets.AddArticle(context.Background(), f.agent, ticket.ID, command.AddArticleCommand{
		BodyHTML: ptr(`<p><img src="cid:jam@page"></p>`), Files: []command.AttachedFile{pictured("jam.png", "jam@page", "")},
	})
	if errorCode(err) != "noFileUploaded" {
		t.Errorf("an article showing a picture with nothing in it answered %v, want the file refused", err)
	}
}
