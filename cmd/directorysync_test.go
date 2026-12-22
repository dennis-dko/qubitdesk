package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	"gofr.dev/pkg/gofr/logging"
	"gofr.dev/pkg/gofr/testutil"

	appservice "github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// slowRun has removed one account and works on until it is told to stop, which
// is how a run over a large directory looks to a process stopping under it.
type slowRun struct{}

func (slowRun) Sync(ctx context.Context) (*appservice.SyncReport, error) {
	report := &appservice.SyncReport{Deleted: []appservice.SyncCandidate{
		{Email: "left@example.com", Tickets: 3},
	}}

	<-ctx.Done()

	return report, ctx.Err()
}

// A scheduled run stops when its job is told to stop, and says what it removed
// before it does.
//
// GoFr tells a job to stop by cancelling the job's context when the process
// shuts down - TestGoFrEndsAScheduledJobWhenItShutsDown holds that - so this
// holds the other half: the run is the job's context's, and the report is
// logged whichever way the run ended. A run that went on after the stop
// deleted until the database was closed under it, and the lines naming what it
// had removed - the only record of a deletion - raced the end of the process.
func TestAScheduledRunStopsWithTheProcessAndSaysWhatItRemoved(t *testing.T) {
	stopping, stop := context.WithCancel(context.Background())
	defer stop()

	out := testutil.StdoutOutputForFunc(func() {
		ctx := &gofr.Context{
			Context:   stopping,
			Container: &container.Container{Logger: logging.NewMockLogger(logging.INFO)},
		}

		finished := make(chan struct{})

		go func() {
			defer close(finished)

			scheduledSync(slowRun{}, nil)(ctx)
		}()

		stop()

		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("the scheduled run went on after the process was told to stop")
		}
	})

	if !strings.Contains(out, `directory sync removed "left@example.com"`) {
		t.Errorf("the run that was stopped did not say whom it had removed: %q", out)
	}
}

// GoFr tells a scheduled job still running that the process is stopping, and
// leaves it the database until it has returned.
//
// scheduledSync relies on both and does nothing of its own about either, so
// they are asked of GoFr itself rather than assumed. The first is recent: up to
// v1.63.1 a job's context was one nothing cancelled, and the directory run
// carried a hook on the process's signals to make up for it.
func TestGoFrEndsAScheduledJobWhenItShutsDown(t *testing.T) {
	// No configuration file, so the database is the one named here.
	t.Chdir(tempdir.New(t))
	t.Setenv("DB_DIALECT", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(tempdir.New(t), "probe"))

	app := gofr.New()

	var first sync.Once

	running := make(chan struct{})
	afterTheStop := make(chan error, 1)

	app.AddCronJob("* * * * * *", "probe", func(ctx *gofr.Context) {
		mine := false
		first.Do(func() { mine = true })

		if !mine {
			return
		}

		close(running)
		<-ctx.Done()

		// Its next statement comes a moment after the stop, as a run's does when
		// the stop arrives in the middle of its work - long enough for a shutdown
		// that did not wait to have closed the database by then.
		time.Sleep(200 * time.Millisecond)

		_, err := ctx.SQL.ExecContext(context.Background(), "SELECT 1")
		afterTheStop <- err
	})

	select {
	case <-running:
	case <-time.After(5 * time.Second):
		t.Fatal("the scheduled job never started")
	}

	deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	shutDown := make(chan error, 1)

	go func() { shutDown <- app.Shutdown(deadline) }()

	select {
	case err := <-afterTheStop:
		if err != nil {
			t.Errorf("the database was closed under a job told to stop: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("GoFr shut down without telling the scheduled job, which is still running")
	}

	if err := <-shutDown; err != nil {
		t.Errorf("the shutdown failed: %v", err)
	}
}

// fixedRun ends the way it was told to.
type fixedRun struct {
	report *appservice.SyncReport
	err    error
}

func (r fixedRun) Sync(context.Context) (*appservice.SyncReport, error) { return r.report, r.err }

// runCounter keeps the outcome of every run it is told about.
type runCounter struct{ outcomes []string }

func (c *runCounter) IncrementCounter(_ context.Context, name string, labels ...string) {
	if name == appservice.MetricDirectoryRuns {
		c.outcomes = append(c.outcomes, strings.Join(labels, "="))
	}
}

// A scheduled run says what it came to where something other than the log can
// see it.
//
// GoFr counts a job in app_cron_job_success when it returns, and a run that a
// guard refused or that lost the directory returns like one that worked - so a
// schedule that had refused every night for a month looked, on every dashboard,
// like a month of reconciliation. Nobody presses the button for a scheduled
// run, so nobody sees the refusal the screen would have shown.
func TestAScheduledRunIsCountedByWhatItCameTo(t *testing.T) {
	counter := &runCounter{}

	for _, run := range []fixedRun{
		{report: &appservice.SyncReport{Aborted: "the directory answered with nobody"}},
		{report: &appservice.SyncReport{}, err: errors.New("the directory did not answer")},
		{report: &appservice.SyncReport{}},
	} {
		testutil.StdoutOutputForFunc(func() {
			ctx := &gofr.Context{
				Context:   context.Background(),
				Container: &container.Container{Logger: logging.NewMockLogger(logging.INFO)},
			}

			scheduledSync(run, counter)(ctx)
		})
	}

	want := []string{"outcome=refused", "outcome=failed", "outcome=completed"}
	if strings.Join(counter.outcomes, " ") != strings.Join(want, " ") {
		t.Errorf("the runs were counted as %v, want %v", counter.outcomes, want)
	}
}

// A scheduled run says whose access it changed, as it says whom it removed, and
// whichever way it ended: an account taken out of use has its sessions ended,
// and the log is where somebody looks to learn why they were signed out.
func TestAScheduledRunSaysWhoseAccessItChanged(t *testing.T) {
	stopped := fixedRun{
		report: &appservice.SyncReport{
			SwitchedOff: []appservice.SyncAccount{{UserID: 4, Email: "off@example.com"}},
			SwitchedOn:  []appservice.SyncAccount{{UserID: 5, Email: "back@example.com"}},
		},
		err: errors.New("the database went away"),
	}

	out := testutil.StdoutOutputForFunc(func() {
		ctx := &gofr.Context{
			Context:   context.Background(),
			Container: &container.Container{Logger: logging.NewMockLogger(logging.INFO)},
		}

		scheduledSync(stopped, nil)(ctx)
	})

	for _, said := range []string{
		`directory sync took "off@example.com" out of use`,
		`directory sync put "back@example.com" back in use`,
	} {
		if !strings.Contains(out, said) {
			t.Errorf("a run that changed somebody's access and then stopped did not say %q: %q", said, out)
		}
	}
}
