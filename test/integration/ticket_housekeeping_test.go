//go:build integration

package integration

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

// The application keeps house by itself, as it is shipped and on the suite's
// database: a locked ticket whose wait is over is closed and freed, and a lock
// that has run as long as its queue allows is freed, each written in the
// history by the application - and a notification sent on a lock running out
// tells its owner of that lock alone, not of the one the closing freed. Its
// scheduler looks once a minute and a queue frees a lock after a minute at the
// least, so this waits up to two.
func TestTheApplicationEndsWaitsAndFreesLocksByItself(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Lock ran out", "events": []string{"TicketLockTimeout"}, "recipients": []string{"AgentOwner"},
		"messages": []map[string]string{
			{"language": "en", "subject": "Lock ran out: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
			{"language": "de", "subject": "Sperre abgelaufen: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
		},
	}), http.StatusCreated)

	admin.must(admin.api(http.MethodPut, "/queues/"+strconv.FormatUint(uint64(desk), 10),
		map[string]any{"unlockMinutes": 1}), http.StatusOK)

	var states catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-states", nil), http.StatusOK).Data(t, &states)

	named := map[string]uint{}
	for _, state := range states.Items {
		named[state.Name] = state.ID
	}

	waiting := openTicket(t, admin, desk, "Printer", nil)
	agnes.must(agnes.api(http.MethodPut, ticketPath(waiting.ID), map[string]any{
		"stateId": named["pending-auto-close"], "pendingUntil": time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339),
		"locked": true,
	}), http.StatusOK)

	held := openTicket(t, admin, desk, "Scanner", nil)
	agnes.must(agnes.api(http.MethodPut, ticketPath(held.ID), map[string]any{"locked": true}), http.StatusOK)

	read := func(id uint) ticketResponse {
		var ticket ticketResponse

		admin.must(admin.api(http.MethodGet, ticketPath(id), nil), http.StatusOK).Data(t, &ticket)

		return ticket
	}

	deadline := time.Now().Add(150 * time.Second)

	for {
		printer, scanner := read(waiting.ID), read(held.ID)
		if printer.StateID == named["closed"] && !printer.Locked && !scanner.Locked {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("after two and a half minutes the printer reads %+v and the scanner %+v; "+
				"want the printer closed and both free", printer, scanner)
		}

		time.Sleep(2 * time.Second)
	}

	for _, id := range []uint{waiting.ID, held.ID} {
		var history struct {
			Items []struct {
				Actor    string `json:"actor"`
				Event    string `json:"event"`
				NewValue string `json:"newValue"`
			} `json:"items"`
		}

		admin.must(admin.api(http.MethodGet, ticketPath(id, "history"), nil), http.StatusOK).Data(t, &history)

		last := history.Items[len(history.Items)-1]
		if last.Actor != "system" || last.Event != "lock" || last.NewValue != "false" {
			t.Errorf("ticket %d's history ends with %+v; want the application freeing it", id, last)
		}
	}

	// The notification is written right after the lock is freed, so it may
	// come a moment after the ticket reads free.
	for {
		var told notificationList

		agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

		if len(told.Items) > 0 {
			if len(told.Items) != 1 || told.Items[0].TicketID != held.ID || told.Items[0].Subject != "Lock ran out: Scanner" {
				t.Errorf("Agnes was told %+v; want the scanner's lock running out, once", told.Items)
			}

			break
		}

		if time.Now().After(deadline.Add(10 * time.Second)) {
			t.Fatal("Agnes was told nothing; want the scanner's lock running out")
		}

		time.Sleep(time.Second)
	}
}

// The application reminds by itself of a wait that has come, as it is shipped
// and on the suite's database: a notification sent on the reminder tells the
// ticket's owner once the moment the ticket waits for in a pending-reminder
// state has come - written by the minute's housekeeping, once - and the ticket
// still waits. Its scheduler looks once a minute, so this waits up to two.
func TestTheApplicationRemindsOfAWaitThatHasCome(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Reminder", "events": []string{"TicketPendingReminderReached"}, "recipients": []string{"AgentOwner"},
		"messages": []map[string]string{
			{"language": "en", "subject": "Reminder: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
			{"language": "de", "subject": "Erinnerung: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
		},
	}), http.StatusCreated)

	var me struct {
		User userResponse `json:"user"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	var states catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-states", nil), http.StatusOK).Data(t, &states)

	var reminder uint

	for _, state := range states.Items {
		if state.Name == "pending-reminder" {
			reminder = state.ID
		}
	}

	waiting := openTicket(t, admin, desk, "Printer", nil)
	admin.must(admin.api(http.MethodPut, ticketPath(waiting.ID), map[string]any{
		"stateId": reminder, "pendingUntil": time.Now().Add(5 * time.Second).UTC().Format(time.RFC3339),
		"ownerId": me.User.ID,
	}), http.StatusOK)

	deadline := time.Now().Add(150 * time.Second)

	for {
		var told notificationList

		agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

		if len(told.Items) > 0 {
			if len(told.Items) != 1 || told.Items[0].TicketID != waiting.ID || told.Items[0].Subject != "Reminder: Printer" {
				t.Errorf("Agnes was told %+v; want the printer's reminder, once", told.Items)
			}

			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("after two and a half minutes Agnes was told nothing; want the printer's reminder")
		}

		time.Sleep(2 * time.Second)
	}

	var ticket ticketResponse

	admin.must(admin.api(http.MethodGet, ticketPath(waiting.ID), nil), http.StatusOK).Data(t, &ticket)

	if ticket.StateID != reminder {
		t.Errorf("the reminded ticket is in state %d; want it still waiting in %d", ticket.StateID, reminder)
	}
}

// The application tells by itself when a service level's promise runs out, as
// it is shipped and on the suite's database: a notification sent on the first
// answer running out tells the ticket's owner, once, after the minute it was
// owed in has passed unanswered. Its scheduler looks once a minute, so this
// waits up to two and a half.
func TestTheApplicationTellsWhenAServiceLevelRunsOut(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	desk := theDesk(t, admin)

	var level struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/service-levels", map[string]any{
		"name": "A minute", "firstResponseMinutes": 1, "warnPercent": 50, "valid": true,
	}), http.StatusCreated).Data(t, &level)

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Overdue", "events": []string{"TicketFirstResponseOverdue"}, "recipients": []string{"AgentOwner"},
		"messages": []map[string]string{
			{"language": "en", "subject": "Overdue: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
			{"language": "de", "subject": "Überfällig: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
		},
	}), http.StatusCreated)

	var me struct {
		User userResponse `json:"user"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	late := openTicket(t, admin, desk, "Printer", map[string]any{"serviceLevelId": level.ID, "ownerId": me.User.ID})

	deadline := time.Now().Add(150 * time.Second)

	for {
		var told notificationList

		agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

		if len(told.Items) > 0 {
			if len(told.Items) != 1 || told.Items[0].TicketID != late.ID || told.Items[0].Subject != "Overdue: Printer" {
				t.Errorf("Agnes was told %+v; want the printer's first answer overdue, once", told.Items)
			}

			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("after two and a half minutes Agnes was told nothing; want the printer's first answer overdue")
		}

		time.Sleep(2 * time.Second)
	}
}
