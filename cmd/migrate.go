package main

import (
	"database/sql"
	"strconv"

	"gofr.dev/pkg/gofr/config"
	"gofr.dev/pkg/gofr/container"
)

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
