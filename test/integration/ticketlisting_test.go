//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
)

// The listing looks in every queue it is given and, for "mine", in those whoever
// asks chose to follow - in a saved search as well, so that one an agent shares
// lists each of the others their own queues. A queue it cannot read is refused.
func TestTheListingLooksInSeveralQueuesAndInOnesOwn(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)
	role := catalogID(t, admin, "/roles", "Ticket Agent (Service Desk)")

	queue := func(name string) uint {
		t.Helper()

		var created struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, "/queues", map[string]any{
			"name": name, "access": []map[string]any{{"roleId": role, "level": "write"}},
		}), http.StatusCreated).Data(t, &created)

		return created.ID
	}

	printers, network := queue("Printers"), queue("Network")

	for title, in := range map[string]uint{"On the desk": desk, "A printer": printers, "A switch": network} {
		openTicket(t, admin, in, title, nil)
	}

	follows := func(c *client, queues ...uint) {
		t.Helper()

		c.must(c.api(http.MethodPut, "/me/notification-choices", map[string]any{
			"switchedOff": []uint{}, "mailOff": []uint{}, "followed": queues,
		}), http.StatusOK)
	}

	follows(agent, printers)
	follows(admin, network, desk)

	lists := func(c *client, queues string, want ...string) {
		t.Helper()

		got := searched(t, c, url.Values{"queue": {queues}})
		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) {
			t.Errorf("queue=%s lists %q, want %q", queues, got, want)
		}
	}

	id := func(queue uint) string { return strconv.FormatUint(uint64(queue), 10) }

	lists(agent, id(desk)+","+id(network), "On the desk", "A switch")
	lists(agent, "mine", "A printer")
	lists(agent, "mine,"+id(desk), "A printer", "On the desk")
	lists(admin, "mine", "A switch", "On the desk")

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Our queues", "query": "queue=mine", "shared": true,
	}), http.StatusCreated)

	offered := searchesKept(t, agent)
	if len(offered) != 1 {
		t.Fatalf("the agent is offered %d searches, want the one shared", len(offered))
	}

	query, err := url.ParseQuery(offered[0].Query)
	if err != nil {
		t.Fatal(err)
	}

	lists(agent, query.Get("queue"), "A printer")

	if got := admin.api(http.MethodGet, "/tickets?queue=mine,desk", nil); got.Status != http.StatusBadRequest {
		t.Errorf("a queue that is no id answered %d, want 400: %s", got.Status, got.Body)
	}
}
