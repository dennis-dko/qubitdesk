package main

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// A restore that failed promises the installer at the next start, and that is
// only true once the saved connection is gone. Where it could not be removed the
// next start opens the database the backup was for, so the answer has to say
// that and why, rather than promise the installer over a removal nobody checked.
func TestARestoreThatFailedSaysWhetherTheInstallerComesBack(t *testing.T) {
	failed := errors.New("the passphrase does not open this backup")
	comesBack := "the installer is served again at the next start"

	for name, removal := range map[string]error{
		"removed":      nil,
		"already gone": fs.ErrNotExist,
		"still there":  errors.New("the process cannot access the file"),
	} {
		t.Run(name, func(t *testing.T) {
			err := restoreFailed(failed, func(string) error { return removal })

			if !errors.Is(err, failed) {
				t.Errorf("the answer %q lost why the restore failed", err)
			}

			promised := strings.Contains(err.Error(), comesBack)
			if want := removal == nil || errors.Is(removal, fs.ErrNotExist); promised != want {
				t.Errorf("with the removal answering %v the answer reads %q", removal, err)
			}

			if removal != nil && !errors.Is(removal, fs.ErrNotExist) && !strings.Contains(err.Error(), removal.Error()) {
				t.Errorf("the answer %q does not say why the connection is still there", err)
			}
		})
	}
}
