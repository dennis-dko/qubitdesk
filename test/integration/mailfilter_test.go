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
