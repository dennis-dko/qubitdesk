package config_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// This is the logic that decides whether the binary serves its installer or the
// application, and what it connects to if it serves the application. Getting it
// wrong has two shapes, both bad: an installation that runs the installer over a
// database it was already using, or one that quietly connects somewhere nobody
// chose.

func TestValidateAcceptsWhatEachDialectActuallyNeeds(t *testing.T) {
	valid := []config.Datasource{
		// SQLite is a file. There is no server, so there is nothing else to ask.
		{Dialect: "sqlite", Name: "qubitdesk"},
		{Dialect: "SQLite", Name: "qubitdesk"},
		{Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk"},
		{Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", Port: "5432"},
		{Dialect: "mysql", Name: "qubitdesk", Host: "db", User: "root"},
	}

	for _, ds := range valid {
		if err := ds.Validate(); err != nil {
			t.Errorf("%+v should be valid: %v", ds, err)
		}
	}
}

func TestValidateRefusesWhatCannotWork(t *testing.T) {
	cases := map[string]config.Datasource{
		"no dialect at all":      {Name: "qubitdesk"},
		"a dialect nobody has":   {Dialect: "oracle", Name: "qubitdesk"},
		"sqlite without a file":  {Dialect: "sqlite"},
		"sqlite with only space": {Dialect: "sqlite", Name: "   "},
		"postgres without host":  {Dialect: "postgres", Name: "qubitdesk", User: "qubitdesk"},
		"postgres without user":  {Dialect: "postgres", Name: "qubitdesk", Host: "db"},
		"postgres without name":  {Dialect: "postgres", Host: "db", User: "qubitdesk"},
		"a port that is a word":  {Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", Port: "prod"},

		// Numbers, and no ports: the directory's port was held to 1-65535 while
		// this one took any number, so a typo was saved and failed on connecting.
		"a port past the last": {Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", Port: "70000"},
		"a port of nought":     {Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", Port: "0"},
		"a port below nought":  {Dialect: "mysql", Name: "qubitdesk", Host: "db", User: "qubitdesk", Port: "-1"},
		"mysql without user":   {Dialect: "mysql", Name: "qubitdesk", Host: "db"},
	}

	for name, ds := range cases {
		if err := ds.Validate(); err == nil {
			t.Errorf("%s should be refused: %+v", name, ds)
		}
	}
}

// An SSL mode PostgreSQL's driver does not know is refused by name.
//
// The field on the card is free text, and lib/pq takes six words in lower case
// and nothing else, so "Require" or a typo failed when the connection string was
// read back - and the card and the installer blamed quotes and backslashes in the
// user, the password or the database's name, which held neither. MySQL's mode is
// not asked: GoFr reads what it knows of it and starts without TLS on anything
// else, so refusing it here would stop a start GoFr allows.
func TestAnSSLModePostgreSQLDoesNotKnowIsRefusedByName(t *testing.T) {
	for _, mode := range []string{"", "disable", "allow", "prefer", "require", "verify-ca", "verify-full"} {
		ds := config.Datasource{Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", SSLMode: mode}
		if err := ds.Validate(); err != nil {
			t.Errorf("the SSL mode %q was refused: %v", mode, err)
		}
	}

	for _, mode := range []string{"Require", "requre", "verify_full", " require"} {
		ds := config.Datasource{Dialect: "postgres", Name: "qubitdesk", Host: "db", User: "qubitdesk", SSLMode: mode}

		if detail, ok := apperror.Detail(ds.Validate()); !ok || detail.Code != "unsupportedSSLMode" {
			t.Errorf("the SSL mode %q was answered %+v, want unsupportedSSLMode", mode, detail)
		}
	}

	mysql := config.Datasource{Dialect: "mysql", Name: "qubitdesk", Host: "db", User: "qubitdesk", SSLMode: "Require"}
	if err := mysql.Validate(); err != nil {
		t.Errorf("a MySQL SSL mode GoFr would start on was refused: %v", err)
	}
}

// A password left in the file after switching to SQLite would sit there
// indefinitely, describing a server nothing connects to any more.
func TestSavingSQLiteClearsTheServerFields(t *testing.T) {
	path := filepath.Join(tempdir.New(t), "datasource.json")

	err := config.SaveDatasource(path, config.Datasource{
		Dialect: "sqlite", Name: "qubitdesk",
		Host: "db", Port: "5432", User: "qubitdesk", Password: "secret", SSLMode: "require",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	for _, gone := range []string{"secret", "5432", "require"} {
		if strings.Contains(string(raw), gone) {
			t.Errorf("%q is still in the saved file:\n%s", gone, raw)
		}
	}

	loaded, ok := config.LoadDatasource(path)
	if !ok {
		t.Fatal("the saved connection could not be read back")
	}

	if loaded.Dialect != "sqlite" || loaded.Name != "qubitdesk" {
		t.Errorf("read back %+v, want the SQLite connection", loaded)
	}
}

// An invalid connection must not reach the file. The process reads it at the next
// start and would then be unable to serve either the application or the screen
// that could fix it.
func TestSavingRefusesAnInvalidConnection(t *testing.T) {
	path := filepath.Join(tempdir.New(t), "datasource.json")

	if err := config.SaveDatasource(path, config.Datasource{Dialect: "sqlite"}); err == nil {
		t.Error("an invalid connection was saved")
	}

	if _, err := os.Stat(path); err == nil {
		t.Error("the file was written despite the refusal")
	}
}

func TestLoadingReportsAbsenceRatherThanGuessing(t *testing.T) {
	dir := tempdir.New(t)

	if _, ok := config.LoadDatasource(filepath.Join(dir, "missing.json")); ok {
		t.Error("a missing file was reported as a configured connection")
	}

	// Not JSON at all - a half-written file, or something edited by hand.
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, ok := config.LoadDatasource(broken); ok {
		t.Error("an unparseable file was reported as a configured connection")
	}

	// Valid JSON with no dialect describes nothing, and must not be mistaken for
	// a decision - that is what sends the binary to its installer.
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{"name":"qubitdesk"}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	if _, ok := config.LoadDatasource(empty); ok {
		t.Error("a connection with no dialect was reported as configured")
	}
}

// DatasourceFromEnvironment is the switch between installer and application, so
// what it reads matters more than most things here.
func TestDatasourceFromEnvironmentFollowsTheEnvironment(t *testing.T) {
	// No configs/ directory here, so only the real environment can answer -
	// which is what the test wants to vary.
	t.Chdir(tempdir.New(t))

	t.Setenv("DB_DIALECT", "")

	if _, ok := config.DatasourceFromEnvironment(); ok {
		t.Error("no dialect anywhere should yield no connection")
	}

	t.Setenv("DB_DIALECT", "postgres")
	t.Setenv("DB_NAME", "qubitdesk")
	t.Setenv("DB_HOST", "db.example")
	t.Setenv("DB_USER", "qubitdesk")
	t.Setenv("DB_PASSWORD", "secret")

	ds, ok := config.DatasourceFromEnvironment()
	if !ok {
		t.Fatal("a configured environment yielded no connection")
	}

	if ds.Dialect != "postgres" || ds.Name != "qubitdesk" || ds.Host != "db.example" {
		t.Errorf("read %+v, want the environment's connection", ds)
	}

	// The password has to come through: this connection is probed before GoFr
	// uses it, and probing without the password would report a failure that is
	// not there.
	if ds.Password != "secret" {
		t.Error("the password did not come through, so the pre-flight probe would fail spuriously")
	}
}

// A SQLite connection read from the environment holds what saving it keeps.
//
// The restart card compares the connection this process opened with the one the
// next start reads, and a settings save writes a SQLite connection without the
// server fields. Read from an environment that still named a server - left behind
// by a move from PostgreSQL - the running connection kept a password the saved
// one did not, and after a save the card called a change of password pending
// that a restart would not make.
func TestASQLiteConnectionFromTheEnvironmentHoldsWhatSavingItKeeps(t *testing.T) {
	t.Chdir(tempdir.New(t))
	t.Setenv("DB_DIALECT", "sqlite")
	t.Setenv("DB_NAME", "qubitdesk")
	t.Setenv("DB_HOST", "db.example")
	t.Setenv("DB_USER", "qubitdesk")
	t.Setenv("DB_PASSWORD", "left-over")

	running, ok := config.DatasourceFromEnvironment()
	if !ok {
		t.Fatal("a configured environment yielded no connection")
	}

	file := filepath.Join(tempdir.New(t), "datasource.json")
	if err := config.SaveDatasource(file, running); err != nil {
		t.Fatal(err)
	}

	if stored, _ := config.LoadDatasource(file); stored != running {
		t.Errorf("the environment's connection is %+v, and the same connection saved is %+v", running, stored)
	}
}

// Whitespace is what a hand-edited .env file leaves behind, and " " is not a
// configured database.
func TestABlankDialectIsNotAConfiguredDatabase(t *testing.T) {
	t.Chdir(tempdir.New(t))
	t.Setenv("DB_DIALECT", "   ")

	if _, ok := config.DatasourceFromEnvironment(); ok {
		t.Error("whitespace should not count as a configured dialect")
	}
}

// The port that is proven is the port that gets used.
//
// GoFr defaults DB_PORT to 3306 for every dialect - its 5432 applies only to the
// "supabase" dialect - while this package's probe defaulted PostgreSQL to 5432.
// So a PostgreSQL deployment that named everything but the port was told the
// connection was fine and then watched GoFr fail against MySQL's port, in the
// middle of a migration, with a message about a table it could not create. The
// check written to explain that failure was the one thing that said it was fine.
func TestTheDefaultPortIsTheSameForTheProbeAndForGoFr(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		dialect, given, want string
	}{
		{"postgres", "", "5432"},
		{"postgres", "6543", "6543"},
		{"mysql", "", "3306"},
		{"mysql", "13306", "13306"},
		// SQLite is a file. A port would be a value nothing reads, exported into
		// the environment for GoFr to find.
		{"sqlite", "", ""},
		{"POSTGRES", "  ", "5432"},
	} {
		if got := config.DefaultPortFor(tc.dialect, tc.given); got != tc.want {
			t.Errorf("DefaultPortFor(%q, %q) = %q, want %q",
				tc.dialect, tc.given, got, tc.want)
		}
	}
}

// And it actually reaches GoFr, which reads it out of the environment.
func TestApplyDatasourceExportsAPortForAServerDialect(t *testing.T) {
	ds := config.Datasource{
		Dialect: "postgres", Name: "qubitdesk", Host: "db.example", User: "qubitdesk",
	}

	if err := config.ApplyDatasource(ds); err != nil {
		t.Fatalf("applying: %v", err)
	}

	if got := os.Getenv("DB_PORT"); got != "5432" {
		t.Errorf("DB_PORT was exported as %q, want 5432 - GoFr would otherwise dial 3306", got)
	}
}

// The probe speaks TLS to MySQL when the connection asks for it.
//
// DB_SSL_MODE reads like a PostgreSQL setting, and this package treated it as
// one. GoFr does not: it appends a tls= parameter to the MySQL DSN as well, so a
// MySQL deployment configured for TLS was proven over a plaintext connection and
// then opened over an encrypted one. Same shape as the port: a check that
// connects differently from the thing it checks.
func TestTheMySQLProbeCarriesTheTLSModeGoFrWouldUse(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ mode, want string }{
		{"", ""},
		{"disable", ""},
		{"false", ""},
		{"preferred", "tls=preferred"},
		{"require", "tls=skip-verify"},
		{"true", "tls=skip-verify"},
		{"skip-verify", "tls=skip-verify"},
		// Mirrored as far as a probe honestly can: GoFr registers a config built
		// from the operator's CA, which this does not reproduce.
		{"verify-ca", "tls=skip-verify"},
		{"verify-full", "tls=skip-verify"},
		{"  REQUIRE  ", "tls=skip-verify"},
	} {
		ds := config.Datasource{
			Dialect: "mysql", Name: "qubitdesk", Host: "db.example", User: "qubitdesk", SSLMode: tc.mode,
		}

		dsn := config.ProbeDSNForTest(ds)

		if tc.want == "" {
			if strings.Contains(dsn, "tls=") {
				t.Errorf("SSL mode %q produced a TLS parameter: %s", tc.mode, dsn)
			}

			continue
		}

		if !strings.Contains(dsn, tc.want) {
			t.Errorf("SSL mode %q produced %q, want it to carry %q", tc.mode, dsn, tc.want)
		}
	}
}

// The file holds a database password, and so does the way to it.
//
// The file has been 0600 all along. The directory made for it was 0755, which
// gives away the one thing the mode on the file was protecting: where the
// password is kept, under what name, and that it is there at all. Nothing
// legitimate reads it as another user - the application writes it and reads it
// back at its next start.
//
// Unix only, because Windows does not carry these bits and Go does not invent
// them. The installations this protects are the ones that have them.
func TestTheDirectoryHoldingThePasswordIsNotOpenToOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not carried on this platform")
	}

	dir := filepath.Join(tempdir.New(t), "made", "by", "save")
	path := filepath.Join(dir, "datasource.json")

	err := config.SaveDatasource(path, config.Datasource{
		Dialect: "postgres", Name: "qubitdesk",
		Host: "db", Port: "5432", User: "qubitdesk", Password: "secret", SSLMode: "require",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	for what, at := range map[string]string{"directory": dir, "file": path} {
		info, err := os.Stat(at)
		if err != nil {
			t.Fatalf("stat the %s: %v", what, err)
		}

		if mode := info.Mode().Perm(); mode&0o077 != 0 {
			t.Errorf("the %s holding the database password is %#o: anybody with an "+
				"account on this machine can reach it", what, mode)
		}
	}
}

// A SQLite database the start brings into being is readable only by the user
// the process runs as, as the file naming a server's password is.
//
// On SQLite the file is the installation - every account, every password hash,
// every recorded hour - and the driver made it 0644: measured with
// modernc.org/sqlite v1.64.0 under the usual umask of 022, its -wal and -shm
// alike, so anybody with an account on the machine could copy the whole of it
// while the configuration beside it was kept from them. The probe every start
// makes before GoFr opens the database is what brings a new file into being.
func TestANewSQLiteDatabaseIsReadableOnlyByItsOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not carried on this platform")
	}

	name := filepath.Join(tempdir.New(t), "qubitdesk")

	if err := config.ProbeDatasource(context.Background(), config.Datasource{Dialect: "sqlite", Name: name}); err != nil {
		t.Fatalf("probe a SQLite database that is not there yet: %v", err)
	}

	info, err := os.Stat(name + ".db")
	if err != nil {
		t.Fatalf("the probe made no database: %v", err)
	}

	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		t.Errorf("a new SQLite database is %#o: anybody with an account on this machine can copy it", mode)
	}
}

// A passphrase is tried against the server, and nothing of it reaches the
// refusal.
//
// lib/pq reads the connection string when it connects, and up to GoFr v1.64.0
// nothing in it was quoted, so a password holding a space was split there and the
// refusal quoted the piece after it - `missing "=" after "second" in connection
// info string` for "first second" - which a start that cannot reach its database
// writes to the log and the restart card shows. Quoted the way GoFr has quoted
// it since v1.65.0, a passphrase is a password like any other.
func TestAPassphraseIsTriedAgainstTheServerAndQuotedNowhere(t *testing.T) {
	ds := config.Datasource{
		Dialect: "postgres", Name: "qubitdesk", Host: "127.0.0.1", Port: "1", User: "qubitdesk",
		Password: "correct horse battery staple",
	}

	err := config.ProbeDatasource(context.Background(), ds)
	if err == nil || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("a passphrase was not tried against the server: %v", err)
	}

	for _, word := range strings.Fields(ds.Password) {
		if strings.Contains(err.Error(), word) {
			t.Errorf("the refusal quotes %q from the password: %v", word, err)
		}
	}
}
