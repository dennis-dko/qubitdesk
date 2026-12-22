//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// offeredTemplate is a text module as the ticket it is offered for reads it.
type offeredTemplate struct {
	Name     string `json:"name"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	BodyHTML string `json:"bodyHtml"`
}

// templatesOffered is what c is offered for a ticket, by name: an installation
// ships templates of its own beside those a case makes.
func templatesOffered(t *testing.T, c *client, ticketID uint) map[string]offeredTemplate {
	t.Helper()

	var offered struct {
		Items []offeredTemplate `json:"items"`
	}

	c.must(c.api(http.MethodGet, "/tickets/"+strconv.FormatUint(uint64(ticketID), 10)+"/templates", nil),
		http.StatusOK).Data(t, &offered)

	named := map[string]offeredTemplate{}
	for _, template := range offered.Items {
		named[template.Name] = template
	}

	return named
}

// A fresh installation has the text modules a help desk ships: a salutation
// in English and one in German, offered in every queue and greeting the
// ticket's contact by their full name, and an example that is retired, its
// comment saying what it is there for.
func TestAFreshInstallationShipsItsAnswerTemplates(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var shipped struct {
		Items []struct {
			Name     string `json:"name"`
			Comment  string `json:"comment"`
			QueueID  *uint  `json:"queueId"`
			Validity string `json:"validity"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/response-templates", nil), http.StatusOK).Data(t, &shipped)

	var names []string

	for _, template := range shipped.Items {
		names = append(names, template.Name+"/"+template.Validity+"/"+template.Comment)

		if template.QueueID != nil {
			t.Errorf("the shipped template %s is offered in queue %d alone, want every queue", template.Name, *template.QueueID)
		}
	}

	if want := []string{
		"Anrede/valid/", "Example/invalid/Just for demonstration purpose.", "Salutation/valid/",
	}; !slices.Equal(names, want) {
		t.Errorf("the shipped templates are %q, want %q", names, want)
	}

	var contact, ticket struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"firstName": "Jana", "lastName": "Krüger", "email": "jana@example.com",
	}), http.StatusCreated).Data(t, &contact)
	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "contactId": contact.ID, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	offered := templatesOffered(t, admin, ticket.ID)

	for name, want := range map[string]string{
		"Salutation": "Dear Jana Krüger,\n\nthank you for your message.",
		"Anrede":     "Sehr geehrte/r Jana Krüger,\n\nvielen Dank für Ihre Nachricht.",
	} {
		if offered[name].Body != want {
			t.Errorf("%s is offered as %q, want %q", name, offered[name].Body, want)
		}
	}

	if _, retired := offered["Example"]; retired || len(offered) != 2 {
		t.Errorf("a ticket is offered %v; want the two salutations and not the retired example", offered)
	}
}

// A text module is made for a queue over HTTP and through the database,
// handed to an agent for a ticket in that queue with the ticket's placeholders
// filled, offered in every queue once its queue is cleared, and deleted; the
// administration log names each change.
func TestAnAnswerTemplateIsUsedOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	var queues struct {
		Items []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/queues", nil), http.StatusOK).Data(t, &queues)

	var queue struct{ ID uint }

	for _, found := range queues.Items {
		if found.Name == "Service Desk" {
			queue.ID = found.ID
		}
	}

	var made struct {
		ID      uint  `json:"id"`
		QueueID *uint `json:"queueId"`
	}

	admin.must(admin.api(http.MethodPost, "/response-templates", map[string]any{
		"name": "Desk thanks", "subject": "Re: <QBD_TICKET_Title>", "body": "We have <QBD_TICKET_Title> in hand.",
		"queueId": queue.ID,
	}), http.StatusCreated).Data(t, &made)

	if made.QueueID == nil || *made.QueueID != queue.ID {
		t.Fatalf("the template was made as %+v", made)
	}

	var ticket struct {
		ID uint `json:"id"`
	}

	agnes.must(agnes.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": queue.ID, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	thanks := templatesOffered(t, agnes, ticket.ID)["Desk thanks"]
	if thanks.Subject != "Re: Printer" || thanks.Body != "We have Printer in hand." {
		t.Fatalf("Agnes was offered %+v; want the desk's template, filled", thanks)
	}

	path := "/response-templates/" + strconv.FormatUint(uint64(made.ID), 10)

	admin.must(admin.api(http.MethodPut, path, map[string]any{"clearQueue": true}), http.StatusOK).Data(t, &made)

	if made.QueueID != nil {
		t.Errorf("clearing the template's queue left it in %d", *made.QueueID)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodGet, path, nil), http.StatusNotFound)

	var log adminChanges

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &log)

	seen := map[string]bool{}
	for _, entry := range log.Entries {
		seen[entry.Action] = true
	}

	for _, want := range []string{"template.created", "template.updated", "template.deleted"} {
		if !seen[want] {
			t.Errorf("the administration log has no %s", want)
		}
	}
}

// A queue a text module is offered in alone is refused its deletion, with
// how many templates name it, rather than failing on the database's key.
func TestAQueueAnAnswerTemplateNamesIsKept(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var queue struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Hardware"}), http.StatusCreated).
		Data(t, &queue)
	admin.must(admin.api(http.MethodPost, "/response-templates", map[string]any{
		"name": "Hardware thanks", "body": "Thanks.", "queueId": queue.ID,
	}), http.StatusCreated)

	if code := errorCode(t, admin.api(http.MethodDelete, "/queues/"+strconv.FormatUint(uint64(queue.ID), 10), nil)); code != "queueHasTemplates" {
		t.Errorf("deleting a queue a template names was answered %q, want queueHasTemplates", code)
	}
}

// A template keeps the comment whoever keeps the templates gives it, through
// the database - a change saying nothing of it leaves it alone - and one longer
// than a comment may be is refused by its name.
func TestAnAnswerTemplateKeepsItsCommentOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var made struct {
		ID      uint   `json:"id"`
		Comment string `json:"comment"`
	}

	admin.must(admin.api(http.MethodPost, "/response-templates", map[string]any{
		"name": "Printers", "body": "We are on it.", "comment": "Only for the ones on the third floor.",
	}), http.StatusCreated).Data(t, &made)

	path := "/response-templates/" + strconv.FormatUint(uint64(made.ID), 10)

	admin.must(admin.api(http.MethodPut, path, map[string]any{"name": "Copiers"}), http.StatusOK)
	admin.must(admin.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &made)

	if made.Comment != "Only for the ones on the third floor." {
		t.Errorf("the template's comment reads %q after a change saying nothing of it", made.Comment)
	}

	refused := admin.api(http.MethodPut, path, map[string]any{"comment": strings.Repeat("x", 2001)})
	if refused.Status != http.StatusBadRequest {
		t.Fatalf("a comment too long was answered %d: %s", refused.Status, refused.Body)
	}

	var body struct {
		Error struct {
			Param []string `json:"param"`
		} `json:"error"`
	}

	if err := json.Unmarshal(refused.Body, &body); err != nil || !slices.Equal(body.Error.Param, []string{"comment"}) {
		t.Errorf("a comment too long was refused naming %v (%v), want comment", body.Error.Param, err)
	}
}
