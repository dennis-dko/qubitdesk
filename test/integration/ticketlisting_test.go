//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"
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

// The tickets nobody owns, and those nobody is responsible for, are asked for as
// "none": by the listing, by a count of what it finds and in a saved search. The
// owned one has a responsible agent as well, because whoever is made a ticket's
// owner is made that too while it has none.
func TestTheListingFindsTheTicketsNobodyHasOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var me struct {
		User userResponse `json:"user"`
	}

	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	openTicket(t, admin, desk, "Owned", map[string]any{"ownerId": me.User.ID})
	openTicket(t, admin, desk, "Answered for", map[string]any{"responsibleId": me.User.ID})
	openTicket(t, admin, desk, "Nobody's", nil)

	lists := func(query url.Values, want ...string) {
		t.Helper()

		got := searched(t, admin, query)
		slices.Sort(got)

		if !slices.Equal(got, want) {
			t.Errorf("%s lists %q, want %q", query.Encode(), got, want)
		}
	}

	lists(url.Values{"owner": {"none"}}, "Answered for", "Nobody's")
	lists(url.Values{"responsible": {"none"}}, "Nobody's")
	lists(url.Values{"owner": {"none"}, "responsible": {"none"}, "unfinished": {"true"}}, "Nobody's")

	var counted struct {
		Items []struct {
			Count uint `json:"count"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets/breakdown?by=queue&owner=none", nil), http.StatusOK).Data(t, &counted)

	if len(counted.Items) != 1 || counted.Items[0].Count != 2 {
		t.Errorf("the tickets nobody owns are counted as %+v, want two in one queue", counted.Items)
	}

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "To be taken", "query": "owner=none&unfinished=true",
	}), http.StatusCreated)

	if got := admin.api(http.MethodGet, "/tickets?owner=nobody", nil); got.Status != http.StatusBadRequest {
		t.Errorf("an owner that is no id answered %d, want 400: %s", got.Status, got.Body)
	}
}

// The listing runs by every word the API is asked for, on every database: what
// somebody reads in a column is what puts the tickets in order, and a ticket
// that has nothing there comes last, whichever way the rest runs.
func TestTheListingRunsByEveryColumnOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	made := func(path string, body map[string]any) uint {
		t.Helper()

		var created struct {
			ID uint `json:"id"`
		}

		admin.must(admin.api(http.MethodPost, path, body), http.StatusCreated).Data(t, &created)

		return created.ID
	}

	person := func(name string) uint {
		return made("/users", map[string]any{
			"name": name, "email": name + "@example.com", "roles": agentRoles, "password": "another-password-1",
		})
	}

	anna, bernd := person("Anna"), person("bernd")
	acme, zeta := made("/organisations", map[string]any{"name": "acme"}), made("/organisations", map[string]any{"name": "Zeta"})
	adam := made("/contacts", map[string]any{"lastName": "adam", "email": "adam@example.com", "organisationId": zeta})
	zoe := made("/contacts", map[string]any{"lastName": "Zoe", "email": "zoe@example.com", "organisationId": acme})
	soon, later := time.Now().Add(24*time.Hour).UTC(), time.Now().Add(48*time.Hour).UTC()
	waiting := catalogID(t, admin, "/ticket-states", "pending-reminder")

	// Opened in this order, so that the one with nothing is also the oldest and
	// the list's own order ends with it.
	openTicket(t, admin, desk, "nothing", nil)
	openTicket(t, admin, desk, "Beta", map[string]any{
		"typeId": catalogID(t, admin, "/ticket-types", "service-request"), "stateId": waiting, "pendingUntil": later,
		"ownerId": anna, "responsibleId": bernd, "contactId": zoe,
	})
	openTicket(t, admin, desk, "alpha", map[string]any{
		"typeId": catalogID(t, admin, "/ticket-types", "incident"), "stateId": waiting, "pendingUntil": soon,
		"ownerId": bernd, "responsibleId": anna, "contactId": adam,
	})

	for word, first := range map[string]string{
		"number": "nothing", "created": "nothing", "changed": "nothing", "age": "alpha", "title": "alpha",
		"owner": "Beta", "responsible": "alpha", "contact": "alpha", "organisation": "Beta", "pending": "alpha",
		"type": "alpha",
	} {
		second := map[string]string{"alpha": "Beta", "Beta": "alpha", "nothing": "Beta"}[first]
		third := map[string]string{"alpha": "nothing", "Beta": "nothing", "nothing": "alpha"}[first]
		up, down := []string{first, second, third}, []string{third, second, first}

		// What a ticket may have none of keeps the one without it at the end.
		if slices.Contains([]string{"owner", "responsible", "contact", "organisation", "pending"}, word) {
			down = []string{second, first, third}
		}

		for order, want := range map[string][]string{"asc": up, "desc": down} {
			if got := searched(t, admin, url.Values{"sort": {word}, "order": {order}}); !slices.Equal(got, want) {
				t.Errorf("sort=%s, order=%s lists %q, want %q", word, order, got, want)
			}
		}
	}

	// More queues than one digit counts, or a place compared as a text would
	// still pass on the database that takes it for one.
	for number := 11; number > 0; number-- {
		name := "Team " + strconv.Itoa(number)
		openTicket(t, admin, made("/queues", map[string]any{"name": name}), name, nil)
	}

	teams := searched(t, admin, url.Values{"sort": {"queue"}, "order": {"asc"}, "text": {"Team"}})
	want := make([]string, 0, 11)

	for number := range 11 {
		want = append(want, "Team "+strconv.Itoa(number+1))
	}

	if !slices.Equal(teams, want) {
		t.Errorf("by queue the listing is %q, want %q", teams, want)
	}

	// The words that put nothing in question here are asked all the same: each
	// is a statement of its own to every database.
	for _, word := range []string{"state", "locked", "closed", "priority"} {
		for _, order := range []string{"asc", "desc"} {
			if got := searched(t, admin, url.Values{"sort": {word}, "order": {order}}); len(got) != 14 {
				t.Errorf("sort=%s, order=%s lists %d tickets, want all 14", word, order, len(got))
			}
		}
	}
}
