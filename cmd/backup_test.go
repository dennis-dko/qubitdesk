package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	"gofr.dev/pkg/gofr/logging"
)

// dueBackup answers the schedule's question the way it was told to.
type dueBackup struct {
	made bool
	err  error
}

func (b dueBackup) RunDue(context.Context, time.Time) (bool, error) { return b.made, b.err }

// lineLogger keeps every line the job writes, with its level.
type lineLogger struct {
	logging.Logger

	lines []string
}

func (l *lineLogger) Errorf(format string, args ...any) {
	l.lines = append(l.lines, "ERROR "+fmt.Sprintf(format, args...))
}

func (l *lineLogger) Infof(format string, args ...any) {
	l.lines = append(l.lines, "INFO "+fmt.Sprintf(format, args...))
}

// The scheduled backup's line says what happened to the backup, which is what
// somebody reading the log the morning after needs from it. A backup kept whose
// oldest could not be removed is in the folder, and the line that called it
// "not made" sent whoever read it to make one by hand - beside a backup that was
// there - while the cause, a folder that no longer lets anything go, went on
// filling the disk.
func TestTheScheduledBackupsLineSaysWhatHappenedToTheBackup(t *testing.T) {
	stuck := errors.New("the backup was kept, and removing the oldest past 7 failed")

	for _, run := range []struct {
		answer dueBackup
		want   string
		not    string
	}{
		{answer: dueBackup{made: true}, want: "INFO made the scheduled backup"},
		{answer: dueBackup{err: errors.New("the database did not answer")},
			want: "ERROR the scheduled backup was not made: the database did not answer"},
		{answer: dueBackup{made: true, err: stuck}, want: "ERROR made the scheduled backup, and then: " + stuck.Error(),
			not: "not made"},
	} {
		logger := &lineLogger{Logger: logging.NewMockLogger(logging.ERROR)}
		ctx := &gofr.Context{Context: context.Background(), Container: &container.Container{Logger: logger}}

		scheduledBackup(run.answer, time.Now)(ctx)

		said := strings.Join(logger.lines, "\n")
		if said != run.want || run.not != "" && strings.Contains(said, run.not) {
			t.Errorf("made %v with %v was logged as %q, want %q", run.answer.made, run.answer.err, said, run.want)
		}
	}

	logger := &lineLogger{Logger: logging.NewMockLogger(logging.ERROR)}
	scheduledBackup(dueBackup{}, time.Now)(&gofr.Context{
		Context: context.Background(), Container: &container.Container{Logger: logger},
	})

	if len(logger.lines) != 0 {
		t.Errorf("a minute the schedule does not name wrote %q", logger.lines)
	}
}
