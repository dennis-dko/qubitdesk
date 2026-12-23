//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// keptSearch is a saved search as /me/ticket-searches lists it.
type keptSearch struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Query     string `json:"query"`
	Shared    bool   `json:"shared"`
	Mine      bool   `json:"mine"`
	OwnerName string `json:"ownerName"`
}

// searchesKept lists the saved searches c is offered besides Ticket
// Substitute, which a fresh installation shares with every agent in the
// built-in administrator's name from its first day - so that a case counting
// what it kept itself still notices a search offered that it never kept.
func searchesKept(t *testing.T, c *client) []keptSearch {
	t.Helper()

	var listed listOf[keptSearch]

	c.must(c.api(http.MethodGet, "/me/ticket-searches", nil), http.StatusOK).Data(t, &listed)

	return slices.DeleteFunc(listed.Items, func(search keptSearch) bool { return search.Name == "Ticket Substitute" })
}

// catalogID is the id of the value a ticket catalog names name.
func catalogID(t *testing.T, c *client, path, name string) uint {
	t.Helper()

	var values struct {
		Items []struct {
			ID   uint   `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}

	c.must(c.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &values)

	for _, value := range values.Items {
		if value.Name == name {
			return value.ID
		}
	}

	t.Fatalf("%s has no %q", path, name)

	return 0
}

// searched is the titles a search lists, in the order it lists them.
func searched(t *testing.T, c *client, query url.Values) []string {
	t.Helper()

	var page ticketList

	c.must(c.api(http.MethodGet, "/tickets?"+query.Encode(), nil), http.StatusOK).Data(t, &page)

	titles := make([]string, 0, len(page.Items))
	for _, ticket := range page.Items {
		titles = append(titles, ticket.Title)
	}

	return titles
}

// The ticket search narrows the listing by every criterion it is given over
// HTTP - a priority, a type, the caller as responsible and as watcher, a lock,
// words said in an article, the days a ticket was opened on - and orders it by
// urgency when asked, on every database the application runs on.
func TestTheTicketSearchNarrowsByEveryCriterion(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var me struct {
		User userResponse `json:"user"`
	}

	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	urgent := catalogID(t, admin, "/ticket-priorities", "1-very-high")
	incident := catalogID(t, admin, "/ticket-types", "incident")

	openTicket(t, admin, desk, "Plain", nil)
	openTicket(t, admin, desk, "Urgent incident", map[string]any{"priorityId": urgent, "typeId": incident})
	held := openTicket(t, admin, desk, "Held", map[string]any{"responsibleId": me.User.ID})
	watched := openTicket(t, admin, desk, "Watched", nil)
	said := openTicket(t, admin, desk, "Said", nil)

	admin.must(admin.api(http.MethodPut, ticketPath(held.ID), map[string]any{"locked": true}), http.StatusOK)
	admin.must(admin.api(http.MethodPut, ticketPath(watched.ID, "watch"), nil), http.StatusOK)
	admin.must(admin.api(http.MethodPost, ticketPath(said.ID, "articles"), map[string]any{
		"body": "The basement is flooded again.",
	}), http.StatusCreated)

	day := func(days int) string { return time.Now().AddDate(0, 0, days).Format(time.DateOnly) }
	everything := []string{"Said", "Held", "Watched", "Urgent incident", "Plain"}

	for name, tc := range map[string]struct {
		query url.Values
		want  []string
	}{
		"a priority":         {url.Values{"priority": {strconv.FormatUint(uint64(urgent), 10)}}, []string{"Urgent incident"}},
		"a type":             {url.Values{"type": {strconv.FormatUint(uint64(incident), 10)}}, []string{"Urgent incident"}},
		"me as responsible":  {url.Values{"responsible": {"me"}}, []string{"Held"}},
		"me as watcher":      {url.Values{"watched": {"true"}}, []string{"Watched"}},
		"a lock":             {url.Values{"locked": {"true"}}, []string{"Held"}},
		"no lock":            {url.Values{"locked": {"false"}}, []string{"Said", "Watched", "Urgent incident", "Plain"}},
		"words in a note":    {url.Values{"text": {"BASEMENT flooded"}}, []string{"Said"}},
		"an asterisk":        {url.Values{"text": {"base*flood"}}, []string{"Said"}},
		"days around now":    {url.Values{"createdFrom": {day(-2)}, "createdTo": {day(2)}}, everything},
		"days long gone":     {url.Values{"createdTo": {"2026-01-01"}}, nil},
		"nothing overdue":    {url.Values{"overdue": {"true"}}, nil},
		"the most urgent":    {url.Values{"sort": {"priority"}, "limit": {"1"}}, []string{"Urgent incident"}},
		"the oldest first":   {url.Values{"sort": {"created"}, "order": {"asc"}, "limit": {"1"}}, []string{"Plain"}},
		"changed days ahead": {url.Values{"changedFrom": {day(2)}}, nil},
	} {
		// Compared as sets: MySQL keeps these moments to the second, so two
		// tickets touched within one are a tie the id breaks, and which tickets
		// a criterion takes is the question here. The order has cases of its own,
		// each asking for one ticket nothing ties with.
		got, want := searched(t, admin, tc.query), slices.Clone(tc.want)
		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) && len(got)+len(want) > 0 {
			t.Errorf("searching by %s lists %q, want %q", name, got, want)
		}
	}
}

// A search the application cannot answer is refused with 400, naming what it
// could not read, rather than answered with a list that ignores it.
func TestATicketSearchItCannotAnswerIsRefused(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	for name, tc := range map[string]struct {
		query url.Values
		code  string
		param string
	}{
		"a lock it does not know":         {url.Values{"locked": {"maybe"}}, "invalidFields", "locked"},
		"a watch it does not know":        {url.Values{"watched": {"yes"}}, "invalidFields", "watched"},
		"an overdue it does not know":     {url.Values{"overdue": {"1"}}, "invalidFields", "overdue"},
		"an order of nothing":             {url.Values{"sort": {"size"}}, "invalidFields", "sort"},
		"a direction it does not know":    {url.Values{"order": {"up"}}, "invalidFields", "order"},
		"a day that is no day":            {url.Values{"createdFrom": {"2026-13-01"}}, "dateFormat", ""},
		"a span that runs backwards":      {url.Values{"changedFrom": {"2026-11-21"}, "changedTo": {"2026-11-20"}}, "invalidFields", "changedTo"},
		"more words than it looks for":    {url.Values{"text": {strings.Repeat("word ", 11)}}, "invalidFields", "text"},
		"more states than it looks for":   {url.Values{"state": {strings.Repeat("1,", 40_000)}}, "invalidFields", "state"},
		"more queues than it looks for":   {url.Values{"queue": {strings.Repeat("1,", 501)}}, "invalidFields", "queue"},
		"a priority that is not a number": {url.Values{"priority": {"urgent"}}, "", ""},
	} {
		got := admin.api(http.MethodGet, "/tickets?"+tc.query.Encode(), nil)
		if got.Status != http.StatusBadRequest {
			t.Errorf("searching with %s answered %d, want 400", name, got.Status)

			continue
		}

		var body struct {
			Error struct {
				Code  string   `json:"code"`
				Param []string `json:"param"`
			} `json:"error"`
		}

		if err := json.Unmarshal(got.Body, &body); err != nil {
			t.Fatalf("searching with %s: the refusal is not JSON: %v\n%s", name, err, got.Body)
		}

		if tc.code != "" && body.Error.Code != tc.code {
			t.Errorf("searching with %s was refused with %q, want %q: %s", name, body.Error.Code, tc.code, got.Body)
		}

		if tc.param != "" && !slices.Equal(body.Error.Param, []string{tc.param}) {
			t.Errorf("searching with %s named %q, want %q", name, body.Error.Param, tc.param)
		}
	}
}

// An agent's overview counts their own work, each queue's unfinished tickets
// and the tickets opened today, over HTTP and on every database.
func TestTheOverviewCountsAnAgentsWorkOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var me struct {
		User userResponse `json:"user"`
	}

	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	openTicket(t, admin, desk, "Owned", map[string]any{"ownerId": me.User.ID})
	openTicket(t, admin, desk, "Nobody's", nil)

	var overview struct {
		Owned  uint `json:"owned"`
		Queues []struct {
			QueueID uint `json:"queueId"`
			New     uint `json:"new"`
		} `json:"queues"`
		Days []struct {
			Day    string `json:"day"`
			Opened uint   `json:"opened"`
		} `json:"days"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets/overview", nil), http.StatusOK).Data(t, &overview)

	if overview.Owned != 1 {
		t.Errorf("the overview counts %d tickets owned, want 1", overview.Owned)
	}

	deskNew := uint(0)
	for _, queue := range overview.Queues {
		if queue.QueueID == desk {
			deskNew = queue.New
		}
	}

	if deskNew != 2 {
		t.Errorf("the desk counts %d new tickets, want 2: %+v", deskNew, overview.Queues)
	}

	if len(overview.Days) != 14 || overview.Days[13].Opened != 2 {
		t.Errorf("the overview's days are %+v; want fourteen, the two tickets opened on the last", overview.Days)
	}
}

// The statistics count the span's tickets over HTTP, by what they are asked to,
// refuse what they cannot count, and are read only with reports:read.
func TestTheStatisticsCountASpanOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	openTicket(t, admin, desk, "Printer jams", nil)
	openTicket(t, admin, desk, "Paper stuck", nil)

	var report struct {
		By    string `json:"by"`
		Total struct {
			Opened uint `json:"opened"`
		} `json:"total"`
		Rows []struct {
			Name   string `json:"name"`
			Opened uint   `json:"opened"`
		} `json:"rows"`
		Days []struct {
			Day string `json:"day"`
		} `json:"days"`
	}

	admin.must(admin.api(http.MethodGet, "/reports/tickets?by=priority", nil), http.StatusOK).Data(t, &report)

	if report.By != "priority" || report.Total.Opened != 2 || len(report.Rows) != 1 ||
		report.Rows[0].Name != "3-normal" || report.Rows[0].Opened != 2 || len(report.Days) != 30 {
		t.Errorf("the last thirty days by priority read %+v; want both tickets under normal", report)
	}

	today := time.Now().Format(time.DateOnly)

	for name, tc := range map[string]struct {
		query string
		param string
	}{
		"an unknown dimension":    {"by=size", "by"},
		"a span running backward": {"from=" + today + "&to=2026-01-01", "to"},
		"a span too long":         {"from=2020-01-01&to=" + today, "from"},
		"a day that is no day":    {"from=2026-13-01", ""},
	} {
		got := admin.api(http.MethodGet, "/reports/tickets?"+tc.query, nil)
		if got.Status != http.StatusBadRequest {
			t.Errorf("statistics with %s answered %d, want 400", name, got.Status)

			continue
		}

		var body struct {
			Error struct {
				Param []string `json:"param"`
			} `json:"error"`
		}

		if err := json.Unmarshal(got.Body, &body); err != nil {
			t.Fatalf("statistics with %s: the refusal is not JSON: %v", name, err)
		}

		if tc.param != "" && !slices.Equal(body.Error.Param, []string{tc.param}) {
			t.Errorf("statistics with %s named %q, want %q", name, body.Error.Param, tc.param)
		}
	}

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{"name": "reader",
		"permissions": []string{"tickets:read"}}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{"name": "Reader", "email": "reader@example.com",
		"role": "reader", "password": "reader-password-1"}), http.StatusCreated, http.StatusOK)

	reader := a.newClient()
	reader.signIn("reader@example.com", "reader-password-1")

	if refused := reader.api(http.MethodGet, "/reports/tickets", nil); refused.Status != http.StatusForbidden {
		t.Errorf("an account without reports:read read the statistics with %d, want 403", refused.Status)
	}
}

