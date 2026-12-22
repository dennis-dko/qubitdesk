package rest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	gofrHTTP "gofr.dev/pkg/gofr/http"
	"gofr.dev/pkg/gofr/logging"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/restart"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// directoryRuns stands in for the directory synchronisation: a run is under way
// or it is not, and it counts how often the runs were held off and let go. Held
// off, it holds no second time, as the lock it stands in for does not.
type directoryRuns struct {
	underWay bool
	held     atomic.Int32
	letGo    atomic.Int32
}

func (r *directoryRuns) HoldOff() (func(), bool) {
	if r.underWay || r.held.Load() > r.letGo.Load() {
		return nil, false
	}

	r.held.Add(1)

	return func() { r.letGo.Add(1) }, true
}

// restartFor builds the handler over a SQLite database in its own folder, with
// the process replaced by a stand-in that reports each call and then fails.
func restartFor(t *testing.T, runs *directoryRuns) (*RestartHandler, chan struct{}) {
	t.Helper()
	t.Chdir(tempdir.New(t))

	running := appconfig.Datasource{Dialect: "sqlite", Name: "qubitdesk"}
	h := NewRestartHandler(nil, NewAuthorizer(false), appconfig.Config{}, running, false, appconfig.Telemetry{}).
		WithDirectorySync(runs)

	replaced := make(chan struct{}, 4)
	h.replace = func() error {
		replaced <- struct{}{}

		return errors.New("a stand-in for replacing the process")
	}

	return h, replaced
}

func pressRestart(h *RestartHandler) (any, error) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/settings/restart", nil)

	return h.Restart(&gofr.Context{
		Context:   context.Background(),
		Request:   gofrHTTP.NewRequest(r),
		Container: &container.Container{Logger: logging.NewMockLogger(logging.FATAL)},
	})
}

// A restart is refused while a directory synchronisation is under way, rather
// than replacing the process wherever the run has got to.
//
// The accounts a run has purged stay purged - each purge is its own transaction
// - while the lines naming them and the record of the run are written only once
// the run returns. A restart that cut it off left those accounts gone and named
// nowhere, which is the one record a deletion of people's hours has.
func TestARestartIsRefusedWhileADirectoryRunIsUnderWay(t *testing.T) {
	if !restart.Supported() {
		t.Skip("this platform cannot restart, so a restart is refused before the directory is asked")
	}

	h, replaced := restartFor(t, &directoryRuns{underWay: true})

	_, err := pressRestart(h)

	var coded interface {
		StatusCode() int
		Response() map[string]any
	}

	if !errors.As(err, &coded) || coded.Response()["code"] != "restartDuringSync" || coded.StatusCode() != http.StatusConflict {
		t.Fatalf("a restart during a directory run was answered %v, want %d restartDuringSync", err, http.StatusConflict)
	}

	select {
	case <-replaced:
		t.Error("the process was replaced under a directory run")
	case <-time.After(3 * restartGrace):
	}
}

// A restart holds the runs off until the process is gone, and lets them go
// again when replacing it fails - or the directory would refuse every run as
// already running for as long as this process lives. A restart the platform
// refuses holds nothing.
func TestARestartLetsTheRunsGoWhenItDoesNotHappen(t *testing.T) {
	runs := &directoryRuns{}
	h, replaced := restartFor(t, runs)

	_, err := pressRestart(h)

	if !restart.Supported() {
		if err == nil {
			t.Fatal("a restart on a platform that cannot restart was answered as going ahead")
		}

		if runs.held.Load() != 0 {
			t.Errorf("a restart the platform refused held the directory's runs off %d time(s)", runs.held.Load())
		}

		return
	}

	if err != nil {
		t.Fatalf("a restart with no directory run under way was refused: %v", err)
	}

	select {
	case <-replaced:
	case <-time.After(5 * time.Second):
		t.Fatal("the process was never replaced")
	}

	deadline := time.Now().Add(5 * time.Second)
	for runs.letGo.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if runs.held.Load() != 1 || runs.letGo.Load() != 1 {
		t.Errorf("the runs were held off %d time(s) and let go %d time(s) after replacing the process failed, "+
			"want once each", runs.held.Load(), runs.letGo.Load())
	}
}

// A second press while a restart is on its way is answered as the first was.
//
// The restart holds the directory's runs off from the first press on, so a
// second press that asked the directory again heard of a run under way that
// was only the restart's own hold, and told whoever pressed it that a
// synchronisation was running when none was.
func TestASecondPressDuringARestartIsAnsweredAsTheFirstWas(t *testing.T) {
	if !restart.Supported() {
		t.Skip("this platform cannot restart, so a restart is refused before the directory is asked")
	}

	runs := &directoryRuns{}
	h, replaced := restartFor(t, runs)

	if _, err := pressRestart(h); err != nil {
		t.Fatalf("the first press was refused: %v", err)
	}

	if _, err := pressRestart(h); err != nil {
		t.Errorf("a second press while the first was on its way was answered %v, want it answered as restarting", err)
	}

	select {
	case <-replaced:
	case <-time.After(5 * time.Second):
		t.Fatal("the process was never replaced")
	}

	select {
	case <-replaced:
		t.Error("two presses replaced the process twice")
	case <-time.After(3 * restartGrace):
	}

	if runs.held.Load() != 1 {
		t.Errorf("two presses held the directory's runs off %d time(s), want once", runs.held.Load())
	}
}

// Presses at once while a directory run is under way are all refused: none of
// them hears another's decision, which is a refusal too, as a restart on its
// way.
func TestPressesAtOnceDuringADirectoryRunAreAllRefused(t *testing.T) {
	if !restart.Supported() {
		t.Skip("this platform cannot restart, so a restart is refused before the directory is asked")
	}

	h, replaced := restartFor(t, &directoryRuns{underWay: true})

	// One press first, so the database the check before a restart opens is
	// there before the others open it at once.
	if _, err := pressRestart(h); err == nil {
		t.Fatal("a press during a directory run was answered as restarting")
	}

	const presses = 64

	answers := make(chan error, presses)
	start := make(chan struct{})

	for range presses {
		go func() {
			<-start

			_, err := pressRestart(h)
			answers <- err
		}()
	}

	close(start)

	for range presses {
		var coded interface{ Response() map[string]any }

		if err := <-answers; !errors.As(err, &coded) || coded.Response()["code"] != "restartDuringSync" {
			t.Errorf("a press during a directory run, among others at once, was answered %v", err)
		}
	}

	select {
	case <-replaced:
		t.Error("the process was replaced under a directory run")
	case <-time.After(2 * restartGrace):
	}
}
