//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type notificationList struct {
	Items []struct {
		ID       uint       `json:"id"`
		TicketID uint       `json:"ticketId"`
		Subject  string     `json:"subject"`
		Body     string     `json:"body"`
		ReadAt   *time.Time `json:"readAt"`
	} `json:"items"`
	Unread int `json:"unread"`
}

// A ticket opened in a queue tells the agents who work in it, over HTTP and
// through the database: the agent reads it in their language with the ticket's
// placeholders filled, marks it read, and the one who opened the ticket was told
// nothing; somebody else's notification is not found, and the account's export
// still reads what it was told.
func TestAnOpenedTicketIsSentToTheAgentsAroundIt(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	agnes.must(agnes.api(http.MethodPut, "/me/language", map[string]string{"language": "de"}), http.StatusOK)

	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Opened", "events": []string{"TicketCreate"}, "recipients": []string{"AgentWritePermissions"},
		"messages": []map[string]string{
			{"language": "en", "subject": "New: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
			{"language": "de", "subject": "Neu: <QBD_TICKET_Title>", "body": "<QBD_TICKET_State>"},
		},
	}), http.StatusCreated)

	var queues struct {
		Items []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/queues", nil), http.StatusOK).Data(t, &queues)

	var desk uint

	for _, queue := range queues.Items {
		if queue.Name == "Service Desk" {
			desk = queue.ID
		}
	}

	var opened struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated).Data(t, &opened)

	var told notificationList

	agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

	if len(told.Items) != 1 || told.Unread != 1 || told.Items[0].TicketID != opened.ID ||
		told.Items[0].Subject != "Neu: Printer" || told.Items[0].Body != "neu" {
		t.Fatalf("Agnes was told %+v; want the ticket opened, in German", told)
	}

	var opener notificationList

	admin.must(admin.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &opener)

	if len(opener.Items) != 0 {
		t.Errorf("the administrator who opened the ticket was told %+v", opener.Items)
	}

	one := "/me/notifications/" + strconv.FormatUint(uint64(told.Items[0].ID), 10)

	var read struct {
		Subject string `json:"subject"`
	}

	agnes.must(agnes.api(http.MethodGet, one, nil), http.StatusOK).Data(t, &read)
	admin.must(admin.api(http.MethodGet, one, nil), http.StatusNotFound)

	if read.Subject != "Neu: Printer" {
		t.Errorf("Agnes's notification read on its own says %q", read.Subject)
	}

	path := one + "/read"

	admin.must(admin.api(http.MethodPut, path, nil), http.StatusNotFound)
	agnes.must(agnes.api(http.MethodPut, path, nil), http.StatusOK)
	agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

	if told.Unread != 0 || told.Items[0].ReadAt == nil {
		t.Errorf("Agnes's notification marked read reads %+v", told)
	}

	agnes.must(agnes.api(http.MethodPut, "/me/notifications/read", nil), http.StatusOK)
	agnes.must(agnes.api(http.MethodGet, "/me/export", nil), http.StatusOK)

	if got := errorCode(t, agnes.api(http.MethodPut, "/me/notifications/read?ticket=some", nil)); got != "invalidFields" {
		t.Errorf("reading what was told about a ticket that is no number was refused as %q", got)
	}

	for limit, code := range map[string]string{"101": "pageSizeTooLarge", "some": "invalidFields"} {
		if got := errorCode(t, agnes.api(http.MethodGet, "/me/notifications?limit="+limit, nil)); got != code {
			t.Errorf("asking for %s notifications was refused as %q, want %s", limit, got, code)
		}
	}

	// Once a day is asked of the database, in each dialect's way of comparing a
	// moment.
	admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
		"name": "Daily", "events": []string{"TicketTitleUpdate"}, "recipients": []string{"AgentWritePermissions"},
		"oncePerDay": true, "messages": []map[string]string{{"language": "en", "subject": "Daily", "body": "Changed."}},
	}), http.StatusCreated)

	ticket := "/tickets/" + strconv.FormatUint(uint64(opened.ID), 10)

	for _, title := range []string{"Printer jams", "Printer jams again"} {
		admin.must(admin.api(http.MethodPut, ticket, map[string]any{"title": title}), http.StatusOK)
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

	if len(told.Items) != 2 || told.Items[0].Subject != "Daily" {
		t.Errorf("two new titles told Agnes %+v; want the daily notification once", told.Items)
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notifications?limit=1", nil), http.StatusOK).Data(t, &told)

	if len(told.Items) != 1 || told.Items[0].Subject != "Daily" || told.Unread != 1 {
		t.Errorf("asked for one, Agnes reads %+v; want the daily notification, one unread", told)
	}

	// What was told about one ticket is read together, and nothing else is.
	left := func(about uint) int {
		t.Helper()

		agnes.must(agnes.api(http.MethodPut,
			"/me/notifications/read?ticket="+strconv.FormatUint(uint64(about), 10), nil), http.StatusOK)
		agnes.must(agnes.api(http.MethodGet, "/me/notifications?limit=1", nil), http.StatusOK).Data(t, &told)

		return told.Unread
	}

	if another, this := left(opened.ID+1), left(opened.ID); another != 1 || this != 0 {
		t.Errorf("reading what was told about another ticket left %d unread, and about this one %d; want one and none",
			another, this)
	}
}

// An agent chooses over HTTP what they are told: a notification that lets them
// is switched off and tells them no more, a queue they reach is followed and a
// notification for those who chose it reaches them, a notification that does
// not let them is refused, and the account's export hands the choices over.
func TestAnAgentChoosesWhatTheyAreToldOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	var optional, mine struct {
		ID uint `json:"id"`
	}

	for name, made := range map[string]any{"Optional": &optional, "Mine": &mine} {
		recipients, isOptional := []string{"AgentWritePermissions"}, true
		if name == "Mine" {
			recipients, isOptional = []string{"AgentMyQueues"}, false
		}

		admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
			"name": name, "events": []string{"TicketCreate"}, "recipients": recipients, "optional": isOptional,
			"messages": []map[string]string{{"language": "en", "subject": name, "body": name}},
		}), http.StatusCreated).Data(t, made)
	}

	var choices struct {
		Optional []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"optional"`
		SwitchedOff []uint `json:"switchedOff"`
		Queues      []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"queues"`
		Followed []uint `json:"followed"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notification-choices", nil), http.StatusOK).Data(t, &choices)

	var desk uint

	for _, queue := range choices.Queues {
		if queue.Name == "Service Desk" {
			desk = queue.ID
		}
	}

	if len(choices.Optional) != 1 || choices.Optional[0].ID != optional.ID || desk == 0 {
		t.Fatalf("Agnes may choose %+v; want the optional notification and the desk", choices)
	}

	agnes.must(agnes.api(http.MethodPut, "/me/notification-choices", map[string]any{
		"switchedOff": []uint{mine.ID},
	}), http.StatusBadRequest)
	agnes.must(agnes.api(http.MethodPut, "/me/notification-choices", map[string]any{
		"switchedOff": []uint{optional.ID}, "followed": []uint{desk},
	}), http.StatusOK)

	admin.must(admin.api(http.MethodPost, "/tickets", map[string]any{
		"title": "Printer", "queueId": desk, "body": "It jams.",
	}), http.StatusCreated)

	var told notificationList

	agnes.must(agnes.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &told)

	if len(told.Items) != 1 || told.Items[0].Subject != "Mine" {
		t.Errorf("Agnes was told %+v; want the notification for those who chose the desk alone", told.Items)
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notification-choices", nil), http.StatusOK).Data(t, &choices)

	if !slices.Equal(choices.SwitchedOff, []uint{optional.ID}) || !slices.Equal(choices.Followed, []uint{desk}) {
		t.Errorf("Agnes's choices read back as %+v", choices)
	}

	if export := agnes.api(http.MethodGet, "/me/export", nil); export.Status != http.StatusOK ||
		!strings.Contains(string(export.Body), "notifications-switched-off") {
		t.Errorf("the export was answered %d without the notifications switched off", export.Status)
	}

	// And they go with her: on PostgreSQL a choice left behind would refuse the
	// erasure outright.
	var users listOf[userResponse]

	admin.must(admin.api(http.MethodGet, "/users", nil), http.StatusOK).Data(t, &users)

	for _, user := range users.Items {
		if user.Email == "agnes@example.com" {
			admin.must(admin.api(http.MethodDelete, "/users/"+strconv.FormatUint(uint64(user.ID), 10), nil),
				http.StatusOK, http.StatusNoContent)
		}
	}
}

// An agent takes a notification that goes by mail on the screen alone, and the
// choice is kept through the database apart from switching one off whole; one
// that does not go by mail cannot be switched off by mail.
func TestAnAgentTakesANotificationOnTheScreenAndNotByMailOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agnes := a.signInAsAgent(admin, "Agnes", "agnes@example.com")

	var byMail, onScreen struct {
		ID uint `json:"id"`
	}

	for name, made := range map[string]any{"By mail": &byMail, "On screen": &onScreen} {
		admin.must(admin.api(http.MethodPost, "/notification-definitions", map[string]any{
			"name": name, "events": []string{"TicketCreate"}, "recipients": []string{"AgentWritePermissions"},
			"optional": true, "byMail": name == "By mail",
			"messages": []map[string]string{{"language": "en", "subject": name, "body": name}},
		}), http.StatusCreated).Data(t, made)
	}

	agnes.must(agnes.api(http.MethodPut, "/me/notification-choices", map[string]any{
		"mailOff": []uint{onScreen.ID},
	}), http.StatusBadRequest)
	agnes.must(agnes.api(http.MethodPut, "/me/notification-choices", map[string]any{
		"switchedOff": []uint{onScreen.ID}, "mailOff": []uint{byMail.ID},
	}), http.StatusOK)

	var choices struct {
		Optional []struct {
			ID     uint `json:"id"`
			ByMail bool `json:"byMail"`
		} `json:"optional"`
		SwitchedOff []uint `json:"switchedOff"`
		MailOff     []uint `json:"mailOff"`
	}

	agnes.must(agnes.api(http.MethodGet, "/me/notification-choices", nil), http.StatusOK).Data(t, &choices)

	mailed := 0

	for _, item := range choices.Optional {
		if item.ByMail {
			mailed++
		}
	}

	if !slices.Equal(choices.SwitchedOff, []uint{onScreen.ID}) || !slices.Equal(choices.MailOff, []uint{byMail.ID}) ||
		mailed != 1 {
		t.Errorf("Agnes's choices read back as %+v; want the screen's notification off whole, the mail's off "+
			"by mail, and one of them going by mail", choices)
	}
}
