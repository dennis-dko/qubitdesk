//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
)

// filterResponse is a filter as the API hands it out.
type filterResponse struct {
	Groups []struct {
		Conditions []struct {
			Field    string   `json:"field"`
			Operator string   `json:"operator"`
			Values   []string `json:"values"`
		} `json:"conditions"`
	} `json:"groups"`
}

// queueFilter is a filter of one group taking the tickets of a queue, and
// whatever further conditions are given.
func queueFilter(queue uint, further ...map[string]any) map[string]any {
	conditions := []map[string]any{{"field": "queue", "operator": "in", "values": []string{strconv.FormatUint(uint64(queue), 10)}}}

	return map[string]any{"groups": []map[string]any{{"conditions": append(conditions, further...)}}}
}

// A job's filter is asked of the suite's database, whichever dialect it is: a
// title holding a percent sign takes no title with something else standing
// there, a word is found whatever its case, the groups are alternatives, and
// a ticket's owner not being somebody takes the tickets nobody owns, which
// SQL's NOT IN alone leaves out.
func TestAJobsFilterIsAskedOfTheDatabase(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	desk := theDesk(t, admin)

	var me struct {
		User userResponse `json:"user"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	var priorities catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-priorities", nil), http.StatusOK).Data(t, &priorities)

	var high uint

	for _, priority := range priorities.Items {
		if priority.Name == "2-high" {
			high = priority.ID
		}
	}

	printer := openTicket(t, admin, desk, "Printer at 100%", nil)
	monitor := openTicket(t, admin, desk, "Monitor at 100x", nil)
	jammed := openTicket(t, admin, desk, "Scanner jammed", nil)
	offline := openTicket(t, admin, desk, "Scanner offline", map[string]any{"ownerId": me.User.ID})

	var macro, job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Escalate", "actions": []map[string]any{
		{"type": "PrioritySet", "parameters": map[string]string{"priorityId": strconv.FormatUint(uint64(high), 10)}},
	}}), http.StatusCreated).Data(t, &macro)
	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Escalate what is asked", "macroIds": []uint{macro.ID},
		"filter": map[string]any{"groups": []map[string]any{
			{"conditions": []map[string]any{{"field": "title", "operator": "contains", "values": []string{"100%"}}}},
			{"conditions": []map[string]any{
				{"field": "title", "operator": "contains", "values": []string{"SCAN"}},
				{"field": "owner", "operator": "notIn", "values": []string{strconv.FormatUint(uint64(me.User.ID), 10)}},
			}},
		}},
	}), http.StatusCreated).Data(t, &job)

	var run struct {
		Tickets int `json:"tickets"`
	}

	admin.must(admin.api(http.MethodPost, "/jobs/"+strconv.FormatUint(uint64(job.ID), 10)+"/run", nil),
		http.StatusOK, http.StatusCreated).Data(t, &run)

	if run.Tickets != 2 {
		t.Errorf("the run took %d tickets; want the printer and the jammed scanner", run.Tickets)
	}

	for _, want := range []struct {
		ticket ticketResponse
		taken  bool
	}{{printer, true}, {monitor, false}, {jammed, true}, {offline, false}} {
		var read ticketResponse

		admin.must(admin.api(http.MethodGet, ticketPath(want.ticket.ID), nil), http.StatusOK).Data(t, &read)

		if taken := read.PriorityID == high; taken != want.taken {
			t.Errorf("%q is at priority %d; taken %v, want %v", read.Title, read.PriorityID, taken, want.taken)
		}
	}
}
