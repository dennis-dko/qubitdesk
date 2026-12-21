//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// A contact belongs to several organisations over HTTP, its primary first among
// them, and is listed under each; a customer who sees their organisations'
// tickets follows those of every one they belong to in the portal, and none of
// one they do not belong to.
func TestAContactBelongsToSeveralOrganisationsOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	type named struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	}

	organisation := func(name string) uint {
		var made named

		agent.must(agent.api(http.MethodPost, "/organisations", map[string]any{"name": name}),
			http.StatusCreated).Data(t, &made)

		return made.ID
	}

	acme, beta, gamma := organisation("Acme"), organisation("Beta"), organisation("Gamma")

	contact := func(name, email string, primary uint, others ...uint) uint {
		var made named

		agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
			"name": name, "email": email, "organisationId": primary, "organisationIds": others,
		}), http.StatusCreated).Data(t, &made)

		return made.ID
	}

	carl := contact("Carl Clark", "carl@example.com", beta, acme)

	var read struct {
		OrganisationID uint    `json:"organisationId"`
		Organisations  []named `json:"organisations"`
	}

	agent.must(agent.api(http.MethodGet, path("/contacts/", carl), nil), http.StatusOK).Data(t, &read)

	if read.OrganisationID != beta || !slices.Equal(read.Organisations, []named{{beta, "Beta"}, {acme, "Acme"}}) {
		t.Errorf("Carl reads as belonging to %+v", read)
	}

	var ofAcme struct {
		TotalCount uint `json:"totalCount"`
	}

	agent.must(agent.api(http.MethodGet, path("/contacts?organisation=", acme), nil), http.StatusOK).Data(t, &ofAcme)

	if ofAcme.TotalCount != 1 {
		t.Errorf("Acme lists %d contacts; want Carl, who belongs to it beside his primary", ofAcme.TotalCount)
	}

	if inUse := agent.api(http.MethodDelete, path("/organisations/", acme), nil); inUse.Status != http.StatusConflict {
		t.Errorf("deleting Acme with Carl belonging to it was answered %d, want 409", inUse.Status)
	}

	for _, ticket := range []struct {
		title   string
		contact uint
	}{
		{"Acme's printer", contact("Ada", "ada@example.com", acme)},
		{"Beta's printer", contact("Bea", "bea@example.com", beta)},
		{"Gamma's printer", contact("Gus", "gus@example.com", gamma)},
	} {
		openTicket(t, agent, desk, ticket.title, map[string]any{"contactId": ticket.contact})
	}

	customer := portalCustomer(t, a, agent, carl, "carl@example.com")

	agent.must(agent.api(http.MethodPut, path("/contacts/", carl), map[string]any{"seesOrganisation": true}),
		http.StatusOK)

	var followed struct {
		Items []portalTicket `json:"items"`
	}

	customer.must(customer.api(http.MethodGet, "/portal/tickets", nil), http.StatusOK).Data(t, &followed)

	var titles []string
	for _, ticket := range followed.Items {
		titles = append(titles, ticket.Title)
	}

	slices.Sort(titles)

	if !slices.Equal(titles, []string{"Acme's printer", "Beta's printer"}) {
		t.Errorf("Carl follows %q; want the tickets of Acme and Beta and not Gamma's", titles)
	}
}
