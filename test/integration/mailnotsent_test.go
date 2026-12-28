//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// An answer by mail that the outgoing server turns away reached nobody. The agent who wrote it
// and the one whose ticket it is in are told beside their notifications, with why in the
// server's own words, and a colleague working in the same team is not. It is unread again in
// its ticket, to its author as well, and each of the two is told until they have read it there.
func TestAnAnswerTurnedAwayIsToldUntilItIsReadOverHTTP(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "", "")
	smtp.Refuse("carl@example.com")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)
	author := a.signInAsAgent(admin, "Agnes", "agnes@example.com")
	owner := a.signInAsAgent(admin, "Olga", "olga@example.com")
	colleague := a.signInAsAgent(admin, "Carla", "carla@example.com")

	admin.must(admin.api(http.MethodPut, "/mail-server", map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "from": "desk@example.com",
	}), http.StatusOK)

	var me struct {
		User struct {
			ID uint `json:"id"`
		} `json:"user"`
	}

	owner.must(owner.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	ticket := openTicket(t, author, desk, "Printer jams", map[string]any{"ownerId": me.User.ID})

	var answer struct {
		ID uint `json:"id"`
	}

	author.must(author.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{
		"channel": "email", "body": "It is fixed.", "to": "carl@example.com",
	}), http.StatusCreated).Data(t, &answer)

	type notSent struct {
		ArticleID   uint   `json:"articleId"`
		TicketID    uint   `json:"ticketId"`
		TicketTitle string `json:"ticketTitle"`
		LastError   string `json:"lastError"`
	}

	told := func(c *client) []notSent {
		t.Helper()

		var list struct {
			NotSent []notSent `json:"notSent"`
		}

		c.must(c.api(http.MethodGet, "/me/notifications", nil), http.StatusOK).Data(t, &list)

		return list.NotSent
	}

	unread := func(c *client) uint {
		t.Helper()

		var read ticketResponse

		c.must(c.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &read)

		return read.Unread
	}

	reads := func(c *client, articles ...uint) {
		t.Helper()

		c.must(c.api(http.MethodPut, ticketPath(ticket.ID, "read"), map[string]any{"articles": articles}), http.StatusOK, http.StatusNoContent)
	}

	reads(colleague)

	if own, others := unread(author), unread(colleague); own != 0 || others != 0 {
		t.Errorf("while the answer waits, its author has %d to read and a colleague who read the ticket %d, want nothing", own, others)
	}

	for deadline := time.Now().Add(90 * time.Second); len(told(author)) == 0; time.Sleep(500 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the author is told of nothing after a minute and a half")
		}
	}

	want := notSent{
		ArticleID: answer.ID, TicketID: ticket.ID, TicketTitle: "Printer jams",
		LastError: "carl@example.com: 550 5.1.1 No such user here. 5.1.1 Check the address.",
	}

	for whom, c := range map[string]*client{"the author": author, "the owner": owner} {
		if got := told(c); len(got) != 1 || got[0] != want {
			t.Errorf("%s is told of %+v, want %+v", whom, got, want)
		}
	}

	if got := told(colleague); len(got) != 0 {
		t.Errorf("a colleague is told of %+v", got)
	}

	if own, others := unread(author), unread(colleague); own != 1 || others != 1 {
		t.Errorf("turned away, it leaves its author %d to read and the colleague %d, want it unread to both", own, others)
	}

	reads(author, answer.ID)

	if own, owners := told(author), told(owner); len(own) != 0 || len(owners) != 1 {
		t.Errorf("once its author has read it they are told of %+v and the owner of %+v, want nothing and the answer", own, owners)
	}

	if left := unread(author); left != 0 {
		t.Errorf("read, it leaves its author %d to read", left)
	}
}
