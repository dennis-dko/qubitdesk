//go:build integration

package integration

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/test/harness"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// accountCounter numbers the accounts these cases make, which run in parallel.
var accountCounter atomic.Int64

// leftBehind is an account of its own on the PostgreSQL server the suite runs
// against, with a database named after it: what an installation that ran on an
// empty password up to v0.4.63 is made of. GoFr wrote that password as nothing,
// "dbname=..." was read as the password, and the server opened the database
// named after the account, where such an installation keeps its tables.
//
// Those installations ran against servers that ask for no password, which the
// suite's server does not. A password file stands in for that: the driver reads
// it whenever the password it was given is empty, so an empty DB_PASSWORD
// reaches this server as it reached those.
type leftBehind struct {
	account, password string
	host, port        string
	passfile          string
	admin             *sql.DB
}

// accountOfItsOwn makes the account, its database and the password file, and
// takes them away again when the case ends. A case on SQLite or MySQL is
// skipped: an empty password reached another database on PostgreSQL only.
func accountOfItsOwn(t *testing.T) *leftBehind {
	t.Helper()

	dsn := os.Getenv(harness.DSNEnv)
	if !strings.HasPrefix(dsn, "postgres") {
		t.Skip("an empty password reached another database on PostgreSQL only; needs " +
			harness.DSNEnv + " on a PostgreSQL server")
	}

	server, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("%s is not a URL: %v", harness.DSNEnv, err)
	}

	_, admin := harness.EmptyDatabase(t)

	name := fmt.Sprintf("qd_left_%d_%d", time.Now().UnixNano()%1e9, accountCounter.Add(1))
	l := &leftBehind{
		account:  name,
		password: name + "-password",
		host:     server.Hostname(),
		port:     server.Port(),
		passfile: filepath.Join(tempdir.New(t), "pgpass"),
		admin:    admin,
	}

	if _, err := admin.Exec(fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s'", name, l.password)); err != nil {
		t.Fatalf("cannot make the account: %v", err)
	}

	// Registered before the databases', so it runs after them: a role that still
	// owns a database cannot be dropped.
	t.Cleanup(func() { _, _ = admin.Exec("DROP ROLE IF EXISTS " + name) })

	l.database(t, "")

	// 0600, or the driver ignores the file on Unix as libpq does.
	line := fmt.Sprintf("*:*:*:%s:%s\n", name, l.password)
	if err := os.WriteFile(l.passfile, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	return l
}

