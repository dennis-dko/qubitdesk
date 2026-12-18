//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/harness"
)

// What the database settings say about a restart is what the restart card says.
//
// The card compares the connection on disk with the one this process opened,
// and it is what the screen asks. The two answers an API client reads were
// written before it and never brought into step: the save answered that a
// restart is required every time, also for the running connection saved
// unchanged, and the settings themselves carried the same field with nothing
// ever setting it, so it was false while a changed connection sat waiting. The telemetry
// settings beside them were corrected to ask the card's rule; these were the
// second place that needed it.
func TestTheDatabaseSettingsAgreeWithTheRestartCard(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	type settings struct {
		Running struct {
			Dialect string `json:"dialect"`
			Name    string `json:"name"`
			Host    string `json:"host"`
			Port    string `json:"port"`
			User    string `json:"user"`
			SSLMode string `json:"sslMode"`
		} `json:"running"`
		RestartRequired bool `json:"restartRequired"`
	}

	read := func() settings {
		t.Helper()

		var s settings

		admin.must(admin.api(http.MethodGet, "/settings/datasource", nil), http.StatusOK).Data(t, &s)

		return s
	}

	save := func(name string) bool {
		t.Helper()

		running := read().Running

		var saved struct {
			RestartRequired bool `json:"restartRequired"`
		}

		// The password left out, which keeps the one in force for the same server
		// and user. Confirmed, because another SQLite file is one that is not there
		// yet, and the card keeps a connection to a new installation only once
		// somebody has said so.
		admin.must(admin.api(http.MethodPut, "/settings/datasource", map[string]any{
			"dialect": running.Dialect, "name": name, "host": running.Host,
			"port": running.Port, "user": running.User, "sslMode": running.SSLMode,
			"confirmEmpty": true,
		}), http.StatusOK).Data(t, &saved)

		return saved.RestartRequired
	}

	if read().RestartRequired {
		t.Error("an installation nobody has touched says its database is waiting for a restart")
	}

	running := read().Running.Name

	if save(running) {
		t.Error("saving the running connection unchanged answered that a restart is required")
	}

	if read().RestartRequired || len(restartState(t, admin).Pending) != 0 {
		t.Error("after saving the running connection unchanged, something is said to be waiting")
	}

	moved := running + "-moved"

	if a.Dialect() == "sqlite" {
		// A file of its own, which the save looks for before keeping it.
		if !save(moved) {
			t.Error("saving another database answered that no restart is required")
		}
	} else {
		// A server's other database does not exist, and a save keeps only a
		// connection that answers - so it is stored without one. What is asked
		// below is that the settings and the restart card agree about what is on
		// disk, which does not depend on how it got there.
		r := read().Running

		parsed, err := url.Parse(os.Getenv(harness.DSNEnv))
		if err != nil {
			t.Fatalf("%s is not a URL: %v", harness.DSNEnv, err)
		}

		password, _ := parsed.User.Password()
		stored := appconfig.Datasource{
			Dialect: r.Dialect, Name: moved, Host: r.Host, Port: r.Port,
			User: r.User, Password: password, SSLMode: r.SSLMode,
		}

		if err := appconfig.SaveDatasource(filepath.Join(a.Dir(), appconfig.DatasourceFile), stored); err != nil {
			t.Fatal(err)
		}
	}

	if !read().RestartRequired {
		t.Error("another database is saved and the settings say nothing is waiting for a restart")
	}

	if _, _, found := restartState(t, admin).pendingFor("database"); !found {
		t.Error("another database is saved and the restart card does not list it")
	}
}
