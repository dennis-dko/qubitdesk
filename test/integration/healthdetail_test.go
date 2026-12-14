//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"testing"
	"time"
)

// The health answer on the application's port names nothing behind it, and the
// one on the metrics port names the database.
//
// /.well-known/health is answered on the port the reverse proxy publishes, to
// anybody, so whatever it says is public; GoFr keeps it to the name and the
// verdict. Since v1.65.0 the whole map - each datasource's state, the database's
// address and name, its connection pool - is served at /health on the metrics
// port instead, which is why OPERATION.md says that port is for monitoring and
// never the internet. Both halves are GoFr's to change at a bump, and the first
// is the one that would matter.
func TestOnlyTheMetricsPortsHealthNamesTheDatabase(t *testing.T) {
	t.Parallel()

	a := start(t)

	var public struct {
		Data map[string]any `json:"data"`
	}

	if err := json.Unmarshal([]byte(get(t, a.BaseURL()+"/.well-known/health")), &public); err != nil {
		t.Fatalf("the application's health answer is not JSON: %v", err)
	}

	if keys := slices.Sorted(maps.Keys(public.Data)); !slices.Equal(keys, []string{"name", "status"}) {
		t.Errorf("the application's own health answer says %v, more than its name and verdict: %v", keys, public.Data)
	}

	var detailed struct {
		SQL struct {
			Details struct {
				Host string `json:"host"`
			} `json:"details"`
		} `json:"sql"`
	}

	res, err := (&http.Client{Timeout: 10 * time.Second}).Get(fmt.Sprintf("http://localhost:%d/health", a.MetricsPort()))
	if err != nil {
		t.Fatalf("asking the metrics port for its health: %v", err)
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		t.Fatalf("the metrics port answers /health with %d, so OPERATION.md warns about something it "+
			"does not serve", res.StatusCode)
	}

	if err := json.NewDecoder(res.Body).Decode(&detailed); err != nil {
		t.Fatalf("the metrics port's health answer is not JSON: %v", err)
	}

	if detailed.SQL.Details.Host == "" {
		t.Error("the metrics port's health answer does not name the database, so OPERATION.md warns about " +
			"something it no longer serves")
	}
}
