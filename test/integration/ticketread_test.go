//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// What a colleague writes is unread until its reader says they have read it,
// over HTTP and on every database: the ticket says how much of it is, each
// article whether it is, and the listing finds the tickets with any. Whoever
// wrote it never has it to read, and neither has an account made afterwards,
// which would otherwise start with everything ever written unread.
func TestWhatAColleagueWroteIsUnreadUntilItsReaderSaysSo(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Agent", "agent@example.com")

	ticket := openTicket(t, admin, theDesk(t, admin), "Printer jams", nil)
	own := openTicket(t, agent, theDesk(t, agent), "Badge lost", nil)

	admin.must(admin.api(http.MethodPost, ticketPath(ticket.ID, "articles"), map[string]any{"body": "It jams still."}),
		http.StatusCreated)

	unreadIn := func(c *client, id uint) uint {
		t.Helper()

		var read ticketResponse

		c.must(c.api(http.MethodGet, ticketPath(id), nil), http.StatusOK).Data(t, &read)

		return read.Unread
	}

	if got := unreadIn(agent, ticket.ID); got != 2 {
		t.Errorf("the agent has %d articles of the administrator's ticket to read, want its two", got)
	}

	if got := unreadIn(admin, ticket.ID); got != 0 {
		t.Errorf("the administrator has %d of their own articles to read", got)
	}

	var found ticketList

	agent.must(agent.api(http.MethodGet, "/tickets?unread=true", nil), http.StatusOK).Data(t, &found)

	if len(found.Items) != 1 || found.Items[0].Title != "Printer jams" || found.Items[0].Unread != 2 {
		t.Errorf("the agent finds %+v with something unread, want the administrator's ticket with its two", found.Items)
	}

	var articles listOf[struct {
		ID     uint `json:"id"`
		Unread bool `json:"unread"`
	}]

	agent.must(agent.api(http.MethodGet, ticketPath(ticket.ID, "articles"), nil), http.StatusOK).Data(t, &articles)

	if len(articles.Items) != 2 || !articles.Items[0].Unread || !articles.Items[1].Unread {
		t.Fatalf("the articles are %+v, want two unread", articles.Items)
	}

	var left struct {
		Unread uint `json:"unread"`
	}

	agent.must(agent.api(http.MethodPut, ticketPath(ticket.ID, "read"),
		map[string]any{"articles": []uint{articles.Items[0].ID}}), http.StatusOK).Data(t, &left)

	if left.Unread != 1 || unreadIn(agent, ticket.ID) != 1 {
		t.Errorf("reading one of the two leaves %d unread, and the ticket says %d", left.Unread, unreadIn(agent, ticket.ID))
	}

	// Said twice, because a page that is not sure its first answer arrived says it
	// again.
	for range 2 {
		agent.must(agent.api(http.MethodPut, ticketPath(ticket.ID, "read"), map[string]any{}), http.StatusOK).Data(t, &left)

		if left.Unread != 0 || unreadIn(agent, ticket.ID) != 0 {
			t.Errorf("reading the whole ticket leaves %d unread, and the ticket says %d", left.Unread, unreadIn(agent, ticket.ID))
		}
	}

	if got := searched(t, agent, url.Values{"unread": {"true"}}); len(got) != 0 {
		t.Errorf("read to the end, the agent still finds %q with something unread", got)
	}

	if got := unreadIn(admin, own.ID); got != 1 {
		t.Errorf("the administrator has %d articles of the agent's ticket to read, want its one", got)
	}

	if refused := agent.api(http.MethodGet, "/tickets?unread=perhaps", nil); refused.Status != http.StatusBadRequest {
		t.Errorf("unread=perhaps was answered %d %s, want 400", refused.Status, refused.Body)
	}
}

// An account made after a ticket was written starts with none of it to read.
func TestANewAccountStartsWithNothingUnread(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	openTicket(t, admin, theDesk(t, admin), "Printer jams", nil)

	// MySQL keeps a moment rounded to the second, and what is written in the
	// second an account is made in counts as written since.
	time.Sleep(2 * time.Second)

	agent := a.signInAsAgent(admin, "Agent", "agent@example.com")

	if got := searched(t, agent, url.Values{"unread": {"true"}}); len(got) != 0 {
		t.Errorf("an account just made finds %q with something unread", got)
	}

	openTicket(t, admin, theDesk(t, admin), "Badge lost", nil)

	if got := searched(t, agent, url.Values{"unread": {"true"}}); len(got) != 1 || got[0] != "Badge lost" {
		t.Errorf("the new account finds %q with something unread, want what was written since", got)
	}
}
