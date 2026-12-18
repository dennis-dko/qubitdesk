package main

import (
	"context"
	"time"

	"gofr.dev/pkg/gofr"
)

// backupRunner is as much of the backup service as its schedule uses.
type backupRunner interface {
	RunDue(ctx context.Context, at time.Time) (bool, error)
}

// scheduledBackup is the job that makes the backups on the plan saved on their
// card. It is asked every minute rather than handed to the scheduler, because
// the scheduler takes its jobs once, at the start, and a schedule saved on the
// card has to apply without a restart.
//
// Its line says what happened to the backup before what went wrong after it: a
// backup kept whose oldest could not be removed was logged as "not made", which
// sends whoever reads the log to make one by hand beside one that is there.
func scheduledBackup(backups backupRunner, now func() time.Time) gofr.CronFunc {
	return func(ctx *gofr.Context) {
		made, err := backups.RunDue(ctx, now())

		switch {
		case err != nil && made:
			ctx.Logger.Errorf("made the scheduled backup, and then: %v", err)
		case err != nil:
			ctx.Logger.Errorf("the scheduled backup was not made: %v", err)
		case made:
			ctx.Logger.Infof("made the scheduled backup")
		}
	}
}
