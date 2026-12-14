package config_test

import (
	"testing"

	"github.com/dennis-dko/timepulse/internal/infrastructure/config"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// A connection is read back the way the driver will read it, and refused only
// where that differs from what was typed.
//
// Measured against a PostgreSQL server that asks for the password, through GoFr
// v1.65.0 itself: an empty password, a space, a backslash, a leading quote and a
// name with a space all arrived as typed, while 'secret' and two\ words were
// refused by the server, which had been given secret and two words. MySQL splits a
// user at its colon, cuts a database's name at a question mark and dials
// "[::1:3306]:3306" for "::1".
func TestAConnectionIsReadBackTheWayTheDriverReadsIt(t *testing.T) {
	postgres := func(user, password, name string) config.Datasource {
		return config.Datasource{Dialect: "postgres", Host: "db", User: user, Password: password, Name: name}
	}

	mysql := func(user, password, host, name string) config.Datasource {
		return config.Datasource{Dialect: "mysql", Host: host, User: user, Password: password, Name: name}
	}

	for _, c := range []struct {
		what string
		ds   config.Datasource
		code string
	}{
		{"an ordinary PostgreSQL connection", postgres("timepulse", "secret", "timepulse"), ""},
		{"a PostgreSQL password with an equals sign", postgres("timepulse", "pa=ss", "timepulse"), ""},
		{"a PostgreSQL password with a quote inside", postgres("timepulse", "it's", "timepulse"), ""},
		{"no PostgreSQL password", postgres("postgres", "", "timepulse"), ""},
		{"a PostgreSQL password with a space", postgres("timepulse", "two words", "timepulse"), ""},
		{"a PostgreSQL password with a backslash", postgres("timepulse", `back\slash`, "timepulse"), ""},
		{"a PostgreSQL password opening with a quote", postgres("timepulse", "'quoted", "timepulse"), ""},
		{"a PostgreSQL password carrying a setting", postgres("timepulse", "x sslmode=require", "timepulse"), ""},
		{"a PostgreSQL database name with a space", postgres("timepulse", "secret", "time sheets"), ""},
		{"a PostgreSQL password quoted by hand", postgres("timepulse", "'secret'", "timepulse"), "postgresMisread"},
		{"a PostgreSQL password escaping a space by hand", postgres("timepulse", `two\ words`, "timepulse"), "postgresMisread"},
		{"a PostgreSQL password escaping a backslash by hand", postgres("timepulse", `back\\slash`, "timepulse"), "postgresMisread"},
		{"a PostgreSQL user quoted by hand", postgres("'timepulse'", "secret", "timepulse"), "postgresMisread"},
		{"a PostgreSQL database name escaping a space by hand", postgres("timepulse", "secret", `time\ sheets`), "postgresMisread"},
		{"an ordinary MySQL connection", mysql("timepulse", "secret", "db", "timepulse"), ""},
		{"a MySQL password of every awkward kind", mysql("timepulse", `p@ss:w/rd?)\ x`, "db", "timepulse"), ""},
		{"no MySQL password", mysql("timepulse", "", "db", "timepulse"), ""},
		{"a bracketed IPv6 address for MySQL", mysql("timepulse", "secret", "[::1]", "timepulse"), ""},
		{"a bare IPv6 address for MySQL", mysql("timepulse", "secret", "::1", "timepulse"), "mysqlMisread"},
		{"a MySQL user with a colon", mysql("ti:me", "secret", "db", "timepulse"), "mysqlMisread"},
		{"a MySQL database name with a question mark", mysql("timepulse", "secret", "db", "time?rec"), "mysqlMisread"},
		{"SQLite", config.Datasource{Dialect: "sqlite", Name: "timepulse"}, ""},
	} {
		err := config.Misreading(c.ds)

		got := ""
		if detail, ours := apperror.Detail(err); ours {
			got = detail.Code
		} else if err != nil {
			got = "an uncoded " + err.Error()
		}

		if got != c.code {
			t.Errorf("%s: got %q, want %q", c.what, got, c.code)
		}
	}
}

// Where the environment rather than what was typed decides, the driver is left to
// say so.
//
// lib/pq refuses a handful of PG* variables, and the real connection fails on them
// with words naming the variable, so calling what was typed misread would send
// somebody to look at their password.
func TestTheEnvironmentIsNotBlamedOnWhatWasTyped(t *testing.T) {
	quotedByHand := config.Datasource{Dialect: "postgres", Host: "db", User: "timepulse", Password: "'secret'", Name: "timepulse"}

	if err := config.Misreading(quotedByHand); err == nil {
		t.Fatal("this case starts from a password quoted by hand being refused, and it was not")
	}

	t.Setenv("PGGSSENCMODE", "disable")

	if err := config.Misreading(quotedByHand); err != nil {
		t.Errorf("the connection was called misread: %v", err)
	}
}
