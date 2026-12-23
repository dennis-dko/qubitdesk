//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// The bar's counters and the teams' are counted over HTTP and on every
// database: what an agent owns, watches and holds locked, how much of it holds
// something they have yet to read, and in each queue they reach what is still
// to do, how much of that is free and whether they follow it.
func TestTheBarAndTheTeamsAreCountedOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	var me struct {
		User userResponse `json:"user"`
	}

	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	openTicket(t, admin, desk, "Free for anybody", nil)
	watched := openTicket(t, admin, desk, "Watched", nil)
	taken := openTicket(t, admin, desk, "Taken by the agent", nil)

	agent.must(agent.api(http.MethodPut, ticketPath(taken.ID), map[string]any{"ownerId": me.User.ID, "locked": true}),
		http.StatusOK)
	agent.must(agent.api(http.MethodPut, ticketPath(watched.ID, "watch"), nil), http.StatusOK)

	type counted struct {
		All    uint `json:"all"`
		Unread uint `json:"unread"`
	}

	type bar struct {
		Owned   counted `json:"owned"`
		Watched counted `json:"watched"`
		Locked  counted `json:"locked"`
	}

	tells := func(c *client, want bar) {
		t.Helper()

		var got bar

		c.must(c.api(http.MethodGet, "/tickets/counters", nil), http.StatusOK).Data(t, &got)

		if got != want {
			t.Errorf("the bar counts %+v, want %+v", got, want)
		}
	}

	tells(agent, bar{Owned: counted{1, 1}, Watched: counted{1, 1}, Locked: counted{1, 1}})
	tells(admin, bar{})

	agent.must(agent.api(http.MethodPut, ticketPath(taken.ID, "read"), map[string]any{}), http.StatusOK)
	tells(agent, bar{Owned: counted{1, 0}, Watched: counted{1, 1}, Locked: counted{1, 0}})

	type team struct {
		QueueID  uint `json:"queueId"`
		Free     uint `json:"free"`
		All      uint `json:"all"`
		Followed bool `json:"followed"`
	}

	counts := func(want team) {
		t.Helper()

		var teams listOf[team]

		agent.must(agent.api(http.MethodGet, "/tickets/queues", nil), http.StatusOK).Data(t, &teams)

		if !slices.Contains(teams.Items, want) {
			t.Errorf("the teams count %+v, want %+v among them", teams.Items, want)
		}
	}

	counts(team{QueueID: desk, Free: 2, All: 3})

	agent.must(agent.api(http.MethodPut, "/me/notification-choices", map[string]any{"followed": []uint{desk}}),
		http.StatusOK)
	counts(team{QueueID: desk, Free: 2, All: 3, Followed: true})
}
