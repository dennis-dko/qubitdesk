package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	gofrHTTP "gofr.dev/pkg/gofr/http"
	"gofr.dev/pkg/gofr/logging"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A connection that does not answer is not saved.
//
// The restart and the update try the next start's connection before replacing
// the process, but a start nobody pressed for - the host back after a power cut,
// the container restarted by its runtime - asks nobody. A connection saved with
// a typo lay in the file until then, and that start ended on it: an installation
// that did not come back, with nothing left in a browser to put it right.
//
// Not parallel, because the stored connection is written to the working
// directory.
func TestAConnectionThatDoesNotAnswerIsNotSaved(t *testing.T) {
	t.Chdir(tempdir.New(t))

	running := appconfig.Datasource{Dialect: "sqlite", Name: "qubitdesk.db"}
	h := NewSettingsHandler(nil, NewAuthorizer(false), nil, "sqlite", appconfig.Telemetry{}, "test", nil, nil).
		WithRunningConnection(running)

	// Nothing listens on port 1, so the probe is refused at once.
	_, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"postgres","name":"qubitdesk",`+
		`"host":"127.0.0.1","port":"1","user":"qubitdesk","password":"a-password","sslMode":"disable"}`))

	var coded interface {
		StatusCode() int
		Response() map[string]any
	}

	if !errors.As(err, &coded) {
		t.Fatalf("saving a connection that does not answer was answered %v", err)
	}

	body := coded.Response()

	if body["code"] != "datasourceUnreachable" || coded.StatusCode() != http.StatusConflict {
		t.Errorf("answered %d %v, want %d datasourceUnreachable", coded.StatusCode(), body["code"], http.StatusConflict)
	}

	if detail, _ := body["detail"].(string); detail == "" {
		t.Error("the refusal does not carry what the driver said")
	}

	if _, err := os.Stat(appconfig.DatasourceFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the refused connection was written to %s anyway (%v)", appconfig.DatasourceFile, err)
	}
}

// The connection this process runs on is saved without being tried again: the
// process is the proof, and a server that is down for a moment should not stop
// somebody saving the card unchanged.
func TestTheConnectionInUseIsSavedWithoutAProbe(t *testing.T) {
	t.Chdir(tempdir.New(t))

	running := appconfig.Datasource{
		Dialect: "postgres", Name: "qubitdesk", Host: "127.0.0.1", Port: "1",
		User: "qubitdesk", Password: "a-password", SSLMode: "disable",
	}
	h := NewSettingsHandler(nil, NewAuthorizer(false), nil, "postgres", appconfig.Telemetry{}, "test", nil, nil).
		WithRunningConnection(running)

	if _, err := h.SaveDatasource(datasourceRequest(t, `{"dialect":"postgres","name":"qubitdesk",`+
		`"host":"127.0.0.1","port":"1","user":"qubitdesk","sslMode":"disable"}`)); err != nil {
		t.Fatalf("saving the connection in use unchanged was refused: %v", err)
	}

	if _, err := os.Stat(appconfig.DatasourceFile); err != nil {
		t.Errorf("the connection in use was not written: %v", err)
	}
}

func datasourceRequest(t *testing.T, body string) *gofr.Context {
	t.Helper()

	r := httptest.NewRequest(http.MethodPut, "/api/v1/settings/datasource", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")

	return &gofr.Context{
		Context:   context.Background(),
		Request:   gofrHTTP.NewRequest(r),
		Container: &container.Container{Logger: logging.NewMockLogger(logging.ERROR)},
	}
}