// A search is saved under a name of the agent's own, read the way the listing
// reads its own query - refused for a parameter the listing does not take and
// for a value it would refuse - and found by nobody else.
func TestASearchIsSavedAndReadAsTheListingReadsIt(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")

	var saved struct {
		ID    uint   `json:"id"`
		Name  string `json:"name"`
		Query string `json:"query"`
	}

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Urgent printers", "query": "priority=1&text=printer&sort=priority",
	}), http.StatusCreated).Data(t, &saved)

	if saved.Name != "Urgent printers" || saved.Query != "priority=1&text=printer&sort=priority" {
		t.Errorf("the search was kept as %+v", saved)
	}

	if mine := searchesKept(t, admin); len(mine) != 1 || mine[0].Name != "Urgent printers" {
		t.Errorf("the administrator keeps %+v", mine)
	}

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		param  string
		code   string
	}{
		"a parameter the listing does not take": {map[string]any{"name": "Odd", "query": "colour=red"},
			http.StatusBadRequest, "query", ""},
		"a value the listing would refuse": {map[string]any{"name": "Odd", "query": "locked=maybe"},
			http.StatusBadRequest, "locked", ""},
		"where somebody was": {map[string]any{"name": "Odd", "query": "page=2"},
			http.StatusBadRequest, "query", ""},
		"a name kept already": {map[string]any{"name": "urgent PRINTERS", "query": "text=toner"},
			http.StatusConflict, "", "ticketSearchNameTaken"},
	} {
		got := admin.api(http.MethodPost, "/me/ticket-searches", tc.body)
		if got.Status != tc.status {
			t.Errorf("saving %s answered %d, want %d: %s", name, got.Status, tc.status, got.Body)

			continue
		}

		var body struct {
			Error struct {
				Code  string   `json:"code"`
				Param []string `json:"param"`
			} `json:"error"`
		}

		if err := json.Unmarshal(got.Body, &body); err != nil {
			t.Fatalf("saving %s: the refusal is not JSON: %v", name, err)
		}

		if tc.param != "" && !slices.Equal(body.Error.Param, []string{tc.param}) {
			t.Errorf("saving %s named %q, want %q", name, body.Error.Param, tc.param)
		}

		if tc.code != "" && body.Error.Code != tc.code {
			t.Errorf("saving %s was refused with %q, want %q", name, body.Error.Code, tc.code)
		}
	}

	path := "/me/ticket-searches/" + strconv.FormatUint(uint64(saved.ID), 10)

	if got := agent.api(http.MethodDelete, path, nil); got.Status != http.StatusNotFound {
		t.Errorf("another account deleting the search answered %d, want 404", got.Status)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)

	if mine := searchesKept(t, admin); len(mine) != 0 {
		t.Errorf("after deleting it the administrator keeps %+v", mine)
	}
}

