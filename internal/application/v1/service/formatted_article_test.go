package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// articleRequests are the requests that write an article, each in a ticket Carl
// follows; they answer the ticket it was written in.
var articleRequests = map[string]func(
	f portalTickets, ticket uint, words, markup *string, files ...command.AttachedFile,
) (uint, error){
	"an agent opening a ticket": func(f portalTickets, _ uint, words, markup *string, files ...command.AttachedFile) (uint, error) {
		opened, err := f.tickets.CreateTicket(context.Background(), f.agent, command.CreateTicketCommand{
			Title: ptr("Printer"), QueueID: &f.desk.ID, ContactID: &f.carl.ID,
			CustomerVisible: true, Body: words, BodyHTML: markup, Files: files,
		})
		if err != nil {
			return 0, err
		}

		return opened.ID, nil
	},
	"an agent answering": func(f portalTickets, ticket uint, words, markup *string, files ...command.AttachedFile) (uint, error) {
		_, err := f.tickets.AddArticle(context.Background(), f.agent, ticket, command.AddArticleCommand{
			CustomerVisible: true, Body: words, BodyHTML: markup, Files: files,
		})

		return ticket, err
	},
	"a customer opening a ticket": func(f portalTickets, _ uint, words, markup *string, files ...command.AttachedFile) (uint, error) {
		opened, err := f.tickets.OpenFromPortal(context.Background(), f.customer, command.PortalTicketCommand{
			Title: ptr("Printer"), Body: words, BodyHTML: markup, Files: files,
		})
		if err != nil {
			return 0, err
		}

		return opened.ID, nil
	},
	"a customer answering": func(f portalTickets, ticket uint, words, markup *string, files ...command.AttachedFile) (uint, error) {
		_, err := f.tickets.AnswerFromPortal(context.Background(), f.customer, ticket, command.PortalAnswerCommand{
			Body: words, BodyHTML: markup, Files: files,
		})

		return ticket, err
	},
}

// Whoever writes an article keeps how they formatted it, as richtext writes it
// rather than as it was sent, and whoever may read the article is shown it.
func TestEveryArticleIsKeptAsItWasFormatted(t *testing.T) {
	for name, write := range articleRequests {
		t.Run(name, func(t *testing.T) {
			f := newPortalTickets(t)

			ticket, err := write(f, f.forContact(t, f.carl, "Printer").ID, nil, ptr(`<p onclick="x()">It <b>jams</b>.</p>`))
			if err != nil {
				t.Fatal(err)
			}

			shown, err := f.tickets.PortalArticles(context.Background(), f.customer, ticket)
			if err != nil || len(shown) != 1 {
				t.Fatalf("the customer is shown %+v (%v), want the article", shown, err)
			}

			if shown[0].Body != "It jams." || shown[0].BodyHTML != `<p>It <strong>jams</strong>.</p>` {
				t.Errorf("the article says %q, formatted as %q", shown[0].Body, shown[0].BodyHTML)
			}
		})
	}
}

// What nobody could read is written in no ticket, whoever writes it: what says
// nothing, words that are not what the markup beside them says, and more than an
// article holds.
func TestWhatNobodyCouldReadInATicketIsRefused(t *testing.T) {
	f := newPortalTickets(t)
	ticket := f.forContact(t, f.carl, "Printer").ID

	for name, write := range articleRequests {
		for _, refused := range []struct {
			what          string
			words, markup *string
			field         string
		}{
			{"nothing", nil, nil, "body"},
			{"a page that says nothing", nil, ptr(`<p><br></p>`), "body"},
			{"words of another text", ptr("It works."), ptr(`<p>It <b>jams</b>.</p>`), "bodyHtml"},
			{"more than an article holds", ptr(strings.Repeat("a", model.MaxArticleLength+1)), nil, "body"},
		} {
			_, err := write(f, ticket, refused.words, refused.markup)
			if detail, ok := apperror.Detail(err); !ok || strings.Join(detail.Fields, ",") != refused.field {
				t.Errorf("%s with %s was answered %v; want %s refused", name, refused.what, err, refused.field)
			}
		}
	}
}

// A message becomes the article its sender wrote, formatted where they formatted
// it, and what had to be left out of it is noted under both.
func TestAMessageIsKeptAsItsSenderFormattedIt(t *testing.T) {
	const page = `<ul><li>It <strong>jams</strong>.</li></ul>`

	for name, tc := range map[string]struct {
		body, page    string
		cut           []string
		words, markup string
	}{
		"formatted":               {"- It jams.", page, nil, "- It jams.", page},
		"with a file left out":    {"- It jams.", page, []string{"a<b>.iso"}, "- It jams.\n\na<b>.iso: ✂", page + `<p>a&lt;b&gt;.iso: ✂</p>`},
		"words, with a file less": {"It jams.", "", []string{"big.iso", "…"}, "It jams.\n\nbig.iso, …: ✂", ""},
		"a file left out alone":   {"", "", []string{"big.iso"}, "big.iso: ✂", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newTicketFixture(t)

			mail := mailFrom("carl@example.com", "m1@example.com", "Printer")
			mail.Body, mail.BodyHTML, mail.Cut = tc.body, tc.page, tc.cut

			if _, err := f.tickets.Receive(context.Background(), mail, f.desk.ID, nil); err != nil {
				t.Fatal(err)
			}

			articles, err := f.repo.Articles(context.Background(), onlyTicket(t, f).ID)
			if err != nil || len(articles) != 1 {
				t.Fatalf("the ticket holds %+v (%v), want the message", articles, err)
			}

			if articles[0].Body != tc.words || articles[0].BodyHTML != tc.markup {
				t.Errorf("the article says %q, formatted as %q\nwant             %q, formatted as %q",
					articles[0].Body, articles[0].BodyHTML, tc.words, tc.markup)
			}
		})
	}
}
