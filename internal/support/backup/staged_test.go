package backup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// A backup staged by a process that did not live to name it is a whole sealed
// backup that nothing lists and nothing would ever remove, so the next backup
// kept in the folder takes it away - but only one too old to be a backup still
// being written, which takes seconds.
func TestAStagedBackupADeadProcessLeftGoesWithTheNextOne(t *testing.T) {
	folder := filepath.Join(tempdir.New(t), "backups")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}

	left := filepath.Join(folder, ".staging-1234567")
	if err := os.WriteFile(left, []byte("half a sealed backup"), 0o600); err != nil {
		t.Fatal(err)
	}

	stale := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(left, stale, stale); err != nil {
		t.Fatal(err)
	}

	writing := filepath.Join(folder, ".staging-7654321")
	if err := os.WriteFile(writing, []byte("being written"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := NewDirectory(folder).Keep(Name(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)), []byte("sealed")); err != nil {
		t.Fatalf("keep: %v", err)
	}

	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the staged backup a dead process left two hours ago is still in the folder: %v", err)
	}

	if _, err := os.Stat(writing); err != nil {
		t.Errorf("a staged backup young enough to be still being written was taken away: %v", err)
	}
}