// database makes a database the account owns, named after it with suffix, and
// answers its name: the account's own database for an empty suffix.
func (l *leftBehind) database(t *testing.T, suffix string) string {
	t.Helper()

	name := l.account
	if suffix != "" {
		name += "_" + suffix
	}

	if _, err := l.admin.Exec(fmt.Sprintf("CREATE DATABASE %s OWNER %s", name, l.account)); err != nil {
		t.Fatalf("cannot make the database %s: %v", name, err)
	}

	t.Cleanup(func() { _, _ = l.admin.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)") })

	return name
}

// env is an instance's connection to one of the account's databases.
func (l *leftBehind) env(database, password string) []string {
	return []string{
		"DB_DIALECT=postgres",
		"DB_HOST=" + l.host,
		"DB_PORT=" + l.port,
		"DB_USER=" + l.account,
		"DB_PASSWORD=" + password,
		"DB_NAME=" + database,
		"DB_SSL_MODE=disable",
		"PGPASSFILE=" + l.passfile,
	}
}

// connection is the same with an empty password, in the words the settings
// card, the installer and the stored file use.
func (l *leftBehind) connection(database string) map[string]any {
	return map[string]any{
		"dialect": "postgres",
		"host":    l.host,
		"port":    l.port,
		"user":    l.account,
		"name":    database,
		"sslMode": "disable",
	}
}

// installed leaves an installation in the account's own database, the way the
// old start left one there: an instance started on it with the password given.
//
// The instances these cases start are left running until the case ends rather
// than stopped, because a stop is a signal Windows cannot send, and the harness
// skips a case that asks for one there.
func (l *leftBehind) installed(t *testing.T) {
	t.Helper()

	start(t, l.env(l.account, l.password)...)
}

// From GoFr v1.65.0 the empty password is written as one, and the database the
// connection names is the one opened - so an installation that ran on an empty
// password would open an empty database after the update and set a new
// installation up in it, with its own data untouched in the other. The start
// refuses that, the maintainer's choice of 2026-12-14, and says where the data
// is and what to set. Nothing else is refused: an empty database beside an empty
// one of the account's is a new installation, a database holding an installation
// of its own is what starts whatever the account's holds, and the database the
// refusal names starts as it is.
func TestAStartRefusesAnEmptyDatabaseWhileTheAccountsHoldsTheInstallation(t *testing.T) {
	t.Parallel()

	l := accountOfItsOwn(t)

	fresh := l.database(t, "fresh")
	start(t, l.env(fresh, "")...)

	l.installed(t)

	configured := l.database(t, "configured")

	code, log := harness.StartExpectingExit(t, l.env(configured, "")...)
	if code == 0 {
		t.Errorf("a start into an empty database while the account's holds the installation exited 0:\n%s", log)
	}

	for _, said := range []string{configured, l.account, "DB_NAME"} {
		if !strings.Contains(log, said) {
			t.Errorf("the refusal does not say %q:\n%s", said, log)
		}
	}

	start(t, l.env(fresh, "")...)
	start(t, l.env(l.account, "")...)
}

// The settings card refuses such a connection on its test and on its save,
// confirmed or not, and a restart refuses to start into one written to the file
// by hand: the start it would end on leaves no screen to put it right.
func TestTheCardAndTheRestartRefuseAnEmptyDatabaseWhileTheAccountsHoldsTheInstallation(t *testing.T) {
	t.Parallel()

	l := accountOfItsOwn(t)
	l.installed(t)

	configured := l.database(t, "configured")
	connection := l.connection(configured)

	a := start(t, "PGPASSFILE="+l.passfile)
	admin := a.signInAsAdmin("a-much-better-password")

	var probed struct {
		OK    bool    `json:"ok"`
		Error refusal `json:"error"`
	}

	admin.must(admin.api(http.MethodPost, "/settings/datasource/test", connection),
		http.StatusOK, http.StatusCreated).Data(t, &probed)

	if probed.OK || probed.Error.Code != "datasourceElsewhere" {
		t.Errorf("testing it answered ok=%v code=%q, want datasourceElsewhere", probed.OK, probed.Error.Code)
	}

	saved := admin.api(http.MethodPut, "/settings/datasource", confirmed(connection))
	if got := refusalOf(t, saved); saved.Status != http.StatusConflict || got.Code != "datasourceElsewhere" {
		t.Errorf("saving it answered %d %q, want %d datasourceElsewhere: %s",
			saved.Status, got.Code, http.StatusConflict, saved.Body)
	}

	stored, err := json.Marshal(connection)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(a.Dir(), "configs"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(a.Dir(), "configs", "datasource.json"), stored, 0o600); err != nil {
		t.Fatal(err)
	}

	restarted := admin.api(http.MethodPost, "/settings/restart", nil)
	if got := refusalOf(t, restarted); restarted.Status != http.StatusConflict || got.Code != "restartInstallationElsewhere" {
		t.Errorf("a restart into it answered %d %q, want %d restartInstallationElsewhere: %s",
			restarted.Status, got.Code, http.StatusConflict, restarted.Body)
	}
}

// The installer refuses it as well, on its test and on its save, and writes
// nothing: the start after it would end on the connection it wrote, and no
// start serves the installer again while the file is there.
func TestTheInstallerRefusesAnEmptyDatabaseWhileTheAccountsHoldsTheInstallation(t *testing.T) {
	t.Parallel()

	l := accountOfItsOwn(t)
	l.installed(t)

	configured := l.database(t, "configured")

	c := openInstaller(t, "PGPASSFILE="+l.passfile)

	for _, path := range []string{"/install/test", "/install/save"} {
		status, body := c.post(path, c.token, l.connection(configured))

		if code, _ := body["code"].(string); code != "datasourceElsewhere" {
			t.Errorf("%s answered %d with %q, want datasourceElsewhere: %v", path, status, code, body)
		}
	}

	if _, err := os.Stat(filepath.Join(c.app.Dir(), "configs", "datasource.json")); err == nil {
		t.Error("the connection was written for the next start all the same")
	}
}
