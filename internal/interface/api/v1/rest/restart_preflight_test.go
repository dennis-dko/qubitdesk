package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	gofrHTTP "gofr.dev/pkg/gofr/http"
	"gofr.dev/pkg/gofr/logging"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A restart into a database that does not answer is refused before anything is
// promised.
//
// The next start probes its connection before anything else and ends on one that
// does not answer. Saving a changed connection tries it, but only at that moment,
// and a server gone since was restarted into: an installation that did not come
// back, with nothing left in a browser to put it right.
//
// Only the refusal is asked here, and on purpose: a restart that went ahead would
// replace this test process with a fresh copy of itself where execve exists.
// Not parallel, because the stored connection is read from the working directory.
func TestARestartIntoADatabaseThatDoesNotAnswerIsRefused(t *testing.T) {
	t.Chdir(tempdir.New(t))

	// Nothing listens on port 1, so the probe is refused at once.
	stored := appconfig.Datasource{
		Dialect: "postgres", Name: "qubitdesk", Host: "127.0.0.1", Port: "1",
		User: "qubitdesk", Password: "a-password", SSLMode: "disable",
	}

	if err := appconfig.SaveDatasource(appconfig.DatasourceFile, stored); err != nil {
		t.Fatal(err)
	}

	running := appconfig.Datasource{Dialect: "sqlite", Name: "qubitdesk.db"}
	h := NewRestartHandler(nil, NewAuthorizer(false), appconfig.Config{}, running, false, appconfig.Telemetry{})

	r := httptest.NewRequest(http.MethodPost, "/api/v1/settings/restart", nil)
	c := &gofr.Context{
		Context:   context.Background(),
		Request:   gofrHTTP.NewRequest(r),
		Container: &container.Container{Logger: logging.NewMockLogger(logging.ERROR)},
	}

	_, err := h.Restart(c)

	var coded interface {
		StatusCode() int
		Response() map[string]any
	}

	if !errors.As(err, &coded) {
		t.Fatalf("a restart into a database that does not answer was answered %v", err)
	}

	body := coded.Response()

	if body["code"] != "restartWouldNotStart" || coded.StatusCode() != http.StatusConflict {
		t.Errorf("answered %d %v, want %d restartWouldNotStart", coded.StatusCode(), body["code"], http.StatusConflict)
	}

	if detail, _ := body["detail"].(string); detail == "" {
		t.Error("the refusal does not carry what the driver said")
	}

	// Asked of apperror too, so the code is one the translation tests can see.
	if apperror.KindOf(err) == apperror.KindInternal && body["code"] == nil {
		t.Error("the refusal reached the client as an internal error")
	}
}

// A restart into a database the next start could not use is refused, though it
// answers.
//
// Another application's tables end the start on its first migration, which
// creates a table under a name already taken. A later version's schema is used
// blind by this binary, which is the one a restart starts again: GoFr runs only
// the migrations above the newest one applied, so it runs nothing and says
// nothing. Either way the installation would not come back usable, with nothing
// left in a browser to put it right.
//
// Not parallel, because the stored connection is read from the working directory.
func TestARestartIntoADatabaseTheStartCouldNotUseIsRefused(t *testing.T) {
	t.Chdir(tempdir.New(t))

	sqliteWith(t, "foreign", "CREATE TABLE users (id INTEGER)")
	sqliteWith(t, "newer",
		"CREATE TABLE gofr_migrations (version BIGINT)",
		"INSERT INTO gofr_migrations VALUES (20260730120000)",
		"INSERT INTO gofr_migrations VALUES (20270101000000)",
		"CREATE TABLE users (id INTEGER)")

	running := appconfig.Datasource{Dialect: "sqlite", Name: "qubitdesk.db"}

	for _, c := range []struct{ name, code string }{
		{"foreign", "restartForeignDatabase"},
		{"newer", "restartNewerDatabase"},
	} {
		if err := appconfig.SaveDatasource(appconfig.DatasourceFile, appconfig.Datasource{Dialect: "sqlite", Name: c.name}); err != nil {
			t.Fatal(err)
		}

		h := NewRestartHandler(nil, NewAuthorizer(false), appconfig.Config{}, running, false, appconfig.Telemetry{}).
			WithMigrationChain(schemaChain)

		r := httptest.NewRequest(http.MethodPost, "/api/v1/settings/restart", nil)

		_, err := h.Restart(&gofr.Context{
			Context:   context.Background(),
			Request:   gofrHTTP.NewRequest(r),
			Container: &container.Container{Logger: logging.NewMockLogger(logging.ERROR)},
		})

		refusedWith(t, err, http.StatusConflict, c.code)
	}
}
