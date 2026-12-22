package main

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gofr.dev/pkg/gofr/config"
	"gofr.dev/pkg/gofr/container"
	gofrmigration "gofr.dev/pkg/gofr/migration"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// held is how long a step of these chains keeps the file: longer than a waiting
// writer sleeps between two looks at it, so that finding it free by chance is not
// how a write gets through.
const held = 150 * time.Millisecond

// sqliteContainer is GoFr's container on a new SQLite file, set up as main sets
// one up, and what it was made with.
func sqliteContainer(t *testing.T, settings map[string]string) (*container.Container, config.Config) {
	t.Helper()

	makeSQLiteWait()

	settings["DB_DIALECT"] = "sqlite"
	settings["DB_NAME"] = filepath.Join(tempdir.New(t), "chain")

	conf := config.NewMockConfig(settings)
	c := container.NewContainer(conf)
	t.Cleanup(func() { _ = c.Close() })

	var mode string
	if err := c.SQL.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		t.Fatal(err)
	}

	if _, err := c.SQL.Exec("CREATE TABLE turns (step INTEGER)"); err != nil {
		t.Fatal(err)
	}

	return c, conf
}

// GoFr writes beside the chain it is running: every five seconds it refreshes the
// lock it migrates under, and it ends the process when that fails. On SQLite the
// write needs the file the steps are writing to, so it has to get its turn between
// two of them however closely they follow each other.
func TestAWriteBesideTheMigrationsGetsItsTurnBetweenTwoSteps(t *testing.T) {
	c, conf := sqliteContainer(t, map[string]string{})

	beside := make(chan error, 1)
	step := func(d gofrmigration.Datasource) error {
		_, err := d.SQL.Exec("INSERT INTO turns (step) VALUES (1)")

		time.Sleep(held)

		return err
	}

	waiting := true

	overOneConnection(c.SQL, conf, func() {
		gofrmigration.Run(map[int64]gofrmigration.Migrate{
			1: {UP: func(d gofrmigration.Datasource) error {
				go func() {
					_, err := c.SQL.Exec("INSERT INTO turns (step) VALUES (0)")
					beside <- err
				}()

				return step(d)
			}},
			2: {UP: step},
			3: {UP: func(gofrmigration.Datasource) error {
				waiting = len(beside) == 0

				return nil
			}},
		}, c)
	})

	if waiting {
		t.Error("a write begun during step 1 was still waiting as step 3 began")
	}

	if err := <-beside; err != nil {
		t.Errorf("the write beside the migrations was refused: %v", err)
	}
}

// The other way round the step is the one refused, and with it the start: SQLite
// takes no write from a transaction that has read once somebody else has written
// since, and does not let it wait either. The step is a transaction begun here
// rather than GoFr's, which ends the process over what it cannot commit.
func TestAWriteBesideTheMigrationsDoesNotLandInTheMiddleOfAStep(t *testing.T) {
	c, conf := sqliteContainer(t, map[string]string{})

	beside := make(chan error, 1)

	overOneConnection(c.SQL, conf, func() {
		tx, err := c.SQL.Begin()
		if err != nil {
			t.Error(err)

			return
		}

		defer func() { _ = tx.Rollback() }()

		var before int
		if err := tx.QueryRow("SELECT COUNT(*) FROM turns").Scan(&before); err != nil {
			t.Error(err)
		}

		go func() {
			_, err := c.SQL.Exec("INSERT INTO turns (step) VALUES (0)")
			beside <- err
		}()

		time.Sleep(held)

		if _, err := tx.Exec("INSERT INTO turns (step) VALUES (1)"); err != nil {
			t.Errorf("the step was refused what it wrote after reading: %v", err)
		}
	})

	if err := <-beside; err != nil {
		t.Errorf("the write beside the migrations was refused: %v", err)
	}
}

// The limits an operator gave the pool are the application's once the chain is
// through, both of them: a limit on the open connections lowers the one on the
// idle ones, and lifting it again does not raise that.
func TestThePoolHasItsLimitsBackAfterTheMigrations(t *testing.T) {
	c, conf := sqliteContainer(t, map[string]string{
		"DB_MAX_IDLE_CONNECTION": "3",
		"DB_MAX_OPEN_CONNECTION": "7",
	})

	pool, ok := c.SQL.(interface {
		Stats() sql.DBStats
		Conn(ctx context.Context) (*sql.Conn, error)
	})
	if !ok {
		t.Fatalf("GoFr's %T says nothing about its pool", c.SQL)
	}

	during := 0

	overOneConnection(c.SQL, conf, func() { during = pool.Stats().MaxOpenConnections })

	if during != 1 {
		t.Errorf("the migrations ran on a pool of %d connections; want 1", during)
	}

	if open := pool.Stats().MaxOpenConnections; open != 7 {
		t.Errorf("afterwards the pool opens up to %d connections; want the 7 it was given", open)
	}

	taken := make([]*sql.Conn, 0, 3)

	for range cap(taken) {
		conn, err := pool.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		taken = append(taken, conn)
	}

	for _, conn := range taken {
		_ = conn.Close()
	}

	if idle := pool.Stats().Idle; idle != 3 {
		t.Errorf("afterwards the pool keeps %d idle connections; want the 3 it was given", idle)
	}
}
