//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/pdftest"
)

// A ticket and one of its articles are printed over HTTP as PDF files, on every
// database: with the picture that stands in its text, in the language asked for, under
// the installation's word for a ticket and by its clock, and to nobody the ticket is not
// shown to.
func TestATicketIsPrintedOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPut, "/settings/sysconfig/Ticket::Hook", map[string]any{"value": "Call#"}), http.StatusOK)
	admin.must(admin.api(http.MethodPut, "/settings/timezone", map[string]string{"timezone": "Pacific/Kiritimati"}), http.StatusOK)

	var board, contact, note struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Board"}), http.StatusCreated).Data(t, &board)
	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl Carter", "email": "carl@example.com", "phone": "+49 40 5550-17",
	}), http.StatusCreated).Data(t, &contact)

	var jam bytes.Buffer
	if err := png.Encode(&jam, image.NewRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}

	ticket := openTicket(t, agent, desk, "The printer jams", map[string]any{
		"contactId": contact.ID, "body": nil, "bodyHtml": `<p>See <img src="cid:jam@page"></p>`,
		"attachments": []map[string]any{{"filename": "jam.png", "contentId": "jam@page", "content": jam.Bytes()}},
	})

	agent.must(agent.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"channel": "note", "body": "The fuser is worn.",
	}), http.StatusCreated).Data(t, &note)

	printed := func(c *client, path string) pdftest.File {
		t.Helper()

		answer := c.api(http.MethodGet, path, nil)
		if got := answer.Header.Get("Content-Type"); answer.Status != http.StatusOK || got != "application/pdf" {
			t.Fatalf("%s is answered %d as %q: %.200s", path, answer.Status, got, answer.Body)
		}

		return pdftest.Read(t, answer.Body)
	}

	whole := printed(agent, ticketPath(ticket.ID, "print"))
	lines := strings.Split(whole.Text(), "\n")

	// Kiritimati is fourteen hours ahead, all year round.
	made := whole.Created.In(time.FixedZone("Pacific/Kiritimati", 14*60*60)).Format("2006-01-02 15:04")

	for _, line := range []string{
		"The printer jams", "Printed by Wera on " + made, "Contact\tCarl Carter\tPhone\t+49 40 5550-17", "Article #1", "See ",
		"Article #2", "The fuser is worn.", "Call#" + ticket.Number, "Page 1 of 1",
	} {
		if !slices.Contains(lines, line) {
			t.Errorf("the print says nowhere %q: %q", line, lines)
		}
	}

	// The picture of the text, and the mark over the page.
	if len(whole.Pages) != 1 || len(whole.Pages[0].Pictures) != 2 || whole.Pages[0].Pictures[0].Wide != 30 {
		t.Errorf("the print is %d pages, the first with %+v", len(whole.Pages), whole.Pages[0].Pictures)
	}

	if german := printed(agent, ticketPath(ticket.ID, "print?lang=de")); german.Language != "de" || !strings.Contains(german.Text(), "Artikel #1") {
		t.Errorf("asked for in German the print is in %q: %q", german.Language, german.Text())
	}

	one := printed(agent, ticketPath(ticket.ID, path("articles/", note.ID, "/print?lang=de")))
	if says := one.Text(); one.Language != "de" || !strings.Contains(says, "Artikel #2") || strings.Contains(says, "Artikel #1") {
		t.Errorf("the article alone is printed in %q as %q", one.Language, says)
	}

	hidden := openTicket(t, admin, board.ID, "For the board", nil)
	customer := portalCustomer(t, a, agent, contact.ID, "carl@example.com")

	for name, each := range map[string]struct {
		who    *client
		path   string
		status int
	}{
		"a ticket out of the agent's reach": {agent, ticketPath(hidden.ID, "print"), http.StatusNotFound},
		"a ticket that is not there":        {agent, ticketPath(4711, "print"), http.StatusNotFound},
		"an article through another ticket": {admin, ticketPath(hidden.ID, path("articles/", note.ID, "/print")), http.StatusNotFound},
		"a ticket whose number is none":     {agent, "/tickets/first/print", http.StatusBadRequest},
		"an article whose number is none":   {agent, ticketPath(ticket.ID, "articles/first/print"), http.StatusBadRequest},
		"a ticket for its customer":         {customer, ticketPath(ticket.ID, "print"), http.StatusForbidden},
		"an article for its customer":       {customer, ticketPath(ticket.ID, path("articles/", note.ID, "/print")), http.StatusForbidden},
		"a ticket for nobody":               {a.newClient(), ticketPath(ticket.ID, "print"), http.StatusUnauthorized},
	} {
		answer := each.who.api(http.MethodGet, each.path, nil)
		if answer.Status != each.status || !json.Valid(answer.Body) {
			t.Errorf("%s is answered %d, want %d: %.200s", name, answer.Status, each.status, answer.Body)
		}
	}
}
