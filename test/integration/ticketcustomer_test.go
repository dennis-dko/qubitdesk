//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// The tickets for a customer are counted over HTTP and on every database, by where they
// stand and in the queues the caller reaches: for several contacts at once, or for several
// organisations. Neither, both and what is no id are refused by the names they were asked by.
// The list narrowed to a customer holds the tickets that are counted, and nobody else's.
func TestACustomersTicketsAreCountedOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	send := func(to string, says map[string]any) uint {
		t.Helper()

		var made struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, to, says), http.StatusCreated).Data(t, &made)

		return made.ID
	}

	acme := send("/organisations", map[string]any{"name": "Acme"})
	ann := send("/contacts", map[string]any{"firstName": "Ann", "lastName": "Anders", "organisationId": acme})
	bob := send("/contacts", map[string]any{"firstName": "Bob", "lastName": "Bauer", "organisationId": acme})
	unreached := send("/queues", map[string]any{"name": "Safe"})
	open := catalogID(t, admin, "/ticket-states", "open")

	openTicket(t, admin, desk, "Nobody's", nil)
	openTicket(t, admin, desk, "New", map[string]any{"contactId": ann})
	openTicket(t, admin, desk, "Being worked on", map[string]any{"contactId": ann, "stateId": open})
	openTicket(t, admin, unreached, "Out of reach", map[string]any{"contactId": ann, "stateId": open})
	openTicket(t, admin, desk, "Finished", map[string]any{"contactId": ann, "stateId": catalogID(t, admin, "/ticket-states", "closed")})
	openTicket(t, admin, desk, "Bob's", map[string]any{"contactId": bob, "pendingUntil": "2999-01-01T08:00:00Z",
		"stateId": catalogID(t, admin, "/ticket-states", "pending-reminder")})

	type count struct {
		ID       uint `json:"id"`
		New      uint `json:"new"`
		Open     uint `json:"open"`
		Reminder uint `json:"reminder"`
	}

	for _, c := range []struct {
		asked string
		want  []count
	}{
		{path("contact=", bob, ",", ann, ",404"), []count{{bob, 0, 0, 1}, {ann, 1, 1, 0}, {404, 0, 0, 0}}},
		{path("organisation=", acme), []count{{acme, 1, 1, 1}}},
	} {
		var counted listOf[count]

		agent.must(agent.api(http.MethodGet, "/tickets/customers?"+c.asked, nil), http.StatusOK).Data(t, &counted)

		if !slices.Equal(counted.Items, c.want) || int(counted.TotalCount) != len(c.want) {
			t.Errorf("%s counts %+v of %d, want %+v", c.asked, counted.Items, counted.TotalCount, c.want)
		}
	}

	for asked, want := range map[string][]string{
		path("contact=", bob):                           {"Bob's"},
		path("organisation=", acme, "&unfinished=true"): {"Being worked on", "Bob's", "New"},
	} {
		var listed listOf[ticketResponse]

		agent.must(agent.api(http.MethodGet, "/tickets?sort=title&order=asc&"+asked, nil), http.StatusOK).Data(t, &listed)

		var titles []string
		for _, ticket := range listed.Items {
			titles = append(titles, ticket.Title)
		}

		if !slices.Equal(titles, want) {
			t.Errorf("the tickets of %s are %q, want %q", asked, titles, want)
		}
	}

	for _, asked := range []string{"", path("contact=", ann, "&organisation=", acme), "contact=ann", "organisation=-1"} {
		agent.must(agent.api(http.MethodGet, "/tickets/customers?"+asked, nil), http.StatusBadRequest)
	}
}
