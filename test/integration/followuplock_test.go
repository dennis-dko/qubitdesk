//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

// A customer's answer locks the ticket it opens again for the agent who had it,
// where the ticket's team says so, and frees the one whose owner is away with
// nobody covering, on every database. The setting is kept by a change that does
// not mention it, and a team says it only once somebody ticks it: the Service
// Desk ships without.
func TestAnAnswerLocksOrFreesTheTicketItLandsInOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{"name": "Carl", "email": "carl@example.com"}),
		http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")
	ticket := openTicket(t, agent, desk, "Printer jams", map[string]any{"contactId": carl.ID})

	var states catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-states", nil), http.StatusOK).Data(t, &states)

	named := map[string]uint{}
	for _, state := range states.Items {
		named[state.Name] = state.ID
	}

	// Taken first, so that the agent is its owner, and closed without a lock,
	// as a finished ticket is left.
	agent.must(agent.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{"locked": true}), http.StatusOK)

	answered := func() ticketResponse {
		t.Helper()

		agent.must(agent.api(http.MethodPut, ticketPath(ticket.ID),
			map[string]any{"stateId": named["closed"], "locked": false}), http.StatusOK)
		customer.must(customer.api(http.MethodPost, path("/portal/tickets/", ticket.ID, "/articles"),
			map[string]any{"body": "It jams again."}), http.StatusCreated)

		var after ticketResponse

		agent.must(agent.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &after)

		if after.StateID != named["open"] || after.OwnerName != "Wera" {
			t.Errorf("answered, the ticket is in state %d and %q's; want it open and still Wera's", after.StateID,
				after.OwnerName)
		}

		return after
	}

	if after := answered(); after.Locked {
		t.Error("the Service Desk as it ships locked the ticket an answer opened again")
	}

	var team struct {
		FollowUp     string `json:"followUp"`
		FollowUpLock bool   `json:"followUpLock"`
	}

	admin.must(admin.api(http.MethodPut, path("/queues/", desk), map[string]any{"followUpLock": true}), http.StatusOK)
	admin.must(admin.api(http.MethodPut, path("/queues/", desk), map[string]any{"description": "Every call"}),
		http.StatusOK).Data(t, &team)

	if team.FollowUp != "reopen" || !team.FollowUpLock {
		t.Fatalf("a change that says nothing of it left the desk's answers as %+v", team)
	}

	if after := answered(); !after.Locked {
		t.Error("the ticket an answer opened again is not locked for its owner")
	}

	agent.must(agent.api(http.MethodPut, "/me/out-of-office", map[string]any{
		"start": time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly),
		"end":   time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly),
	}), http.StatusOK)

	if after := answered(); after.Locked {
		t.Error("the ticket is locked for an owner who is away with nobody covering")
	}

	agent.must(agent.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{"locked": true}), http.StatusOK)
	customer.must(customer.api(http.MethodPost, path("/portal/tickets/", ticket.ID, "/articles"),
		map[string]any{"body": "Is anybody there?"}), http.StatusCreated)

	var freed ticketResponse

	agent.must(agent.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &freed)

	if freed.Locked || freed.OwnerName != "Wera" {
		t.Errorf("answered while its owner is away, the open ticket is locked %v and %q's; want it free and still Wera's",
			freed.Locked, freed.OwnerName)
	}
}
