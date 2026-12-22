//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
)

type mailFilterResponse struct {
	ID             uint   `json:"id"`
	Name           string `json:"name"`
	Valid          bool   `json:"valid"`
	StopAfterMatch bool   `json:"stopAfterMatch"`
	Conditions     []struct {
		Header  string `json:"header"`
		Pattern string `json:"pattern"`
		Address bool   `json:"address"`
		Negate  bool   `json:"negate"`
	} `json:"conditions"`
	Set struct {
		Ignore     bool  `json:"ignore"`
		QueueID    *uint `json:"queueId"`
		PriorityID *uint `json:"priorityId"`
	} `json:"set"`
}

// Mail filters are kept over HTTP on every database by whoever may set
// communication up, listed in the order they run in: a name is one filter's
// whatever its case, a condition that tests nothing is refused with its place,
// a choice not offered is refused, and nobody else may touch them.
func TestMailFiltersAreKeptOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var alerts mailFilterResponse

	admin.must(admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "b alerts", "stopAfterMatch": true,
		"conditions": []map[string]any{
			{"header": "From", "pattern": "alerts@monitor.example", "address": true},
			{"header": "X-Spam-Flag", "pattern": "yes", "negate": true},
		},
		"set": map[string]any{"queueId": desk},
	}), http.StatusCreated).Data(t, &alerts)

	if alerts.Name != "b alerts" || !alerts.Valid || !alerts.StopAfterMatch || len(alerts.Conditions) != 2 ||
		!alerts.Conditions[0].Address || !alerts.Conditions[1].Negate || alerts.Set.QueueID == nil ||
		*alerts.Set.QueueID != desk {
		t.Fatalf("the filter was kept as %+v", alerts)
	}

	admin.must(admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "A newsletters", "conditions": []map[string]any{{"header": "List-Id", "pattern": "."}},
		"set": map[string]any{"ignore": true},
	}), http.StatusCreated)

	var listed struct {
		Items []mailFilterResponse `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/mail-filters", nil), http.StatusOK).Data(t, &listed)

	var order []string
	for _, filter := range listed.Items {
		order = append(order, filter.Name)
	}

	if !slices.Equal(order, []string{"A newsletters", "b alerts"}) {
		t.Errorf("the filters are listed as %q, want the order they run in", order)
	}

	if taken := admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "B ALERTS", "conditions": []map[string]any{{"header": "Subject", "pattern": "x"}},
		"set": map[string]any{"queueId": desk},
	}); taken.Status != http.StatusConflict || codeOf(taken) != "mailFilterNameTaken" {
		t.Errorf("a second filter named B ALERTS was answered %d %s", taken.Status, taken.Body)
	}

	broken := admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "Broken", "conditions": []map[string]any{
			{"header": "Subject", "pattern": "x"}, {"header": "Subject", "pattern": "printer("},
		},
		"set": map[string]any{"queueId": desk},
	})
	if broken.Status != http.StatusBadRequest || codeOf(broken) != "mailConditionInvalid" ||
		!slices.Equal(refusalValues(broken), []any{float64(2), "pattern"}) {
		t.Errorf("an expression that does not compile was answered %d %s", broken.Status, broken.Body)
	}

	if missing := admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "Nowhere", "conditions": []map[string]any{{"header": "Subject", "pattern": "x"}},
		"set": map[string]any{"queueId": 99999},
	}); missing.Status != http.StatusBadRequest {
		t.Errorf("a queue that is not there was answered %d, want 400", missing.Status)
	}

	path := "/mail-filters/" + strconv.FormatUint(uint64(alerts.ID), 10)

	var retired mailFilterResponse

	admin.must(admin.api(http.MethodPut, path, map[string]any{"valid": false}), http.StatusOK).Data(t, &retired)

	if retired.Valid || len(retired.Conditions) != 2 || retired.Set.QueueID == nil {
		t.Errorf("retiring the filter left %+v; want only valid changed", retired)
	}

	agent := a.signInAsAgent(admin, "Agnes Agent", "agnes@example.com")
	if seen := agent.api(http.MethodGet, "/mail-filters", nil); seen.Status != http.StatusForbidden {
		t.Errorf("an agent reading the mail filters was answered %d, want 403", seen.Status)
	}

	admin.must(admin.api(http.MethodDelete, path, nil), http.StatusNoContent, http.StatusOK)

	if gone := admin.api(http.MethodGet, path, nil); gone.Status != http.StatusNotFound {
		t.Errorf("a deleted filter was answered %d, want 404", gone.Status)
	}
}

// Reading a mailbox asks the mail filters, over a real IMAP server and on every
// database: a newsletter the filters ignore is left untaken and counted so,
// and an alert whose filter names a queue and a priority opens its ticket
// there, with that priority.
func TestReadingAMailboxAsksTheMailFilters(t *testing.T) {
	t.Parallel()

	port := imapForTheApplication(t,
		"From: Offers <news@shop.example>\r\nTo: desk@example.com\r\nList-Id: Offers <offers.shop.example>\r\n"+
			"Subject: This week's offers\r\nMessage-ID: <n1@shop.example>\r\n\r\nBuy now.\r\n",
		"From: Monitor <alerts@monitor.example>\r\nTo: desk@example.com\r\nSubject: CRITICAL: disk full\r\n"+
			"Message-ID: <a1@monitor.example>\r\n\r\nThe disk on db1 is full.\r\n")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var operations struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/queues", map[string]any{"name": "Operations"}),
		http.StatusCreated).Data(t, &operations)

	var priorities catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-priorities", nil), http.StatusOK).Data(t, &priorities)

	var high uint

	for _, priority := range priorities.Items {
		if priority.Name == "2-high" {
			high = priority.ID
		}
	}

	admin.must(admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "Newsletters", "conditions": []map[string]any{{"header": "List-Id", "pattern": "."}},
		"set": map[string]any{"ignore": true},
	}), http.StatusCreated)

	admin.must(admin.api(http.MethodPost, "/mail-filters", map[string]any{
		"name": "Alerts", "conditions": []map[string]any{
			{"header": "From", "pattern": "alerts@monitor.example", "address": true},
			{"header": "Subject", "pattern": "^critical"},
		},
		"set": map[string]any{"queueId": operations.ID, "priorityId": high},
	}), http.StatusCreated)

	var made struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts", map[string]any{
		"name": "Support", "host": "127.0.0.1", "port": port, "username": "desk@example.com",
		"password": "desk-password", "security": "none", "queueId": desk,
		"active": false,
	}), http.StatusCreated).Data(t, &made)

	var reading struct {
		Opened  int      `json:"opened"`
		Ignored int      `json:"ignored"`
		Failed  []string `json:"failed"`
	}

	admin.must(admin.api(http.MethodPost, "/mail-accounts/"+strconv.FormatUint(uint64(made.ID), 10)+"/read", nil),
		http.StatusCreated, http.StatusOK).Data(t, &reading)

	if reading.Opened != 1 || reading.Ignored != 1 || len(reading.Failed) != 0 {
		t.Errorf("the reading did %+v; want the alert opened and the newsletter ignored", reading)
	}

	var page struct {
		Items []ticketResponse `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, "/tickets?queue="+strconv.FormatUint(uint64(operations.ID), 10), nil),
		http.StatusOK).Data(t, &page)

	if len(page.Items) != 1 || page.Items[0].Title != "CRITICAL: disk full" ||
		page.Items[0].QueueID != operations.ID || page.Items[0].PriorityID != high {
		t.Errorf("Operations holds %+v; want the alert, at high priority", page.Items)
	}
}

