package main

import (
	"database/sql"
	"fmt"
	"io"
	"strconv"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/config"
	"gofr.dev/pkg/gofr/container"
	"gofr.dev/pkg/gofr/logging"
	gofrmigration "gofr.dev/pkg/gofr/migration"
)

// migrate runs the migrations as app.Migrate does, except that whatever ends the
// process there says so on the real console first.
//
// GoFr answers what it cannot get past - a table of its own it may not make, a lock it
// cannot have, a step that failed - with a Fatal, and a Fatal goes through the pipe the
// log viewer reads, which nobody drains once the process is gone; see the logsink
// package. So GoFr is handed a container holding the application's database and a logger
// that says a Fatal on the console before it passes it on.
//
// A panic is not caught, as app.Migrate catches one: the application would go on to
// start on the half of its schema that was there.
func migrate(app *gofr.App, all map[int64]gofrmigration.Migrate, console io.Writer) {
	gofrmigration.Run(sayingWhy(all, console), &container.Container{
		Logger: fatalSayer{Logger: app.Logger(), console: console},
		SQL:    app.GetSQL(),
	})
}

// fatalSayer is GoFr's logger, saying a Fatal on the console before the process ends on it.
type fatalSayer struct {
	logging.Logger
	console io.Writer
}

// Fatalf says why the start ends here, and lets GoFr end it. It is the one way the
// migrations have of ending the process.
func (s fatalSayer) Fatalf(format string, args ...any) {
	// Best effort, like every line to a console: there is nowhere further to
	// report a console that will not take one.
	_, _ = fmt.Fprintf(s.console, "cannot start: "+format+"\n", args...)

	s.Logger.Fatalf(format, args...)
}

// connectionPool is what GoFr's connection says and takes about its pool, being a
// *sql.DB with more around it.
type connectionPool interface {
	Stats() sql.DBStats
	SetMaxOpenConns(limit int)
	SetMaxIdleConns(limit int)
}

// overOneConnection runs the migrations on a pool of a single connection where the
// database is a SQLite file, and gives the pool its limits back afterwards.
//
// GoFr refreshes the lock it migrates under every five seconds, over a connection
// of its own, and ends the process when that fails. On SQLite that is a second
// writer on the file the steps are writing to, and a first start that took longer
// than those five seconds - a slow disk is enough - could end over either way the
// two met. The refresh waits by looking again every tenth of a second, while the
// steps follow each other within a fraction of that, so it could look for all of
// sqliteBusyTimeout and never find the file free. Or it wrote between what a step
// had read and what that step then wrote, which SQLite refuses the step at once.
// Over one connection they take turns: the refresh waits for the connection, which
// the pool hands to whoever is waiting as soon as a step has ended.
//
// A step runs over the connection its transaction holds, so none of them needs a
// second one.
func overOneConnection(db container.DB, settings config.Config, run func()) {
	pool, ok := db.(connectionPool)
	if !ok || db.Dialect() != "sqlite" {
		run()

		return
	}

	open := pool.Stats().MaxOpenConnections

	pool.SetMaxOpenConns(1)
	run()
	pool.SetMaxOpenConns(open)
	// Said again, because the limit of one lowered it and lifting that does not
	// raise it.
	pool.SetMaxIdleConns(idleConnections(settings))
}

// idleConnections is how many connections the pool keeps while nobody uses them,
// read as GoFr reads it: what is not a number is its default of two.
func idleConnections(settings config.Config) int {
	limit, err := strconv.Atoi(settings.Get("DB_MAX_IDLE_CONNECTION"))
	if err != nil {
		return 2
	}

	return limit
}

// sayingWhy hands each migration to GoFr unchanged, except that one which fails
// says what was wrong on the real console.
//
// GoFr rolls it back and ends the process with a Fatal that names the migration and
// not the reason, which is a line of its own before it, through the pipe the log
// viewer reads: measured, a start on a database already holding a table of the same
// name exited 1 with an empty log in one of its first two runs. A migration is this
// application's own, so it says why itself, while GoFr still has the rollback to do.
func sayingWhy(all map[int64]gofrmigration.Migrate, console io.Writer) map[int64]gofrmigration.Migrate {
	said := make(map[int64]gofrmigration.Migrate, len(all))

	for version, step := range all {
		up := step.UP

		step.UP = func(d gofrmigration.Datasource) error {
			err := up(d)
			if err != nil {
				// Best effort, like every line to a console: there is nowhere
				// further to report a console that will not take one.
				_, _ = fmt.Fprintf(console, "cannot start: migration %d could not be applied: %v\n",
					version, err)
			}

			return err
		}

		said[version] = step
	}

	return said
}
