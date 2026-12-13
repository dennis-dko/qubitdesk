//go:build integration

package integration

import (
	"net/http"
	"testing"
)

type bookableProject struct {
	ID       uint   `json:"id"`
	Status   string `json:"status"`
	Bookable bool   `json:"bookable"`
}

// A project says whether it takes hours, so that the interface offers it where
// hours are booked by asking the server's rule rather than by keeping a copy of
// it: an active one does and a completed one does not, in the answer to a change
// and in the list alike, and the answer follows the status back.
func TestAProjectSaysWhetherItTakesHours(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	var made bookableProject

	worker.must(worker.api(http.MethodPost, "/projects", map[string]any{
		"name": "Portal", "startDate": "2026-08-01",
	}), http.StatusCreated, http.StatusOK).Data(t, &made)

	if !made.Bookable {
		t.Fatalf("a new project reads %+v, want it to take hours", made)
	}

	var completed bookableProject

	worker.must(worker.api(http.MethodPut, path("/projects/", made.ID), map[string]any{"status": "completed"}),
		http.StatusOK).Data(t, &completed)

	if completed.Bookable {
		t.Errorf("a completed project reads %+v, want it to take no hours", completed)
	}

	var listed listOf[bookableProject]

	worker.must(worker.api(http.MethodGet, "/projects", nil), http.StatusOK).Data(t, &listed)

	if len(listed.Items) != 1 || listed.Items[0].Bookable {
		t.Errorf("the list reads %+v, want the completed project taking no hours", listed.Items)
	}

	var reopened bookableProject

	worker.must(worker.api(http.MethodPut, path("/projects/", made.ID), map[string]any{"status": "active"}),
		http.StatusOK).Data(t, &reopened)

	if !reopened.Bookable {
		t.Errorf("a project made active again reads %+v, want it to take hours", reopened)
	}
}