// Whoever may set communication up finds the contacts and organisations a mail
// filter can name through the automation's own searches, on every database,
// without any right to the customers themselves.
func TestAMailFiltersChoicesTakeTheRightToSetCommunicationUp(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{"name": "communicator",
		"permissions": []string{"communication:write"}}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{"name": "Cora", "email": "cora@example.com",
		"role": "communicator", "password": "cora-password-1"}), http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/organisations", map[string]any{"name": "Acme"}),
		http.StatusCreated, http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{"name": "Ann Archer"}),
		http.StatusCreated, http.StatusOK)

	cora := a.newClient()
	cora.signIn("cora@example.com", "cora-password-1")

	type named struct {
		Name string `json:"name"`
	}

	for path, want := range map[string]string{
		"/automation/contacts?q=ann":       "Ann Archer",
		"/automation/organisations?q=acme": "Acme",
	} {
		var found listOf[named]

		cora.must(cora.api(http.MethodGet, path, nil), http.StatusOK).Data(t, &found)

		if len(found.Items) != 1 || found.Items[0].Name != want {
			t.Errorf("%s found %+v, want %s alone", path, found.Items, want)
		}
	}

	if refused := cora.api(http.MethodGet, "/contacts", nil); refused.Status != http.StatusForbidden {
		t.Errorf("whoever sets communication up read the customers themselves with %d, want 403", refused.Status)
	}
}
