//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

// absenceOf is the absence an account answer carries, nil where it has none.
type absenceOf struct {
	Start          string `json:"start"`
	End            string `json:"end"`
	SubstituteID   *uint  `json:"substituteId"`
	SubstituteName string `json:"substituteName"`
	Away           bool   `json:"away"`
}

// An agent says when they will be away and who covers, over HTTP, on every
// database: the colleagues they may name are listed without themselves, /me
// reads the absence back as planned, a refusal says why, taking it back is
// answered with nothing and leaves /me with none - and a customer, who works no
// tickets, is refused all of it, the list of the staff included.
func TestAnAgentSaysWhenTheyAreAwayAndWhoCoversOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	a.signInAsAgent(admin, "Ben Cover", "ben@example.com")

	var me struct {
		User struct {
			ID          uint       `json:"id"`
			OutOfOffice *absenceOf `json:"outOfOffice"`
		} `json:"user"`
	}

	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	var substitutes listOf[struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	}]

	agent.must(agent.api(http.MethodGet, "/me/substitutes", nil), http.StatusOK).Data(t, &substitutes)

	var ben uint

	for _, person := range substitutes.Items {
		if person.ID == me.User.ID {
			t.Errorf("the agent is offered as their own substitute")
		}

		if person.Name == "Ben Cover" {
			ben = person.ID
		}
	}

	if ben == 0 {
		t.Fatalf("the substitutes %+v leave out the colleague", substitutes.Items)
	}

	first := time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	last := time.Now().UTC().AddDate(0, 0, 5).Format(time.DateOnly)

	agent.must(agent.api(http.MethodPut, "/me/out-of-office",
		map[string]any{"start": first, "end": last, "substituteId": ben}), http.StatusOK)

	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if got := me.User.OutOfOffice; got == nil || got.Start != first || got.End != last || got.Away ||
		got.SubstituteID == nil || *got.SubstituteID != ben || got.SubstituteName != "Ben Cover" {
		t.Fatalf("/me reads the absence as %+v, want planned from %s to %s covered by Ben Cover", got, first, last)
	}

	for _, c := range []struct {
		body map[string]any
		code string
	}{
		{map[string]any{"start": last, "end": first}, "outOfOfficeEndsBeforeItStarts"},
		{map[string]any{"start": first, "end": last, "substituteId": me.User.ID}, "substituteIsTheAccount"},
	} {
		refused := agent.api(http.MethodPut, "/me/out-of-office", c.body)
		if refused.Status != http.StatusBadRequest || codeOf(refused) != c.code {
			t.Errorf("%v is answered %d %q, want 400 %q", c.body, refused.Status, codeOf(refused), c.code)
		}
	}

	agent.must(agent.api(http.MethodDelete, "/me/out-of-office", nil), http.StatusNoContent)
	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if me.User.OutOfOffice != nil {
		t.Errorf("the absence taken back still reads %+v", me.User.OutOfOffice)
	}

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{"name": "Carl", "email": "carl@example.com"}),
		http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")

	customer.must(customer.api(http.MethodPut, "/me/out-of-office",
		map[string]any{"start": first, "end": last}), http.StatusForbidden)
	customer.must(customer.api(http.MethodGet, "/me/substitutes", nil), http.StatusForbidden)
}
