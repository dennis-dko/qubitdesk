//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every entry an installation is set up from keeps a comment for whoever sets
// it up - a description or a note in the API's words for some - and keeps it
// through the database the same way everywhere: over its lines, past a change
// that says nothing of it, gone with an empty one, and refused by its name
// where it is longer than a comment may be.
func TestEveryEntryKeepsItsCommentOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var macro struct {
		ID uint `json:"id"`
	}

	steps := []map[string]any{{"type": "LockSet", "parameters": map[string]string{"locked": "true"}}}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Lock", "actions": steps}), http.StatusCreated).
		Data(t, &macro)

	for _, entry := range []struct {
		list, comment string
		body          map[string]any
	}{
		{"/calendars", "description", map[string]any{"name": "Service hours",
			"hours": []map[string]any{{"weekday": 1, "from": "08:00", "to": "17:00"}}}},
		{"/contacts", "note", map[string]any{"name": "Ann Archer"}},
		{"/dynamic-fields", "comment", map[string]any{"name": "Room", "label": "Room", "object": "ticket", "type": "text"}},
		{"/exec-plans", "description", map[string]any{"name": "Mornings", "type": "TimeBased", "weekdays": []int{1},
			"times": []string{"08:00"}}},
		{"/faq/categories", "description", map[string]any{"name": "Working remotely"}},
		{"/general-catalog", "comment", map[string]any{"name": "Tablet", "class": "ITSM::ConfigItem::Computer::Type"}},
		{"/jobs", "description", map[string]any{"name": "Lock at night", "macroIds": []uint{macro.ID},
			"filter": map[string]any{"groups": []map[string]any{{"conditions": []map[string]any{
				{"field": "queue", "operator": "in", "values": []string{strconv.FormatUint(uint64(desk), 10)}}}}}}}},
		{"/macros", "description", map[string]any{"name": "Unlock", "actions": steps}},
		{"/mail-accounts", "comment", map[string]any{"name": "Support", "host": "127.0.0.1", "port": 143,
			"username": "desk@example.com", "password": "desk-password", "security": "none", "queueId": desk}},
		{"/mail-filters", "comment", map[string]any{"name": "Alerts", "set": map[string]any{"queueId": desk},
			"conditions": []map[string]any{{"header": "From", "pattern": "alerts@monitor.example"}}}},
		{"/notification-definitions", "description", map[string]any{"name": "Opened", "events": []string{"TicketCreate"},
			"recipients": []string{"AgentWritePermissions"},
			"messages":   []map[string]string{{"language": "en", "subject": "New", "body": "A new ticket."}}}},
		{"/organisations", "note", map[string]any{"name": "Acme"}},
		{"/queues", "description", map[string]any{"name": "Second level"}},
		{"/response-templates", "comment", map[string]any{"name": "Thanks", "body": "Thank you."}},
		{"/roles", "description", map[string]any{"name": "reviewer", "permissions": []string{"tickets:read"}}},
		{"/service-levels", "description", map[string]any{"name": "Gold", "solutionMinutes": 480}},
		{"/system-addresses", "comment", map[string]any{"email": "second@example.com", "queueId": desk}},
		{"/ticket-priorities", "description", map[string]any{"name": "someday", "level": 9}},
		{"/ticket-states", "description", map[string]any{"name": "with the supplier", "type": "open"}},
		{"/ticket-types", "description", map[string]any{"name": "question"}},
	} {
		const comment = "Kept for the night shift.\nAsk Wera before changing it."

		entry.body[entry.comment] = "  " + comment + "  "

		var made struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, entry.list, entry.body), http.StatusCreated).Data(t, &made)

		one := path(entry.list, "/", made.ID)
		reads := func(after, want string) {
			t.Helper()

			if got := commentOf(t, admin, entry.list, entry.comment, made.ID); got != want {
				t.Errorf("%s: after %s the %s is %q, want %q", entry.list, after, entry.comment, got, want)
			}
		}

		reads("it was made", comment)
		admin.must(admin.api(http.MethodPut, one, map[string]any{}), http.StatusOK)
		reads("a change that says nothing of it", comment)

		status, refused := refusedFields(admin.api(http.MethodPut, one,
			map[string]any{entry.comment: strings.Repeat("x", 2001)}))
		if status != http.StatusBadRequest || !slices.Equal(refused, []string{entry.comment}) {
			t.Errorf("%s: a %s too long was answered %d refusing %v, want 400 refusing it", entry.list, entry.comment,
				status, refused)
		}

		admin.must(admin.api(http.MethodPut, one, map[string]any{entry.comment: ""}), http.StatusOK)
		reads("it was emptied", "")
	}
}

// commentOf reads the comment of an entry out of the list it stands in, under
// the name the API has for it.
func commentOf(t *testing.T, c *client, list, name string, id uint) string {
	t.Helper()

	var entries struct {
		Items []map[string]any `json:"items"`
	}

	c.must(c.api(http.MethodGet, list, nil), http.StatusOK).Data(t, &entries)

	for _, entry := range entries.Items {
		if entry["id"] == float64(id) {
			comment, _ := entry[name].(string)

			return comment
		}
	}

	t.Fatalf("%s holds no entry %d", list, id)

	return ""
}
