//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

// A fresh installation ships the job that frees what an owner who is away with
// nobody covering holds locked, switched on, with its macro and its two plans -
// and the job does it, on every database: Wera holds a ticket locked and is away
// with nobody covering, and an answer written to it unlocks it and takes her
// off it; a ticket she holds while a colleague covers for her stays hers.
func TestTheShippedJobFreesWhatAnOwnerAwayHoldsOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, wera := startWithWorker(t)
	ben := a.signInAsAgent(admin, "Ben Cover", "ben@example.com")

	var jobs listOf[struct {
		Name     string `json:"name"`
		Valid    bool   `json:"valid"`
		MacroIDs []uint `json:"macroIds"`
		PlanIDs  []uint `json:"planIds"`
	}]

	admin.must(admin.api(http.MethodGet, "/jobs", nil), http.StatusOK).Data(t, &jobs)

	shipped := false

	for _, job := range jobs.Items {
		if job.Name == "Owner Out Of Office - unlock ticket" {
			shipped = job.Valid && len(job.MacroIDs) == 1 && len(job.PlanIDs) == 2
		}
	}

	if !shipped {
		t.Fatalf("the jobs %+v do not hold the shipped one, switched on with its macro and two plans", jobs.Items)
	}

	var me struct {
		User struct {
			ID uint `json:"id"`
		} `json:"user"`
	}

	ben.must(ben.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	desk := theDesk(t, admin)
	first := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	last := time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)

	held := func(title string) uint {
		t.Helper()

		ticket := openTicket(t, admin, desk, title, nil)
		wera.must(wera.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{"locked": true}), http.StatusOK)

		return ticket.ID
	}

	answered := func(id uint) ticketResponse {
		t.Helper()

		admin.must(admin.api(http.MethodPost, ticketPath(id, "articles"), map[string]any{
			"channel": "note", "body": "Toner ordered.",
		}), http.StatusCreated)

		var ticket ticketResponse

		admin.must(admin.api(http.MethodGet, ticketPath(id), nil), http.StatusOK).Data(t, &ticket)

		return ticket
	}

	printer := held("Printer")
	wera.must(wera.api(http.MethodPut, "/me/out-of-office", map[string]any{"start": first, "end": last}), http.StatusOK)

	if ticket := answered(printer); ticket.Locked || ticket.OwnerID != nil {
		t.Errorf("the printer answered while Wera is away with nobody covering is locked %v, owned by %q; "+
			"want it free and nobody's", ticket.Locked, ticket.OwnerName)
	}

	scanner := held("Scanner")
	wera.must(wera.api(http.MethodPut, "/me/out-of-office",
		map[string]any{"start": first, "end": last, "substituteId": me.User.ID}), http.StatusOK)

	if ticket := answered(scanner); !ticket.Locked || ticket.OwnerID == nil {
		t.Errorf("the scanner answered while Ben covers for Wera is locked %v, owned by %q; want it still hers",
			ticket.Locked, ticket.OwnerName)
	}
}
