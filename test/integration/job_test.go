//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
)

type jobResponse struct {
	ID        uint           `json:"id"`
	Filter    filterResponse `json:"filter"`
	MacroIDs  []uint         `json:"macroIds"`
	PlanIDs   []uint         `json:"planIds"`
	LastRunAt *string        `json:"lastRunAt"`
}

// A job is made with what it names, refused criteria that would take every
// ticket, changed and deleted over HTTP and through the database; the macro it
// runs is not deleted from under it, an agent is not let in, and the
// administration log names each change.
func TestAJobIsSetUpOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, worker := startWithWorker(t)
	desk := theDesk(t, admin)

	var macro, plan struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Escalate", "actions": []map[string]any{
		{"type": "LockSet", "parameters": map[string]string{"locked": "false"}},
	}}), http.StatusCreated).Data(t, &macro)
	admin.must(admin.api(http.MethodPost, "/exec-plans", map[string]any{
		"name": "Arrivals", "type": "EventBased", "events": []string{"TicketCreate"},
	}), http.StatusCreated).Data(t, &plan)

	var made jobResponse

	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name":     "Escalate the desk",
		"filter":   queueFilter(desk, map[string]any{"field": "locked", "operator": "is", "values": []string{"true"}}),
		"macroIds": []uint{macro.ID, macro.ID}, "planIds": []uint{plan.ID},
	}), http.StatusCreated).Data(t, &made)

	if len(made.Filter.Groups) != 1 || len(made.Filter.Groups[0].Conditions) != 2 ||
		!slices.Equal(made.Filter.Groups[0].Conditions[0].Values, []string{strconv.FormatUint(uint64(desk), 10)}) ||
		made.Filter.Groups[0].Conditions[1].Field != "locked" ||
		!slices.Equal(made.MacroIDs, []uint{macro.ID, macro.ID}) || !slices.Equal(made.PlanIDs, []uint{plan.ID}) ||
		made.LastRunAt != nil {
		t.Fatalf("the job was made as %+v", made)
	}

	if got := admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Everything", "filter": map[string]any{"groups": []any{}}, "macroIds": []uint{macro.ID},
	}); got.Status != http.StatusBadRequest {
		t.Errorf("a job taking every ticket there is was answered %d, want 400", got.Status)
	}

	macroPath := "/macros/" + strconv.FormatUint(uint64(macro.ID), 10)
	if got := admin.api(http.MethodDelete, macroPath, nil); got.Status != http.StatusConflict || errorCode(t, got) != "macroInUse" {
		t.Errorf("deleting the macro a job runs was answered %d %s", got.Status, got.Body)
	}

	path := "/jobs/" + strconv.FormatUint(uint64(made.ID), 10)

	var changed jobResponse

	admin.must(admin.api(http.MethodPut, path, map[string]any{"planIds": []uint{}}), http.StatusOK).Data(t, &changed)

	if len(changed.PlanIDs) != 0 || len(changed.MacroIDs) != 2 {
		t.Errorf("the job without its plan reads %+v", changed)
	}

	if got := worker.api(http.MethodGet, "/jobs", nil); got.Status != http.StatusForbidden {
		t.Errorf("an agent reading the jobs was answered %d, want 403", got.Status)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)
	admin.must(admin.api(http.MethodDelete, macroPath, nil), http.StatusNoContent, http.StatusOK)

	var log adminChanges

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &log)

	if len(log.Entries) < 3 || log.Entries[0].Action != "macro.deleted" || log.Entries[1].Action != "job.deleted" ||
		log.Entries[2].Action != "job.updated" {
		t.Errorf("the administration log reads %+v; want the job changed and deleted, then the macro", log.Entries)
	}
}

