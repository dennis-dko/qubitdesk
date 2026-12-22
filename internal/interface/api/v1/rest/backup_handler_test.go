package rest

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	"gofr.dev/pkg/gofr/logging"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/backup"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// keepOne is a settings store whose backup plan keeps one backup.
type keepOne struct{}

func (keepOne) Get(_ context.Context, key string) (string, error) {
	if key == model.SettingBackupPlan {
		return `{"keep":1}`, nil
	}

	return "", nil
}

func (k keepOne) Lookup(ctx context.Context, key string) (string, bool, error) {
	value, err := k.Get(ctx, key)

	return value, value != "", err
}

func (keepOne) Set(context.Context, string, string) error { return nil }

func (keepOne) Delete(context.Context, string) error { return nil }

func (keepOne) GetAll(context.Context) (map[string]string, error) { return map[string]string{}, nil }

// lockedFolder keeps backups as the directory on disk does and lets none go.
type lockedFolder struct{ backup.Directory }

func (lockedFolder) Remove(string) error { return errors.New("the process cannot access the file") }

// A backup made by hand whose oldest could not be removed is answered as the
// backup it is, so the card lists it and downloads it, and the folder that would
// not let the oldest go is written to the log. It was answered as an internal
// error: the card said the backup had failed beside a backup in the folder, left
// its list as it was, and did not download it - and whoever pressed again made
// another one the folder could not make room for either.
func TestABackupMadeByHandWhoseOldestCannotGoIsAnsweredAsMade(t *testing.T) {
	clock := time.Date(2026, 11, 19, 2, 0, 0, 0, time.UTC)
	dump := func(_ context.Context, w io.Writer) (int64, error) {
		_, err := io.WriteString(w, `{"format":"qubitdesk-backup"}`+"\n")

		return 1, err
	}

	backups := service.NewBackupService(keepOne{}, dump,
		lockedFolder{backup.NewDirectory(filepath.Join(tempdir.New(t), "backups"))}, "the server's own passphrase",
		func(context.Context) *time.Location { return time.UTC }).
		WithClock(func() time.Time { return clock })

	h := NewBackupHandler(backups, NewAuthorizer(false))
	logger := &recordingLogger{Logger: logging.NewMockLogger(logging.ERROR)}
	c := &gofr.Context{Context: context.Background(), Container: &container.Container{Logger: logger}}

	if _, err := h.Make(c); err != nil {
		t.Fatalf("the first backup, with nothing to remove yet: %v", err)
	}

	clock = clock.Add(24 * time.Hour)

	answer, err := h.Make(c)
	if err != nil {
		t.Fatalf("a backup that was kept was answered with %v", err)
	}

	if made, isBackup := answer.(BackupResponse); !isBackup || made.Name != backup.Name(clock) {
		t.Errorf("the answer was %#v, want the backup made at %v", answer, clock)
	}

	if len(logger.errors) != 1 || !strings.Contains(logger.errors[0], "the process cannot access the file") {
		t.Errorf("the folder that kept the oldest was logged as %q", logger.errors)
	}
}