// A search an agent shares is offered to the other agents with its owner's
// name, on every database, and each of them runs it as themselves: a ticket
// in a queue the runner does not reach is not among what it finds for them,
// though the owner finds it. Only the owner changes or deletes it, and once
// they stop sharing it nobody else is offered it.
func TestASharedSearchIsRunByEachAgentAsThemselves(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")
	desk := theDesk(t, admin)

	var hardware struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Hardware"}), http.StatusCreated).
		Data(t, &hardware)

	openTicket(t, admin, desk, "Printer", nil)
	openTicket(t, admin, hardware.ID, "Server", nil)

	var saved struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/me/ticket-searches", map[string]any{
		"name": "Everything open", "query": "unfinished=true", "shared": true,
	}), http.StatusCreated).Data(t, &saved)

	offered := searchesKept(t, agent)

	if len(offered) != 1 || offered[0].ID != saved.ID || offered[0].Mine ||
		!offered[0].Shared || offered[0].OwnerName == "" {
		t.Fatalf("the agent is offered %+v; want the administrator's shared search, named as theirs", offered)
	}

	var found ticketList

	agent.must(agent.api(http.MethodGet, "/tickets?"+offered[0].Query, nil), http.StatusOK).Data(t, &found)

	if found.TotalCount != 1 || found.Items[0].Title != "Printer" {
		t.Errorf("the shared search finds %+v for the agent; want the printer alone", found.Items)
	}

	admin.must(admin.api(http.MethodGet, "/tickets?"+offered[0].Query, nil), http.StatusOK).Data(t, &found)

	if found.TotalCount != 2 {
		t.Errorf("the shared search finds %d tickets for its owner; want both", found.TotalCount)
	}

	path := "/me/ticket-searches/" + strconv.FormatUint(uint64(saved.ID), 10)

	if got := agent.api(http.MethodPut, path, map[string]any{"name": "Mine now"}); got.Status != http.StatusNotFound {
		t.Errorf("the agent renaming the shared search answered %d, want 404", got.Status)
	}

	if got := agent.api(http.MethodDelete, path, nil); got.Status != http.StatusNotFound {
		t.Errorf("the agent deleting the shared search answered %d, want 404", got.Status)
	}

	admin.must(admin.api(http.MethodPut, path, map[string]any{"shared": false}), http.StatusOK)

	if offered := searchesKept(t, agent); len(offered) != 0 {
		t.Errorf("once no longer shared the agent is still offered %+v", offered)
	}
}

