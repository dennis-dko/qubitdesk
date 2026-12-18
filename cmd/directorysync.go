package main

import (
	"context"

	"gofr.dev/pkg/gofr"

	appservice "github.com/dennis-dko/qubitdesk/internal/application/v1/service"
)

// synchroniser is as much of the directory synchronisation as its schedule uses.
type synchroniser interface {
	Sync(ctx context.Context) (*appservice.SyncReport, error)
}

// scheduledSync is the job the directory schedule runs.
//
// It runs on the job's own context, and that is what ends it when the process
// is told to stop: GoFr cancels the context of every job still running as its
// shutdown begins, and closes the database only once the job has returned or
// the grace period is over. So a run still going at a stop ends at its next
// call to the database, and the report it hands back says what it did. A run
// that went on instead would delete until the database was closed under it,
// and the lines naming what it had removed - the only record of a deletion -
// would race the end of the process. That is GoFr's behaviour rather than this
// code's, so TestGoFrEndsAScheduledJobWhenItShutsDown asks GoFr for it.
//
// What each run came to is counted in runs as well. GoFr counts a job as a
// success whenever it returns, and a run refused by a guard or cut off from the
// directory returns like one that worked - and nobody presses the button for a
// scheduled run, so nobody sees the refusal the screen would have shown.
func scheduledSync(directory synchroniser, runs appservice.Recorder) gofr.CronFunc {
	return func(ctx *gofr.Context) {
		report, err := directory.Sync(ctx)

		// What it did, before whether it finished. A run that removed three
		// accounts and then lost the database used to log "directory sync
		// failed" and nothing else - three people gone, and no line naming
		// them. The deletions and the changes of access are logged from the
		// report whichever way the run ended, in the report's own words.
		for _, removed := range report.Removals() {
			ctx.Logger.Warn(removed)
		}

		for _, changed := range report.AccessChanges() {
			ctx.Logger.Warn(changed)
		}

		if err != nil {
			ctx.Logger.Errorf("directory sync failed: %v", err)
			countRun(ctx, runs, appservice.DirectoryRunFailed)

			return
		}

		if report.Aborted != "" {
			ctx.Logger.Warnf("directory sync refused: %s", report.Aborted)
			countRun(ctx, runs, appservice.DirectoryRunRefused)

			return
		}

		if len(report.Created) > 0 {
			ctx.Logger.Infof("directory sync added %d account(s)", len(report.Created))
		}

		countRun(ctx, runs, appservice.DirectoryRunCompleted)
	}
}

// countRun records what a scheduled run came to, where there is anything to
// record it in.
func countRun(ctx context.Context, runs appservice.Recorder, outcome string) {
	if runs != nil {
		runs.IncrementCounter(ctx, appservice.MetricDirectoryRuns, "outcome", outcome)
	}
}