// A job runs by hand over HTTP and through the database: its macro changes the
// tickets its criteria take, each change written as the system's, the runs are
// listed, and the run is in the administration log.
func TestAJobRunsOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var priorities catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-priorities", nil), http.StatusOK).Data(t, &priorities)

	high := ""
	for _, priority := range priorities.Items {
		if priority.Name == "2-high" {
			high = strconv.FormatUint(uint64(priority.ID), 10)
		}
	}

	printer := openTicket(t, admin, desk, "Printer", nil)

	var macro, job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Escalate", "actions": []map[string]any{
		{"type": "PrioritySet", "parameters": map[string]string{"priorityId": high}},
		{"type": "TeamSet", "parameters": map[string]string{"queueId": strconv.FormatUint(uint64(desk), 10)}},
	}}), http.StatusCreated).Data(t, &macro)
	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Escalate the desk", "filter": queueFilter(desk), "macroIds": []uint{macro.ID},
	}), http.StatusCreated).Data(t, &job)

	path := "/jobs/" + strconv.FormatUint(uint64(job.ID), 10)

	var run struct {
		Tickets int `json:"tickets"`
		Changed int `json:"changed"`
		Failed  int `json:"failed"`
	}

	admin.must(admin.api(http.MethodPost, path+"/run", nil), http.StatusOK, http.StatusCreated).Data(t, &run)

	if run.Tickets != 1 || run.Changed != 1 || run.Failed != 0 {
		t.Fatalf("the run reads %+v; want the printer taken through", run)
	}

	var read ticketResponse

	admin.must(admin.api(http.MethodGet, ticketPath(printer.ID), nil), http.StatusOK).Data(t, &read)

	if strconv.FormatUint(uint64(read.PriorityID), 10) != high {
		t.Errorf("the printer reads %+v; want it at priority high", read)
	}

	var history struct {
		Items []struct {
			Actor string `json:"actor"`
			Event string `json:"event"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(printer.ID, "history"), nil), http.StatusOK).Data(t, &history)

	if last := history.Items[len(history.Items)-1]; last.Actor != "system" || last.Event != "priority" {
		t.Errorf("the printer's history ends with %+v; want the system raising its priority", last)
	}

	var runs struct {
		Items []struct {
			Trigger string `json:"trigger"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, path+"/runs", nil), http.StatusOK).Data(t, &runs)

	if len(runs.Items) != 1 || runs.Items[0].Trigger != "manual" {
		t.Errorf("the job's runs read %+v", runs)
	}

	var log adminChanges

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &log)

	if len(log.Entries) == 0 || log.Entries[0].Action != "job.run" {
		t.Errorf("the administration log reads %+v; want the run", log.Entries)
	}
}

// A ticket opened over HTTP starts the job waiting for TicketCreate in the
// shipped binary: the ticket comes back from the job's macro raised, the change
// written as the system's, and the run kept as one an event started.
func TestOpeningATicketStartsTheJobWaitingForIt(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var priorities catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-priorities", nil), http.StatusOK).Data(t, &priorities)

	high := ""
	for _, priority := range priorities.Items {
		if priority.Name == "2-high" {
			high = strconv.FormatUint(uint64(priority.ID), 10)
		}
	}

	var macro, plan, job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Raise", "actions": []map[string]any{
		{"type": "PrioritySet", "parameters": map[string]string{"priorityId": high}},
	}}), http.StatusCreated).Data(t, &macro)
	admin.must(admin.api(http.MethodPost, "/exec-plans", map[string]any{
		"name": "Arrivals", "type": "EventBased", "events": []string{"TicketCreate"},
	}), http.StatusCreated).Data(t, &plan)
	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Raise what arrives", "filter": queueFilter(desk),
		"macroIds": []uint{macro.ID}, "planIds": []uint{plan.ID},
	}), http.StatusCreated).Data(t, &job)

	printer := openTicket(t, admin, desk, "Printer", nil)

	var read ticketResponse

	admin.must(admin.api(http.MethodGet, ticketPath(printer.ID), nil), http.StatusOK).Data(t, &read)

	if strconv.FormatUint(uint64(read.PriorityID), 10) != high {
		t.Errorf("the printer reads %+v; want the waiting job to have raised it", read)
	}

	var runs struct {
		Items []struct {
			Trigger string `json:"trigger"`
			Tickets int    `json:"tickets"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/jobs/"+strconv.FormatUint(uint64(job.ID), 10)+"/runs", nil), http.StatusOK).
		Data(t, &runs)

	if len(runs.Items) != 1 || runs.Items[0].Trigger != "event" || runs.Items[0].Tickets != 1 {
		t.Errorf("the job's runs read %+v; want one, started by the opening", runs)
	}
}
