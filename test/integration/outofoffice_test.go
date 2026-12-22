//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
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

// Whoever keeps the accounts says when an agent is away and who covers, for an
// agent who cannot say it themselves: the agent's /me reads it, the
// administration log records it and its taking back against the account, and
// an agent without users:write is refused saying it for somebody else.
func TestAnAdministratorSaysWhenAnAgentIsAwayOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, wera := startWithWorker(t)
	ben := a.signInAsAgent(admin, "Ben Cover", "ben@example.com")

	idOf := func(c *client) uint {
		t.Helper()

		var me struct {
			User struct {
				ID uint `json:"id"`
			} `json:"user"`
		}

		c.must(c.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

		return me.User.ID
	}

	weraID, benID := idOf(wera), idOf(ben)
	path := "/users/" + strconv.FormatUint(uint64(weraID), 10)

	type person struct {
		ID uint `json:"id"`
	}

	var substitutes listOf[person]

	admin.must(admin.api(http.MethodGet, path+"/substitutes", nil), http.StatusOK).Data(t, &substitutes)

	offered := func(id uint) bool {
		return slices.ContainsFunc(substitutes.Items, func(p person) bool { return p.ID == id })
	}

	if !offered(benID) || offered(weraID) {
		t.Errorf("the substitutes for Wera are %+v; want Ben among them and Wera not", substitutes.Items)
	}

	first := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	last := time.Now().UTC().AddDate(0, 0, 9).Format(time.DateOnly)

	admin.must(admin.api(http.MethodPut, path+"/out-of-office",
		map[string]any{"start": first, "end": last, "substituteId": benID}), http.StatusOK)

	var me struct {
		User struct {
			OutOfOffice *absenceOf `json:"outOfOffice"`
		} `json:"user"`
	}

	wera.must(wera.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	if got := me.User.OutOfOffice; got == nil || got.Start != first || got.End != last || got.SubstituteName != "Ben Cover" {
		t.Fatalf("Wera's /me reads the absence an administrator said as %+v", got)
	}

	admin.must(admin.api(http.MethodDelete, path+"/out-of-office", nil), http.StatusNoContent)

	var changes struct {
		Entries []struct {
			Action string `json:"action"`
			Target *struct {
				ID uint `json:"id"`
			} `json:"target"`
		} `json:"entries"`
	}

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &changes)

	recorded := map[string]bool{}

	for _, entry := range changes.Entries {
		if entry.Target != nil && entry.Target.ID == weraID {
			recorded[entry.Action] = true
		}
	}

	if !recorded["user.outOfOffice"] || !recorded["user.outOfOfficeCleared"] {
		t.Errorf("the administration log records %v against Wera; want the absence and its taking back", recorded)
	}

	benPath := "/users/" + strconv.FormatUint(uint64(benID), 10)

	wera.must(wera.api(http.MethodPut, benPath+"/out-of-office",
		map[string]any{"start": first, "end": last}), http.StatusForbidden)
	wera.must(wera.api(http.MethodGet, benPath+"/substitutes", nil), http.StatusForbidden)
}

// A fresh installation shares Ticket Substitute with every agent, and both it
// and covering=true find what an agent covers for: Ben, covering for Wera while
// she is away, finds the ticket she holds; Wera, who covers for nobody, finds
// nothing.
func TestTheTicketsAnAgentCoversForAreFoundOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, wera := startWithWorker(t)
	ben := a.signInAsAgent(admin, "Ben Cover", "ben@example.com")

	var searches listOf[struct {
		Name   string `json:"name"`
		Query  string `json:"query"`
		Shared bool   `json:"shared"`
		Mine   bool   `json:"mine"`
	}]

	ben.must(ben.api(http.MethodGet, "/me/ticket-searches", nil), http.StatusOK).Data(t, &searches)

	query := ""

	for _, search := range searches.Items {
		if search.Name == "Ticket Substitute" && search.Shared && !search.Mine {
			query = search.Query
		}
	}

	if query == "" {
		t.Fatalf("Ben is offered the searches %+v; want Ticket Substitute shared with him", searches.Items)
	}

	var me struct {
		User struct {
			ID uint `json:"id"`
		} `json:"user"`
	}

	ben.must(ben.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	held := openTicket(t, admin, theDesk(t, admin), "Printer", nil)
	wera.must(wera.api(http.MethodPut, ticketPath(held.ID), map[string]any{"locked": true}), http.StatusOK)

	first := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	last := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)

	wera.must(wera.api(http.MethodPut, "/me/out-of-office",
		map[string]any{"start": first, "end": last, "substituteId": me.User.ID}), http.StatusOK)

	found := func(c *client, query string) []uint {
		t.Helper()

		var list ticketList

		c.must(c.api(http.MethodGet, "/tickets?"+query, nil), http.StatusOK).Data(t, &list)

		ids := make([]uint, 0, len(list.Items))
		for _, ticket := range list.Items {
			ids = append(ids, ticket.ID)
		}

		return ids
	}

	for _, asked := range []string{"covering=true", query} {
		if got := found(ben, asked); !slices.Equal(got, []uint{held.ID}) {
			t.Errorf("Ben asking %q finds %v; want the ticket Wera holds", asked, got)
		}
	}

	if got := found(wera, "covering=true"); len(got) != 0 {
		t.Errorf("Wera, who covers for nobody, finds %v", got)
	}
}
