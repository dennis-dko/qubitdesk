package rest

import (
	"strings"
	"testing"
	"unicode"

	appconfig "github.com/dennis-dko/timepulse/internal/infrastructure/config"
)

// The restart card compares the connection this process opened against the one
// stored on disk, and this is the comparison. It is worth its own test because
// the interface now believes it: the database form reports "saved" rather than
// "applied on the next start" whenever this finds nothing, so a change this
// misses is a change nobody is told to restart for.

func TestAChangedHostIsADifferentConnection(t *testing.T) {
	running := appconfig.Datasource{
		Dialect: "postgres", Host: "db.internal", Port: "5432", Name: "timepulse", User: "app",
	}

	moved := running
	moved.Host = "db2.internal"

	if connectionSummary(running) == connectionSummary(moved) {
		t.Errorf("moving the database to another host reads as no change: %q",
			connectionSummary(running))
	}
}

// Everything the form can change has to reach the summary, or the card shows
// "postgres → postgres" and calls it an explanation.
func TestEveryConnectionFieldIsVisibleInTheSummary(t *testing.T) {
	base := appconfig.Datasource{
		Dialect: "postgres", Host: "db.internal", Port: "5432",
		Name: "timepulse", User: "app", SSLMode: "require",
	}

	for _, change := range []struct {
		field string
		apply func(*appconfig.Datasource)
	}{
		{"dialect", func(d *appconfig.Datasource) { d.Dialect = "mysql"; d.Port = "3306" }},
		{"host", func(d *appconfig.Datasource) { d.Host = "elsewhere" }},
		{"port", func(d *appconfig.Datasource) { d.Port = "6432" }},
		{"name", func(d *appconfig.Datasource) { d.Name = "other" }},
		{"user", func(d *appconfig.Datasource) { d.User = "reader" }},
		{"sslMode", func(d *appconfig.Datasource) { d.SSLMode = "verify-full" }},
	} {
		t.Run(change.field, func(t *testing.T) {
			changed := base
			change.apply(&changed)

			if connectionSummary(base) == connectionSummary(changed) {
				t.Errorf("a changed %s is invisible in %q", change.field, connectionSummary(base))
			}
		})
	}
}

// A changed password waits for a restart as much as a moved host does - the
// connection is opened once, at the start - and it is listed without either
// value.
func TestAChangedPasswordWaitsForARestartWithoutBeingShown(t *testing.T) {
	running := appconfig.Datasource{
		Dialect: "postgres", Host: "db", Name: "timepulse", User: "app", Password: "old-secret",
	}

	stored := running
	stored.Password = "new-secret"

	pending := databasePending(running, stored)
	if len(pending) != 1 || pending[0].Setting != "databasePassword" {
		t.Fatalf("a changed password lists %+v, want the database password alone", pending)
	}

	if pending[0].Running != "" || pending[0].Stored != "" {
		t.Errorf("the password is on screen: %+v", pending[0])
	}

	if again := databasePending(running, running); len(again) != 0 {
		t.Errorf("the same connection lists %+v", again)
	}
}

// The password is the one thing that must not appear, which is why it is
// reported as a pending change of its own rather than through this.
func TestTheSummaryNeverCarriesThePassword(t *testing.T) {
	ds := appconfig.Datasource{
		Dialect: "postgres", Host: "db", Port: "5432",
		Name: "timepulse", User: "app", Password: "hunter2",
	}

	if strings.Contains(connectionSummary(ds), ds.Password) {
		t.Errorf("the password is on screen: %q", connectionSummary(ds))
	}
}

// A connection that leaves the port empty and one that spells out the default it
// would be given are the same connection in fact, so they have to be the same
// here. Otherwise saving an unchanged form, on an installation configured by
// environment variables that never named a port, announces a restart that would
// reconnect to exactly the same server.
func TestTheDefaultPortIsNotAChange(t *testing.T) {
	for _, dialect := range []string{"postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			unset := appconfig.Datasource{Dialect: dialect, Host: "db", Name: "timepulse"}

			explicit := unset
			explicit.Port = appconfig.DefaultPortFor(dialect, "")

			if connectionSummary(unset) != connectionSummary(explicit) {
				t.Errorf("%q and %q are the same connection",
					connectionSummary(unset), connectionSummary(explicit))
			}
		})
	}
}

// The port's rule, for the two other values the next start fills in itself: an
// SSL mode left empty is GoFr's "disable", and a SQLite name is opened with one
// .db at its end whether it carries one or not. Spelling either out is the same
// connection, and the card asked for a restart that would reopen it.
func TestASpelledOutDefaultIsNotAChange(t *testing.T) {
	for _, pair := range []struct {
		what        string
		left, right appconfig.Datasource
	}{
		{"postgres without an SSL mode and with disable",
			appconfig.Datasource{Dialect: "postgres", Host: "db", Name: "timepulse", User: "app"},
			appconfig.Datasource{Dialect: "postgres", Host: "db", Name: "timepulse", User: "app", SSLMode: "disable"}},
		{"mysql without an SSL mode and with disable",
			appconfig.Datasource{Dialect: "mysql", Host: "db", Name: "timepulse", User: "app"},
			appconfig.Datasource{Dialect: "mysql", Host: "db", Name: "timepulse", User: "app", SSLMode: "disable"}},
		{"a SQLite name with and without .db",
			appconfig.Datasource{Dialect: "sqlite", Name: "data/timepulse"},
			appconfig.Datasource{Dialect: "sqlite", Name: "data/timepulse.db"}},
	} {
		if connectionSummary(pair.left) != connectionSummary(pair.right) {
			t.Errorf("%s: %q and %q are the same connection", pair.what,
				connectionSummary(pair.left), connectionSummary(pair.right))
		}

		if pending := databasePending(pair.left, pair.right); len(pending) > 0 {
			t.Errorf("%s: a restart is asked for that would reopen the same database: %+v", pair.what, pending)
		}
	}

	if connectionSummary(appconfig.Datasource{Dialect: "sqlite", Name: "timepulse"}) ==
		connectionSummary(appconfig.Datasource{Dialect: "sqlite", Name: "timepulse-old"}) {
		t.Error("two SQLite files read as one connection")
	}
}

// A file on disk has no host, port or user, and printing empty ones would put
// "sqlite :/timepulse" on the card. It is named as the file the start opens.
func TestAFileIsDescribedByItsName(t *testing.T) {
	summary := connectionSummary(appconfig.Datasource{Dialect: "sqlite", Name: "timepulse"})

	if summary != "sqlite timepulse.db" {
		t.Errorf("a file connection reads as %q", summary)
	}
}

// The summary is shown on a screen in the reader's language and is made of the
// connection's own values, so a word joining them is English on a German card -
// "as", once. Nothing but punctuation may be left once the values are taken out.
func TestTheConnectionSummaryIsMadeOfTheConnectionAlone(t *testing.T) {
	ds := appconfig.Datasource{
		Dialect: "postgres", Host: "db.internal", Port: "5433", Name: "hours", User: "keeper",
		SSLMode: "require",
	}

	rest := connectionSummary(ds)
	for _, value := range []string{ds.Dialect, ds.Host, ds.Port, ds.Name, ds.User, ds.SSLMode} {
		rest = strings.Replace(rest, value, "", 1)
	}

	if strings.IndexFunc(rest, unicode.IsLetter) >= 0 {
		t.Errorf("the summary %q carries words of its own: %q", connectionSummary(ds), strings.TrimSpace(rest))
	}
}
