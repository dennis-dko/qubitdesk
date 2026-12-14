package config

import (
	"context"
	"testing"

	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// Up to v0.4.63 a PostgreSQL connection reached another database than it names
// where a value took the name for itself - an empty password, or one ending in a
// backslash - and then the one PGDATABASE names, or the one named after the
// account. Every other connection reached the database it names, and is answered
// without anything being opened.
//
// Not parallel, because two cases set PGDATABASE.
func TestAConnectionReachedAnotherDatabaseOnlyWhereAValueTookItsName(t *testing.T) {
	cases := []struct {
		name       string
		ds         Datasource
		pgDatabase string
		reached    string
	}{
		{"an empty password", Datasource{Dialect: "postgres", User: "timepulse", Name: "timesheets"}, "", "timepulse"},
		{"the dialect in capitals", Datasource{Dialect: "Postgres", User: "timepulse", Name: "timesheets"}, "", "timepulse"},
		{"a password", Datasource{Dialect: "postgres", User: "timepulse", Password: "secret", Name: "timesheets"}, "", ""},
		{"a password ending in a backslash", Datasource{Dialect: "postgres", User: "timepulse", Password: `secret\`, Name: "timesheets"}, "", "timepulse"},
		{"the database named after the account", Datasource{Dialect: "postgres", User: "timepulse", Name: "timepulse"}, "", ""},
		{"MySQL", Datasource{Dialect: "mysql", User: "timepulse", Name: "timesheets"}, "", ""},
		{"SQLite", Datasource{Dialect: "sqlite", Name: "no-such-folder/timesheets"}, "", ""},
		{"PGDATABASE", Datasource{Dialect: "postgres", User: "timepulse", Name: "timesheets"}, "hours", "hours"},
		{"PGDATABASE naming the database", Datasource{Dialect: "postgres", User: "timepulse", Name: "timesheets"}, "timesheets", ""},
		{"PGDATABASE beside a password", Datasource{Dialect: "postgres", User: "timepulse", Password: "secret", Name: "timesheets"}, "hours", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("PGDATABASE", c.pgDatabase)

			before, ok := reachedBefore(c.ds)

			reached := ""
			if ok {
				reached = before.Name
			}

			if reached != c.reached {
				t.Errorf("reached %q, want %q", reached, c.reached)
			}

			// Where nothing else was reached, the start opens nothing either. None of
			// these could be opened - no host, or a folder that is not there - so an
			// attempt would come back as an error.
			if c.reached == "" {
				if left, err := LeftBehind(context.Background(), c.ds, chainForTest); left != "" || err != nil {
					t.Errorf("LeftBehind answered %q, %v for a connection it does not apply to", left, err)
				}
			}
		})
	}
}

// The refusal is the one the settings card and the installer pass on, so it has
// to carry a code a reader's language can say it in.
func TestAnInstallationKeptElsewhereIsRefusedWithACode(t *testing.T) {
	t.Parallel()

	detail, ours := apperror.Detail(ContentsElsewhere.Refusal())
	if !ours || detail.Code != "datasourceElsewhere" {
		t.Errorf("refused with %+v, want the code datasourceElsewhere", detail)
	}
}
