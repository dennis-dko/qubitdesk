package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"gofr.dev/pkg/gofr"

	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/backup"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// restoreRequest is the backup the installer was given and what came with it:
// the passphrase it opens with, and what to do with secrets sealed under a
// SECRET_KEY this installation does not have - the key they came under, or leave
// them behind. Named fields rather than parameters, because the passphrase and
// the key are both strings and swapping them would compile.
type restoreRequest struct {
	file           []byte
	passphrase     string
	secretKey      string
	withoutSecrets bool
}

// restoreFailed takes the saved connection away after a restore that failed, so
// that the next start serves the installer again instead of an empty
// installation on the database the backup was for, and says so - or says that
// it could not, because then the next start opens that database.
func restoreFailed(err error, remove func(name string) error) error {
	if removal := remove(appconfig.DatasourceFile); removal != nil && !errors.Is(removal, fs.ErrNotExist) {
		return fmt.Errorf("the backup was not restored, and %s could not be removed (%v), so the next "+
			"start opens the database it names instead of serving the installer - remove it before "+
			"starting again: %w", appconfig.DatasourceFile, removal, err)
	}

	return fmt.Errorf("the backup was not restored, and the installer is served again "+
		"at the next start: %w", err)
}

// restoreBackup puts the backup the installer was given into the database the
// migrations have just made, opened with the passphrase given with it and read
// as it decompresses, so no copy of the whole installation is held in memory.
// secrets is this installation's sealer, which a backup's secrets are sealed
// again under where the key they came under was given.
func restoreBackup(
	ctx *gofr.Context,
	db sqldb.DB,
	dialect string,
	request restoreRequest,
	secrets *security.Sealer,
) error {
	schema, err := sqldb.SchemaVersion(ctx, db)
	if err != nil {
		return err
	}

	finish, err := restoredSecrets(ctx, dialect, request, secrets)
	if err != nil {
		return err
	}

	return backup.Open(request.file, request.passphrase, func(content io.Reader) error {
		summary, err := sqldb.Restore(ctx, db, dialect, schema, content, finish)
		if err != nil {
			return err
		}

		ctx.Logger.Infof("restored the backup %s: %d rows in %d tables",
			summary.Header.Describe(), summary.Rows, summary.Tables)

		return nil
	})
}

// restoredSecrets is the restore's last step for secrets this installation's key
// cannot open: sealed again under it with the key they came under, or left
// behind. Nil where the installer was given neither, because they open as they
// are - or there are none.
func restoredSecrets(
	ctx *gofr.Context,
	dialect string,
	request restoreRequest,
	secrets *security.Sealer,
) (func(context.Context, sqldb.DB) error, error) {
	switch {
	case request.secretKey != "":
		from, err := security.NewSealer(request.secretKey)
		if err != nil {
			return nil, fmt.Errorf("the SECRET_KEY given for the backup cannot be used: %w", err)
		}

		return func(c context.Context, db sqldb.DB) error {
			sealed, err := sqldb.RekeyStoredSecrets(c, db, dialect, from, secrets)
			if err == nil {
				ctx.Logger.Infof("sealed %d of the backup's secrets again under this installation's key", sealed)
			}

			return err
		}, nil
	case request.withoutSecrets:
		return func(c context.Context, db sqldb.DB) error {
			left, err := sqldb.LeaveStoredSecretsBehind(c, db, dialect)
			if err == nil {
				ctx.Logger.Warnf("left %d of the backup's secrets behind: second factors are set up again, "+
					"and the directory password and a sign-in provider's client secret entered again", left)
			}

			return err
		}, nil
	}

	return nil, nil
}
