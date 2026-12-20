//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
)

type notificationDefinitionResponse struct {
	ID         uint           `json:"id"`
	Name       string         `json:"name"`
	Events     []string       `json:"events"`
	Recipients []string       `json:"recipients"`
	ByMail     bool           `json:"byMail"`
	Filter     filterResponse `json:"filter"`
	Articles   struct {
		Senders         []string `json:"senders"`
		Channels        []string `json:"channels"`
		CustomerVisible *bool    `json:"customerVisible"`
	} `json:"articles"`
	Messages []struct {
		Language string `json:"language"`
		Subject  string `json:"subject"`
		Body     string `json:"body"`
	} `json:"messages"`
}

// A notification is made with what it says in two languages, read back so,
// refused a language the installation does not speak and a second notification
// of its name, changed, and deleted, over HTTP and through the database; the
// list tells a form what one can name and speak, an agent who does not set up
// the queues is refused it, and the administration log names each change.
func TestANotificationIsSetUpOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var queues struct {
		Items []struct {
			ID uint `json:"id"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/queues", nil), http.StatusOK).Data(t, &queues)

	if len(queues.Items) == 0 {
		t.Fatal("a new installation has no queue to name")
	}

	desk := queues.Items[0].ID
	sent := map[string]any{
		"name": "Opened", "events": []string{"TicketCreate"}, "recipients": []string{"AgentWritePermissions"},
		"filter": queueFilter(desk), "byMail": true,
		"articles": map[string]any{"senders": []string{"customer"}, "channels": []string{"web", "email"}, "customerVisible": true},
		"messages": []map[string]string{
			{"language": "en", "subject": "New: <QBD_TICKET_Title>", "body": "A ticket was opened."},
			{"language": "de", "subject": "Neu: <QBD_TICKET_Title>", "body": "Ein Ticket wurde eröffnet."},
		},
	}

	var made notificationDefinitionResponse

	admin.must(admin.api(http.MethodPost, "/notification-definitions", sent), http.StatusCreated).Data(t, &made)

	if !slices.Equal(made.Events, []string{"TicketCreate"}) || len(made.Filter.Groups) != 1 ||
		!slices.Equal(made.Filter.Groups[0].Conditions[0].Values, []string{strconv.FormatUint(uint64(desk), 10)}) ||
		!made.ByMail || !slices.Equal(made.Articles.Senders, []string{"customer"}) ||
		!slices.Equal(made.Articles.Channels, []string{"email", "web"}) ||
		made.Articles.CustomerVisible == nil || !*made.Articles.CustomerVisible ||
		len(made.Messages) != 2 || made.Messages[0].Language != "de" || made.Messages[0].Subject != "Neu: <QBD_TICKET_Title>" {
		t.Fatalf("the notification was made as %+v", made)
	}

	if got := admin.api(http.MethodPost, "/notification-definitions", sent); got.Status != http.StatusConflict {
		t.Errorf("a second notification named Opened was answered %d, want 409", got.Status)
	}

	french := map[string]any{
		"name": "Ouvert", "events": []string{"TicketCreate"}, "recipients": []string{"AgentOwner"},
		"messages": []map[string]string{{"language": "fr", "subject": "Nouveau", "body": "Un ticket."}},
	}
	if got := admin.api(http.MethodPost, "/notification-definitions", french); got.Status != http.StatusBadRequest {
		t.Errorf("a notification in French was answered %d, want 400", got.Status)
	}

	var list struct {
		Items      []notificationDefinitionResponse `json:"items"`
		Events     []string                         `json:"events"`
		Recipients []string                         `json:"recipients"`
		Languages  []string                         `json:"languages"`
		Senders    []string                         `json:"senders"`
		Channels   []string                         `json:"channels"`
	}

	admin.must(admin.api(http.MethodGet, "/notification-definitions", nil), http.StatusOK).Data(t, &list)

	if len(list.Items) != 1 || !slices.Contains(list.Events, "ArticleCreate") ||
		!slices.Contains(list.Recipients, "AgentWatcher") || !slices.Equal(list.Languages, []string{"en", "de"}) ||
		!slices.Contains(list.Senders, "customer") || !slices.Contains(list.Channels, "web") {
		t.Errorf("the list reads %+v; want the notification and what one can name and speak", list)
	}

	path := "/notification-definitions/" + strconv.FormatUint(uint64(made.ID), 10)

	var changed notificationDefinitionResponse

	admin.must(admin.api(http.MethodPut, path, map[string]any{"recipients": []string{"AgentOwner", "AgentWatcher"}}),
		http.StatusOK).Data(t, &changed)

	if !slices.Equal(changed.Recipients, []string{"AgentOwner", "AgentWatcher"}) || len(changed.Messages) != 2 ||
		!slices.Equal(changed.Articles.Senders, []string{"customer"}) {
		t.Errorf("the changed notification reads %+v", changed)
	}

	agent := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	agent.must(agent.api(http.MethodGet, "/notification-definitions", nil), http.StatusForbidden)

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)
	admin.must(admin.api(http.MethodGet, path, nil), http.StatusNotFound)

	var log adminChanges

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &log)

	actions := make([]string, 0, len(log.Entries))
	for _, entry := range log.Entries {
		actions = append(actions, entry.Action)
	}

	for _, want := range []string{"notification.created", "notification.updated", "notification.deleted"} {
		if !slices.Contains(actions, want) {
			t.Errorf("the administration log reads %v; want %s among it", actions, want)
		}
	}
}

// The usual notifications are set up by asking, named in the language of the
// administrator who asked and kept as any notification is, each speaking both
// languages; asking again sets up nothing, and an agent who does not set up
// the communication is refused.
func TestTheUsualNotificationsAreSetUpOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var made struct {
		Items []notificationDefinitionResponse `json:"items"`
	}

	admin.must(admin.api(http.MethodPost, "/notification-definitions/usual", nil), http.StatusCreated).Data(t, &made)

	if len(made.Items) != 12 || made.Items[0].Name != "New ticket in my queues" || len(made.Items[0].Messages) != 2 {
		t.Fatalf("setting up the usual notifications answered %+v; want twelve, the first a new ticket's in two "+
			"languages", made.Items)
	}

	admin.must(admin.api(http.MethodPost, "/notification-definitions/usual", nil), http.StatusCreated).Data(t, &made)

	if len(made.Items) != 0 {
		t.Errorf("asking again set up %d; want none", len(made.Items))
	}

	var list struct {
		Items []notificationDefinitionResponse `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/notification-definitions", nil), http.StatusOK).Data(t, &list)

	if len(list.Items) != 12 {
		t.Errorf("the installation keeps %d notifications; want the twelve", len(list.Items))
	}

	agent := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	agent.must(agent.api(http.MethodPost, "/notification-definitions/usual", nil), http.StatusForbidden)
}
