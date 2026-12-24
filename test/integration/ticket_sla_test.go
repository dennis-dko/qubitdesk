//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"
)

type owedTicket struct {
	ID               uint       `json:"id"`
	ServiceLevelID   *uint      `json:"serviceLevelId"`
	CreatedAt        time.Time  `json:"createdAt"`
	FirstResponseDue *time.Time `json:"firstResponseDue"`
	FirstResponseAt  *time.Time `json:"firstResponseAt"`
	SolutionDue      *time.Time `json:"solutionDue"`
	Escalated        bool       `json:"escalated"`
}

// within says whether a moment lies the given time after another, give or take
// the second a database rounds a moment to.
func within(due *time.Time, from time.Time, after time.Duration) bool {
	if due == nil {
		return false
	}

	off := due.Sub(from.Add(after))

	return off > -time.Second && off < time.Second
}

// A ticket opened in a queue that names a service level is owed its first answer
// and its solution, over HTTP and through the database; the first answer the
// customer sees is kept as the moment it was answered - a second answer moves it
// nowhere - and putting the ticket under no level takes what it is owed away.
func TestATicketIsOwedItsServiceLevelOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var gold struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/service-levels", map[string]any{
		"name": "Gold", "firstResponseMinutes": 60, "solutionMinutes": 480,
	}), http.StatusCreated).Data(t, &gold)

	admin.must(admin.api(http.MethodPut, "/queues/"+strconv.FormatUint(uint64(desk), 10),
		map[string]any{"serviceLevelId": gold.ID}), http.StatusOK)

	var ticket owedTicket

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated).Data(t, &ticket)

	if ticket.ServiceLevelID == nil || *ticket.ServiceLevelID != gold.ID || ticket.Escalated ||
		!within(ticket.FirstResponseDue, ticket.CreatedAt, time.Hour) ||
		!within(ticket.SolutionDue, ticket.CreatedAt, 8*time.Hour) {
		t.Fatalf("a ticket of the desk reads %+v; want it owed under Gold", ticket)
	}

	answer := func(body string) owedTicket {
		admin.must(admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
			"body": body, "customerVisible": true,
		}), http.StatusCreated, http.StatusOK)

		var read owedTicket

		admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &read)

		return read
	}

	first := answer("A new roller is on its way.")
	if first.FirstResponseAt == nil {
		t.Fatal("an answer the customer sees did not answer the ticket")
	}

	if second := answer("It is fitted."); second.FirstResponseAt == nil || !second.FirstResponseAt.Equal(*first.FirstResponseAt) {
		t.Errorf("a second answer moved the first one from %v to %v", first.FirstResponseAt, second.FirstResponseAt)
	}

	var cleared owedTicket

	admin.must(admin.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{"clearServiceLevel": true}),
		http.StatusOK).Data(t, &cleared)

	if cleared.ServiceLevelID != nil || cleared.FirstResponseDue != nil || cleared.SolutionDue != nil {
		t.Errorf("under no level the ticket reads %+v", cleared)
	}
}

// promised is one promise of a ticket's service level as it is read.
type promised struct {
	Promise                 string     `json:"promise"`
	State                   string     `json:"state"`
	From                    time.Time  `json:"from"`
	Due                     *time.Time `json:"due"`
	WarnAt                  *time.Time `json:"warnAt"`
	KeptAt                  *time.Time `json:"keptAt"`
	DeviationMinutes        *int       `json:"deviationMinutes"`
	ServiceDeviationMinutes *int       `json:"serviceDeviationMinutes"`
}

// A ticket read on its own says how the promises of its service level stand,
// through the database: all three running once it is opened, the next answer
// standing still while it waits, and the other two kept once it is finished. A
// database keeping whole seconds may round the opening up to one still to come,
// so a promise read at once may be a begun minute further off than it is long.
func TestATicketSaysHowItsPromisesStandOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var gold struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/service-levels", map[string]any{
		"name": "Gold", "firstResponseMinutes": 60, "updateMinutes": 120, "solutionMinutes": 480, "warnPercent": 80,
	}), http.StatusCreated).Data(t, &gold)

	var ticket struct {
		owedTicket
		Promises []promised `json:"promises"`
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.", "serviceLevelId": gold.ID,
	}), http.StatusCreated).Data(t, &ticket)

	read := func(want ...string) map[string]promised {
		t.Helper()

		admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &ticket)

		stand := make([]string, 0, len(ticket.Promises))
		found := map[string]promised{}

		for _, promise := range ticket.Promises {
			stand = append(stand, promise.Promise+" "+promise.State)
			found[promise.Promise] = promise
		}

		if !slices.Equal(stand, want) {
			t.Fatalf("the ticket's promises stand as %q, want %q", stand, want)
		}

		return found
	}

	for kind, minutes := range map[string]int{"firstResponse": 60, "update": 120, "solution": 480} {
		promise := read("firstResponse running", "update running", "solution running")[kind]
		whole := time.Duration(minutes) * time.Minute

		if !within(&promise.From, ticket.CreatedAt, 0) || !within(promise.Due, ticket.CreatedAt, whole) ||
			!within(promise.WarnAt, ticket.CreatedAt, whole*8/10) || promise.KeptAt != nil ||
			promise.DeviationMinutes == nil || *promise.DeviationMinutes > 1-minutes || *promise.DeviationMinutes < -1-minutes ||
			promise.ServiceDeviationMinutes == nil || *promise.ServiceDeviationMinutes != *promise.DeviationMinutes {
			t.Errorf("the %s is promised as %+v, want %d minutes from the opening, warned of after four fifths of them",
				kind, promise, minutes)
		}
	}

	admin.must(admin.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{
		"stateId": catalogID(t, admin, "/ticket-states", "pending-reminder"), "pendingUntil": time.Now().Add(time.Hour),
	}), http.StatusOK)

	if next := read("firstResponse running", "update suspended", "solution running")["update"]; next.Due != nil ||
		next.DeviationMinutes != nil || next.ServiceDeviationMinutes != nil {
		t.Errorf("while the ticket waits its next answer is promised as %+v, want by no moment", next)
	}

	admin.must(admin.api(http.MethodPut, ticketPath(ticket.ID), map[string]any{
		"stateId": catalogID(t, admin, "/ticket-states", "closed"),
	}), http.StatusOK)

	for kind, promise := range read("firstResponse kept", "solution kept") {
		if promise.KeptAt == nil || *promise.DeviationMinutes >= 0 {
			t.Errorf("once the ticket is finished its %s reads %+v, want it met before its moment", kind, promise)
		}
	}
}