// The tickets a listing's query finds are counted by one of their fields, on
// every database: by queue as the caller reaches them - a ticket in a queue
// the agent does not reach is not counted for them - and by owner with the
// owner's name, the tickets nobody owns counted under none. A field tickets
// are not counted by is refused.
func TestTheTicketsASearchFindsAreCountedByAField(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")
	desk := theDesk(t, admin)

	var hardware, me struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Hardware"}), http.StatusCreated).
		Data(t, &hardware)

	var wera struct {
		User userResponse `json:"user"`
	}

	agent.must(agent.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &wera)
	me.ID = wera.User.ID

	openTicket(t, admin, desk, "Printer", map[string]any{"ownerId": me.ID})
	openTicket(t, admin, desk, "Scanner", nil)
	openTicket(t, admin, hardware.ID, "Server", nil)

	type counted struct {
		Items []struct {
			ID    *uint  `json:"id"`
			Name  string `json:"name"`
			Count uint   `json:"count"`
		} `json:"items"`
	}

	var byQueue counted

	agent.must(agent.api(http.MethodGet, "/tickets/breakdown?by=queue&unfinished=true", nil), http.StatusOK).
		Data(t, &byQueue)

	if len(byQueue.Items) != 1 || byQueue.Items[0].ID == nil || *byQueue.Items[0].ID != desk || byQueue.Items[0].Count != 2 {
		t.Errorf("the agent's count by queue reads %+v; want the desk's two tickets alone", byQueue.Items)
	}

	admin.must(admin.api(http.MethodGet, "/tickets/breakdown?by=queue&unfinished=true", nil), http.StatusOK).
		Data(t, &byQueue)

	if len(byQueue.Items) != 2 {
		t.Errorf("the administrator's count by queue reads %+v; want both queues", byQueue.Items)
	}

	var byOwner counted

	agent.must(agent.api(http.MethodGet, "/tickets/breakdown?by=owner", nil), http.StatusOK).Data(t, &byOwner)

	owned := map[string]uint{}
	for _, item := range byOwner.Items {
		name := "nobody"
		if item.ID != nil {
			name = item.Name
		}

		owned[name] = item.Count
	}

	if owned["Wera"] != 1 || owned["nobody"] != 1 || len(owned) != 2 {
		t.Errorf("the count by owner reads %v; want Wera's ticket and the one nobody owns", owned)
	}

	if got := agent.api(http.MethodGet, "/tickets/breakdown?by=colour", nil); got.Status != http.StatusBadRequest {
		t.Errorf("counting by a field tickets are not counted by answered %d, want 400", got.Status)
	}
}
