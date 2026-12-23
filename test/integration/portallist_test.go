//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
)

// The list of a customer's tickets is narrowed, searched and ordered on every
// database as they ask for it: to their own among their organisation's, to the
// finished ones or to both, to what the words find in what they are shown - and
// never in an internal note - and by what they are shown of each, its priority
// among it. What it cannot answer is refused by the name of the parameter.
func TestACustomersListIsNarrowedSearchedAndOrderedOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	var acme, carl, cleo struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/organisations", map[string]any{"name": "Acme"}),
		http.StatusCreated, http.StatusOK).Data(t, &acme)
	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "email": "carl@example.com", "organisationId": acme.ID, "seesOrganisation": true,
	}), http.StatusCreated, http.StatusOK).Data(t, &carl)
	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Cleo", "email": "cleo@example.com", "organisationId": acme.ID,
	}), http.StatusCreated, http.StatusOK).Data(t, &cleo)

	named := func(path string) map[string]uint {
		var values catalogList

		admin.must(admin.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &values)

		ids := map[string]uint{}
		for _, value := range values.Items {
			ids[value.Name] = value.ID
		}

		return ids
	}

	states, priorities := named("/ticket-states"), named("/ticket-priorities")

	for _, ticket := range []struct {
		title, priority, state string
		contact                uint
	}{
		{"Printer jammed", "4-low", "", carl.ID},
		{"Badge lost", "1-very-high", "", cleo.ID},
		{"Toner ordered", "2-high", "closed", carl.ID},
	} {
		var opened struct {
			ID uint `json:"id"`
		}

		agent.must(agent.api(http.MethodPost, "/tickets", map[string]any{
			"title": ticket.title, "queueId": desk, "contactId": ticket.contact, "priorityId": priorities[ticket.priority],
			"body": "Probably the supplier's fault.",
		}), http.StatusCreated).Data(t, &opened)
		agent.must(agent.api(http.MethodPost, path("/tickets/", opened.ID, "/articles"), map[string]any{
			"body": "We are looking into " + ticket.title + ", 100% sure.", "customerVisible": true,
		}), http.StatusCreated)

		if ticket.state != "" {
			agent.must(agent.api(http.MethodPut, path("/tickets/", opened.ID), map[string]any{
				"stateId": states[ticket.state],
			}), http.StatusOK)
		}
	}

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")

	type listing struct {
		Items []struct {
			Title    string `json:"title"`
			Priority string `json:"priority"`
		} `json:"items"`
		TotalCount uint `json:"totalCount"`
	}

	for _, tc := range []struct {
		query string
		want  []string
		total uint
	}{
		{"", []string{"Badge lost", "Printer jammed"}, 2},
		{"finished=false", []string{"Badge lost", "Printer jammed"}, 2},
		{"finished=true", []string{"Toner ordered"}, 1},
		{"finished=any&sort=created", []string{"Toner ordered", "Badge lost", "Printer jammed"}, 3},
		{"finished=any&sort=created&order=asc", []string{"Printer jammed", "Badge lost", "Toner ordered"}, 3},
		{"finished=any&sort=number&limit=2&page=2", []string{"Printer jammed"}, 3},
		{"finished=any&sort=title&order=asc", []string{"Badge lost", "Printer jammed", "Toner ordered"}, 3},
		{"finished=any&sort=priority", []string{"Badge lost", "Toner ordered", "Printer jammed"}, 3},
		{"finished=any&sort=contact&order=asc&mine=false", []string{"Toner ordered", "Printer jammed", "Badge lost"}, 3},
		{"mine=true", []string{"Printer jammed"}, 1},
		{"mine=true&finished=any&sort=state&order=asc", []string{"Toner ordered", "Printer jammed"}, 2},
		{"finished=any&sort=created&text=" + url.QueryEscape("LOOKING lost"), []string{"Badge lost"}, 1},
		{"finished=any&sort=created&text=" + url.QueryEscape("into*ordered"), []string{"Toner ordered"}, 1},
		{"finished=any&text=" + url.QueryEscape("supplier"), []string{}, 0},
	} {
		var got listing

		customer.must(customer.api(http.MethodGet, "/portal/tickets?"+tc.query, nil), http.StatusOK).Data(t, &got)

		titles := make([]string, 0, len(got.Items))
		for _, ticket := range got.Items {
			titles = append(titles, ticket.Title)
		}

		if !slices.Equal(titles, tc.want) || got.TotalCount != tc.total {
			t.Errorf("?%s lists %q of %d; want %q of %d", tc.query, titles, got.TotalCount, tc.want, tc.total)
		}

		if tc.query == "mine=true" && got.Items[0].Priority != "4-low" {
			t.Errorf("Carl's ticket names the priority %q; want the one it has", got.Items[0].Priority)
		}
	}

	for field, query := range map[string]string{
		"finished": "finished=all", "mine": "mine=yes", "sort": "sort=owner", "order": "order=up",
		"text": "text=" + url.QueryEscape("a b c d e f g h i j k"), "limit": "limit=201",
	} {
		status, refused := refusedFields(customer.api(http.MethodGet, "/portal/tickets?"+query, nil))
		if status != http.StatusBadRequest || !slices.Equal(refused, []string{field}) {
			t.Errorf("?%s answered %d for %q; want it refused for %q", query, status, refused, field)
		}
	}
}
