//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// An entry is valid, invalid, or invalid for a while over HTTP: a team made
// invalid-temporarily reads so, beside valid false, and is offered to no new
// ticket, as an invalid one is not; valid sent alone makes it valid again, and
// a validity that is none of the three is refused by its field.
func TestAnEntryIsInvalidForAWhileOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	type team struct {
		ID       uint   `json:"id"`
		Valid    bool   `json:"valid"`
		Validity string `json:"validity"`
	}

	var night team

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{
		"name": "Night desk", "validity": "invalid-temporarily",
	}), http.StatusCreated, http.StatusOK).Data(t, &night)

	var read team

	admin.must(admin.api(http.MethodGet, path("/queues/", night.ID), nil), http.StatusOK).Data(t, &read)

	if read.Validity != "invalid-temporarily" || read.Valid {
		t.Errorf("the team reads as %+v; want it invalid for a while and not valid", read)
	}

	opened := admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "At night", "queueId": night.ID, "body": "Nobody answers.",
	})
	if opened.Status < 400 {
		t.Errorf("a ticket was opened in a team invalid for a while: %d %s", opened.Status, opened.Body)
	}

	status, fields := refusedFields(admin.api(http.MethodPut, path("/queues/", night.ID), map[string]any{"validity": "paused"}))
	if status != http.StatusBadRequest || !slices.Equal(fields, []string{"validity"}) {
		t.Errorf("a fourth validity was answered %d refusing %v, want 400 refusing validity", status, fields)
	}

	admin.must(admin.api(http.MethodPut, path("/queues/", night.ID), map[string]any{"valid": true}), http.StatusOK).
		Data(t, &read)

	if read.Validity != "valid" || !read.Valid {
		t.Errorf("valid sent alone left the team as %+v; want it valid again", read)
	}
}
