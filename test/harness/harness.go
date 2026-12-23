package harness

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "modernc.org/sqlite"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

const (
	// StartupTimeout is long enough for migrations on a cold PostgreSQL, short
	// enough that a hung start-up is reported rather than waited out.
	StartupTimeout = 60 * time.Second

	// AdminEmail and AdminPassword are what a fresh installation creates.
	AdminEmail    = "admin@local"
	AdminPassword = "changeme123"

	// DSNEnv points the whole suite at a database server instead of SQLite.
	// The scheme picks the dialect:
	//
	//	postgres://qubitdesk:secret@localhost:25432/qubitdesk?sslmode=disable
	//	mysql://root:secret@localhost:23306/qubitdesk
	//
	// The account has to be allowed to CREATE DATABASE, because each test gets
	// its own. On PostgreSQL the owner already can; on MySQL an ordinary user
	// cannot, so use root there - it is a throwaway server either way.
	DSNEnv = "QUBITDESK_TEST_DSN"

	// RaceEnv asks for the application under test to be built with the race
	// detector. See Build.
	RaceEnv = "QUBITDESK_TEST_RACE"
)

// App is a running instance.
type App struct {
	t       *testing.T
	baseURL string
	dir     string
	cmd     *exec.Cmd
	logs    *processLog

	// exited closes when the process has ended, whoever ended it; exitErr is
	// what Wait said. The only place anything waits on the process, so a stop
	// and a look at whether it is still running cannot race each other.
	exited  chan struct{}
	exitErr error

	// metricsPort is the one this instance was given. Its own listener, on its
	// own port, outside the middleware chain - so a test that wants to read what
	// the application publishes cannot get there through BaseURL.
	metricsPort int

	// dbDriver and dbDSN reach the same database the instance is using. See DB.
	dbDriver string
	dbDSN    string

	// marker is the name this instance answers with, so a reply can be told from
	// a neighbour's. Empty when the caller named the instance itself. See
	// waitUntilReady.
	marker string
}

// DB opens a second connection to the database this instance is using.
//
// Almost everything should be asked over HTTP: that is what the suite is for, and a
// test that reaches around the API can pass while the application is broken. This is
// for the one question HTTP cannot answer - whether a row is still there.
//
// Deleting an account has to take what is its alone with it: its sessions, its
// tokens, its saved searches. What must not happen is a half-deletion, where the
// account is gone and a row is left pointing at an id that no longer exists. Nobody
// can see such a row through the API, because it answers to nobody but its owner, and
// that is exactly why an orphan would sit there unnoticed until it broke a foreign key
// on the next dialect. So the cascade is checked against the thing that cascades.
//
// Returns nil for an instance started without a database.
func (a *App) DB(t *testing.T) *sql.DB {
	t.Helper()

	if a.dbDriver == "" {
		return nil
	}

	db, err := sql.Open(a.dbDriver, a.dbDSN)
	if err != nil {
		t.Fatalf("cannot open the instance's database: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("cannot reach the instance's database: %v", err)
	}

	return db
}

// Rows counts what matches, for a table this suite has to look inside.
func (a *App) Rows(t *testing.T, table, where string, args ...any) int {
	t.Helper()

	db := a.DB(t)
	if db == nil {
		t.Fatal("this instance has no database")
	}

	query := "SELECT COUNT(*) FROM " + table
	if where != "" {
		query += " WHERE " + where
	}

	// Placeholders differ by dialect, and this takes ? because that is what the
	// application's own queries are written in.
	if a.dbDriver == "postgres" {
		for i := 1; strings.Contains(query, "?"); i++ {
			query = strings.Replace(query, "?", fmt.Sprintf("$%d", i), 1)
		}
	}

	var count int
	if err := db.QueryRow(query, args...).Scan(&count); err != nil {
		t.Fatalf("counting %s: %v", table, err)
	}

	return count
}

// BaseURL is where the instance answers, e.g. http://localhost:54321
func (a *App) BaseURL() string { return a.baseURL }

// MetricsPort is where this instance serves /metrics.
func (a *App) MetricsPort() int { return a.metricsPort }

// Log returns what the instance has written so far, for a failure message.
func (a *App) Log() string { return a.logs.String() }

// binaryPath is set by Build and reused by every Start in the package.
var binaryPath atomic.Pointer[string]

// Build compiles the application once, for the whole test binary to share.
// Call it from TestMain.
func Build() (cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "qubitdesk-harness-*")
	if err != nil {
		return nil, fmt.Errorf("cannot create a temporary directory: %w", err)
	}

	path := filepath.Join(dir, "qubitdesk-web"+exeSuffix())

	args := []string{"build", "-o", path}

	// The race detector, when asked for.
	//
	// go test -race instruments the test binary, and the application under test
	// is not in it - the harness starts it as its own process, so a race in a
	// handler is invisible to a suite that runs with -race. Building the child
	// with it is the only way the detector ever sees the code the suite is
	// actually about.
	//
	// Off by default: an instrumented binary is several times slower to start
	// and to answer, which every case in the suite would pay for.
	if os.Getenv(RaceEnv) != "" {
		args = append(args, "-race")
	}

	// The package rather than main.go: naming a file builds that file and no
	// other, so a second one in cmd/ would be left out of every instance a
	// suite starts.
	args = append(args, "./cmd")

	build := exec.Command("go", args...)
	build.Dir = RepoRoot()
	build.Stderr = os.Stderr

	if err := build.Run(); err != nil {
		_ = os.RemoveAll(dir)

		return nil, fmt.Errorf("cannot build the application: %w", err)
	}

	binaryPath.Store(&path)

	return func() { _ = os.RemoveAll(dir) }, nil
}

func exeSuffix() string {
	if os.PathSeparator == '\\' {
		return ".exe"
	}

	return ""
}

// RepoRoot is two levels up from a package under test/.
func RepoRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}

	return filepath.Join(wd, "..", "..")
}

// Start launches a fresh instance with its own database and configuration.
//
// Each test gets its own: they create users, change the instance timezone and
// complete the setup wizard, and sharing one would make the outcome depend on
// which test ran first.
func Start(t *testing.T, env ...string) *App {
	t.Helper()

	return start(t, true, env...)
}

// StartExpectingExit launches an instance that is expected to refuse to start,
// and returns its exit code and everything it wrote.
//
// A start that is refused has two things to get right, and a case that only
// reads the log checks one of them: the reason has to reach whoever is looking,
// and the exit code has to say it failed - a supervisor restarting on failure
// reads nothing else.
func StartExpectingExit(t *testing.T, env ...string) (int, string) {
	t.Helper()

	a, err := startOnce(t, true, env...)
	if err == nil {
		t.Fatalf("the application started where it was expected to refuse:\n%s", a.Log())
	}

	select {
	case <-a.exited:
	case <-time.After(StartupTimeout):
		t.Fatalf("the application neither started nor exited:\n%s", a.Log())
	}

	return a.cmd.ProcessState.ExitCode(), a.Log()
}

// StartUnconfigured launches an instance with no database configured at all, so
// it serves its installer rather than the application.
//
// The one case Start cannot cover: it always supplies a database, which is what
// every other test wants and exactly what the installer must not have.
func StartUnconfigured(t *testing.T, env ...string) *App {
	t.Helper()

	return start(t, false, env...)
}

// Dir is the working directory of the instance, which is where its configs/ and
// - for SQLite - its database file live.
func (a *App) Dir() string { return a.dir }

// Dialect is the database this instance runs on, in DB_DIALECT's words, which
// are also the names of the drivers DB opens it with.
func (a *App) Dialect() string { return a.dbDriver }

// Command runs the instance's binary once more beside it, in the directory it
// runs in and with the environment it was started with - the way a command an
// operator types on the server finds the configuration the server reads. It
// answers with what the command printed and its exit code.
func (a *App) Command(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, a.cmd.Path, args...)
	cmd.Dir = a.cmd.Dir
	cmd.Env = a.cmd.Env

	var out, errOut bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errOut

	err := cmd.Run()

	var exit *exec.ExitError

	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("cannot run %s %v: %v", a.cmd.Path, args, err)
	}

	return out.String(), errOut.String(), code
}

// Terminate sends the instance the signal a service manager stops it with and
// returns at once, for a case with something to do while it stops. Windows
// cannot deliver the signal, and says so in the error.
func (a *App) Terminate() error { return a.cmd.Process.Signal(syscall.SIGTERM) }

// Stop sends the instance the signal a service manager stops it with, and
// returns its exit code once it has gone.
//
// A stop is a question with two answers to get right, like a refused start: the
// process has to end, and its status has to say whether that was a failure -
// a supervisor reads nothing else. Windows cannot deliver the signal to another
// process at all, so there the case is skipped rather than faked with a kill.
func (a *App) Stop(t *testing.T) int {
	t.Helper()

	if err := a.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Skipf("this platform cannot send the instance a stop signal: %v", err)
	}

	select {
	case <-a.exited:
	case <-time.After(StartupTimeout):
		t.Fatalf("the application did not stop within %s of being asked:\n%s",
			StartupTimeout, a.Log())
	}

	return a.cmd.ProcessState.ExitCode()
}

// start launches an instance, trying again if it lost a race for its port.
//
// FreePort asks the operating system for a port, closes the listener and hands
// the number over - so between that close and the application's bind there is a
// window in which anything else on the machine can take it. With one instance per
// test and a suite that starts dozens, that window is hit: the application logs
// "address already in use", listens to nothing, and the test waits out its whole
// start-up deadline before failing for what looks like a slow machine.
//
// Nothing can close that window from here; a port cannot be reserved and handed
// to a child process. What can be done is to notice and try another one, which is
// what a person would do.
func start(t *testing.T, withDatabase bool, env ...string) *App {
	t.Helper()

	const attempts = 3

	for attempt := 1; ; attempt++ {
		app, err := startOnce(t, withDatabase, env...)
		if err == nil {
			return app
		}

		if !errors.Is(err, errPortTaken) || attempt == attempts {
			t.Fatalf("cannot start the application: %v", err)
		}

		// Whatever took the port is welcome to it. This one is stopped now rather
		// than at the end of the test, so a discarded attempt is not left running
		// beside the one that works.
		app.stop()
	}
}

func startOnce(t *testing.T, withDatabase bool, env ...string) (*App, error) {
	t.Helper()

	path := binaryPath.Load()
	if path == nil {
		t.Fatal("harness.Build() was not called from TestMain")
	}

	dir := tempdir.New(t)

	// GoFr resolves ./configs relative to the working directory, so the real
	// configuration is copied beside the binary rather than approximated.
	copyConfigs(t, filepath.Join(RepoRoot(), "cmd", "configs"), filepath.Join(dir, "configs"))

	port := FreePort(t)
	metricsPort := FreePort(t)

	// A name nothing else is answering with, so readiness can tell this
	// instance's reply from the reply of one that already had the port.
	//
	// Not set when the caller named the instance: a test that passes APP_NAME is
	// testing something about that name, and overwriting it would break the thing
	// it came to look at. Those fall back to reading the log, as everything did
	// before.
	marker := ""

	if !namesTheApp(env) {
		marker = fmt.Sprintf("harness-%d-%d", os.Getpid(), instances.Add(1))
	}

	cmd := exec.Command(*path)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"APP_ENV=", // only .env, so a stray .local.env cannot change the outcome
		fmt.Sprintf("HTTP_PORT=%d", port),
		fmt.Sprintf("METRICS_PORT=%d", metricsPort),
		"LOG_LEVEL=WARN",
	)

	if marker != "" {
		cmd.Env = append(cmd.Env, "APP_NAME="+marker)
	}

	driver, driverDSN := "", ""

	if withDatabase {
		name := filepath.Join(dir, "test")

		cmd.Env = append(cmd.Env, "DB_DIALECT=sqlite", "DB_NAME="+name)

		// The same rule the application applies to DB_NAME, so both open one file.
		driver, driverDSN = "sqlite", "file:"+name+".db"

		if dsn := os.Getenv(DSNEnv); dsn != "" {
			var env []string

			env, driver, driverDSN = serverEnv(t, dsn)
			cmd.Env = append(cmd.Env, env...)
		}
	} else {
		// Explicitly blank rather than merely absent: the process inherits this
		// test run's own environment, which on a developer's machine may well
		// have DB_DIALECT set from something else.
		cmd.Env = append(cmd.Env, "DB_DIALECT=", "DB_NAME=", "SETUP_TOKEN=")
	}

	cmd.Env = append(cmd.Env, env...)

	logs := &processLog{}
	cmd.Stdout = logs
	cmd.Stderr = logs

	if err := cmd.Start(); err != nil {
		t.Fatalf("cannot start the application: %v", err)
	}

	a := &App{
		t: t,
		// localhost rather than 127.0.0.1: browsers treat both as a secure
		// context, but WebAuthn rejects an IP address as a relying party
		// identifier - "SecurityError: This is an invalid domain". Passkey
		// tests would fail for a reason that has nothing to do with the code
		// under test.
		baseURL:     fmt.Sprintf("http://localhost:%d", port),
		metricsPort: metricsPort,
		dir:         dir,
		cmd:         cmd,
		logs:        logs,
		dbDriver:    driver,
		dbDSN:       driverDSN,
		marker:      marker,
		exited:      make(chan struct{}),
	}

	go func() {
		a.exitErr = cmd.Wait()
		close(a.exited)
	}()

	t.Cleanup(a.stop)

	return a, a.waitUntilReady()
}

// serverEnv gives this test its own database on the configured server and returns
// the DB_* variables pointing at it, plus the driver and connection string a test
// needs to open the same database itself.
func serverEnv(t *testing.T, dsn string) (env []string, driver, driverConn string) {
	t.Helper()

	dialect := "postgres"
	trimmed := dsn

	switch {
	case strings.HasPrefix(dsn, "mysql://"):
		dialect = "mysql"
		trimmed = strings.TrimPrefix(dsn, "mysql://")
	case strings.HasPrefix(dsn, "postgresql://"):
		trimmed = strings.TrimPrefix(dsn, "postgresql://")
	case strings.HasPrefix(dsn, "postgres://"):
		trimmed = strings.TrimPrefix(dsn, "postgres://")
	default:
		t.Fatalf("%s needs a postgres:// or mysql:// scheme: %q", DSNEnv, dsn)
	}

	credentials, rest, ok := strings.Cut(trimmed, "@")
	if !ok {
		t.Fatalf("%s is not a database URL: %q", DSNEnv, dsn)
	}

	user, password, _ := strings.Cut(credentials, ":")
	hostPort, nameAndQuery, _ := strings.Cut(rest, "/")
	host, port, _ := strings.Cut(hostPort, ":")
	adminDB, _, _ := strings.Cut(nameAndQuery, "?")

	name := createTestDatabase(t, dialect, driverDSN(dialect, user, password, host, port, adminDB))

	env = []string{
		"DB_DIALECT=" + dialect,
		"DB_HOST=" + host,
		"DB_PORT=" + port,
		"DB_USER=" + user,
		"DB_PASSWORD=" + password,
		"DB_NAME=" + name,
	}

	// Only PostgreSQL reads this, and passing it to MySQL puts an unknown
	// parameter in its DSN.
	if dialect == "postgres" {
		env = append(env, "DB_SSL_MODE=disable")
	}

	return env, dialect, driverDSN(dialect, user, password, host, port, name)
}

// FreshDatasource is a connection the installer can be told about, in the words
// of its answer: a database of its own on the server the suite runs against, or
// a SQLite file in the instance's directory where the suite runs on SQLite. It is
// how a case that goes through the installer runs on every dialect the suite
// does rather than always on SQLite.
func FreshDatasource(t *testing.T) map[string]string {
	t.Helper()

	dsn := os.Getenv(DSNEnv)
	if dsn == "" {
		return map[string]string{"dialect": "sqlite", "name": "chosen"}
	}

	env, _, _ := serverEnv(t, dsn)

	return answerOf(env)
}

// SharedDatasource is a database an instance can be started on and an installer
// pointed at afterwards: the variables that start one there, and the installer's
// answer naming the same database - a SQLite file of SharedDatabase's, or a
// database of its own on the server the suite is pointed at. It is how a case
// shows an installer an installation in use on every dialect the suite runs on.
func SharedDatasource(t *testing.T) (env []string, answer map[string]string) {
	t.Helper()

	dsn := os.Getenv(DSNEnv)
	if dsn == "" {
		name := SharedDatabase(t)

		return []string{"DB_NAME=" + name}, map[string]string{"dialect": "sqlite", "name": name}
	}

	env, _, _ = serverEnv(t, dsn)

	return env, answerOf(env)
}

// answerOf is the installer's answer naming the database the DB_* variables do,
// in the words the settings card uses as well.
func answerOf(env []string) map[string]string {
	fields := map[string]string{
		"DB_DIALECT": "dialect", "DB_HOST": "host", "DB_PORT": "port", "DB_USER": "user",
		"DB_PASSWORD": "password", "DB_NAME": "name", "DB_SSL_MODE": "sslMode",
	}

	answer := map[string]string{}

	for _, pair := range env {
		key, value, _ := strings.Cut(pair, "=")
		if field, known := fields[key]; known {
			answer[field] = value
		}
	}

	return answer
}

// driverDSN builds the connection string each driver expects. They disagree:
// lib/pq takes a URL, go-sql-driver/mysql takes user:pass@tcp(host:port)/name.
func driverDSN(dialect, user, password, host, port, name string) string {
	if dialect == "mysql" {
		return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", user, password, host, port, name)
	}

	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, password, host, port, name)
}

// databaseCounter numbers the throwaway databases of this process. Tests can
// run in parallel, so it is incremented atomically.
var databaseCounter atomic.Int64

// createTestDatabase creates an empty database and drops it when the test ends.
func createTestDatabase(t *testing.T, dialect, adminDSN string) string {
	t.Helper()

	// Lower case and no punctuation: an identifier that would need quoting
	// everywhere it appears is a poor choice for a name generated in a test.
	//
	// The process as well as the moment and the number, because a suite dealt
	// out to several processes asks one server from all of them: the clock here
	// moves in steps, so two that started together took the same name fourteen
	// times in one run.
	name := fmt.Sprintf("qubitdesk_it_%d_%d_%d", os.Getpid(), time.Now().UnixNano()%1e9, databaseCounter.Add(1))

	if err := askServer(dialect, adminDSN, "CREATE DATABASE "+name, time.Minute); err != nil {
		t.Fatalf("cannot create the test database %s on the %s server: %v", name, dialect, err)
	}

	t.Cleanup(func() {
		drop := "DROP DATABASE IF EXISTS " + name

		// PostgreSQL refuses to drop a database something is still connected
		// to, and the application may still be shutting down. MySQL has no such
		// clause and needs none.
		if dialect == "postgres" {
			drop += " WITH (FORCE)"
		}

		_ = askServer(dialect, adminDSN, drop, time.Minute)
	})

	return name
}

// askServer runs a statement on the server the suite is pointed at, and gives up
// after patience. Something in front of a server can take the connection and pass
// nothing on - on Windows, WSL's relay in front of a port that is published on
// every address - and a case waiting for the greeting holds the whole suite until
// its time limit.
// The wait is ended here rather than by a context, because lib/pq asks its
// context for the connection only, not for the greeting after it.
func askServer(dialect, adminDSN, statement string, patience time.Duration) error {
	db, err := sql.Open(dialect, adminDSN)
	if err != nil {
		return err
	}

	defer func() { _ = db.Close() }()

	answered := make(chan error, 1)

	go func() {
		_, err := db.Exec(statement)
		answered <- err
	}()

	select {
	case err := <-answered:
		return err
	case <-time.After(patience):
		return fmt.Errorf("the connection was taken and nothing answered on it within %s; on Windows, "+
			"look at who listens on the port %s names - WSL's relay may stand in front of Docker, and "+
			"stays away where the port is published on 127.0.0.1 alone", patience, DSNEnv)
	}
}

// handedOut is every port this process has already given to an instance.
//
// The operating system will hand the same number out again once the listener
// below is closed, and it does: a suite that starts dozens of instances asks
// dozens of times, and the numbers repeat. Two instances on one port is the
// whole failure this file guards against, so the cheapest half of the guard is
// simply not to suggest a port twice.
var handedOut sync.Map

// FreePort asks the operating system for a port nothing is using.
//
// Nothing else in this process, at least. The listener has to be closed before
// the number can be handed to a child, and in that window anything on the
// machine may take it - which is what start's retry and waitUntilReady's
// identity check are for.
//
// Two details of how ports are handed out decide the shape of this, and both
// were measured on the machine this failed on rather than assumed.
//
// Windows walks its dynamic range in order - ask twenty times and you are given
// twenty consecutive numbers - and wraps at the end. Every outbound socket on
// the machine moves the same cursor, and a browser run makes thousands of them,
// so the cursor laps the range several times while the suite is running. The
// numbers this function has already given out are therefore not scattered: they
// sit in long consecutive blocks, and a lap that re-enters one is offered the
// whole block, one number at a time. Twenty attempts inside a block a hundred
// long is a run that gives up with sixteen thousand ports free - in whichever
// test happened to ask at that moment, which is why this read as flakiness.
//
// So the walk has to be able to leave a block: enough attempts to cross one,
// and a rejected suggestion held open rather than closed, which is what
// guarantees the next attempt is a different number on any system rather than
// only on one that counts upwards.
func FreePort(t *testing.T) int {
	t.Helper()

	// Longer than any block this can walk into. A run hands out a few hundred
	// ports; a block is at most as long as the run, and in practice far shorter,
	// because everything else on the machine is moving the same cursor between
	// one instance starting and the next.
	const attempts = 250

	// Closed on the way out, not before. While they are open the operating
	// system will not offer them again, so each attempt looks at a port the
	// earlier attempts in this call did not.
	var rejected []net.Listener

	defer func() {
		for _, listener := range rejected {
			_ = listener.Close()
		}
	}()

	for range attempts {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("cannot find a free port: %v", err)
		}

		port := listener.Addr().(*net.TCPAddr).Port

		if _, seen := handedOut.LoadOrStore(port, struct{}{}); !seen {
			_ = listener.Close()

			return port
		}

		rejected = append(rejected, listener)
	}

	t.Fatalf("could not find a port this run has not already used, after %d tries",
		attempts)

	return 0
}

func copyConfigs(t *testing.T, from, to string) {
	t.Helper()

	if err := os.MkdirAll(to, 0o755); err != nil {
		t.Fatalf("cannot create %s: %v", to, err)
	}

	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatalf("cannot read %s: %v", from, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		data, err := os.ReadFile(filepath.Join(from, entry.Name()))
		if err != nil {
			t.Fatalf("cannot read %s: %v", entry.Name(), err)
		}

		if err := os.WriteFile(filepath.Join(to, entry.Name()), data, 0o644); err != nil {
			t.Fatalf("cannot write %s: %v", entry.Name(), err)
		}
	}
}

// waitUntilReady polls until the instance answers, and reports its log if it
// never does - a start-up failure is otherwise invisible behind a timeout.
// waitUntilReady blocks until the instance answers, and says what stopped it if
// it never does.
//
// It reports rather than failing the test outright, because one of the answers is
// worth acting on instead: a port that was free when this process asked for one
// and taken by the time the application bound it. See start.
func (a *App) waitUntilReady() error {
	a.t.Helper()

	deadline := time.Now().Add(StartupTimeout)
	client := &http.Client{Timeout: 2 * time.Second}

	// When the identity question first started getting nowhere. See the unclear
	// case below.
	var unclearSince time.Time

	for time.Now().Before(deadline) {
		select {
		case <-a.exited:
			// The application and GoFr both exit when they find a port answered,
			// so a lost port usually arrives as an exit - and is still worth
			// another port.
			if err := a.startupFailure(); err != nil {
				return err
			}

			return fmt.Errorf("the application exited during start-up (%v):\n%s",
				a.exitErr, a.logs.String())
		default:
		}

		// The application says this once and then carries on, listening to
		// nothing, so waiting out the whole deadline is waiting for something that
		// has already failed.
		if err := a.startupFailure(); err != nil {
			return err
		}

		resp, err := client.Get(a.baseURL + "/")
		if err == nil {
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				// An answer is not proof it came from this instance.
				//
				// The port was free when it was asked for and is bound by a
				// different process, so the address can belong to another test's
				// instance that is still running - and that one answers 200 to
				// anything. Accepting it means the test talks to somebody else's
				// database, and the failure lands three steps later as an account
				// that already exists.
				//
				// Reading the log was the first attempt at this and it is a race of
				// its own: it only works if our process has already written that it
				// could not bind by the time the neighbour answers. The neighbour is
				// already running, so it usually answers first. What that cost was a
				// suite where one test in twenty failed three steps later, saying an
				// account already existed.
				//
				// So the answer is identified instead of merely counted. Every
				// instance is started under a name nothing else is using, and it
				// says that name when asked what it is called. A reply carrying
				// somebody else's name is somebody else's instance.
				switch a.whoAnswered(client) {
				case answerIsAStranger:
					return errPortTaken

				case answerIsUnclear:
					// Not an answer, so not a reason to accept the address: under
					// load the identity request is the first thing to time out, and
					// reading that as "ours" accepts whatever is on the port, which
					// is the mix-up this check exists to stop.
					//
					// Bounded only where the question can never be answered. An
					// instance with a database names itself once its server is up,
					// or exits once it finds the port answered by somebody else, and
					// either ends this loop - so it is asked until one of them
					// happens. An instance in installer mode answers "/" perfectly
					// well and cannot answer this at all - there is no database
					// behind it - so insisting for ever would leave it a port it
					// could never be ready on. After a few seconds of getting
					// nowhere this stops insisting and falls back to the log, which
					// is what everything did before.
					if a.dbDriver != "" {
						time.Sleep(150 * time.Millisecond)

						continue
					}

					if unclearSince.IsZero() {
						unclearSince = time.Now()
					}

					if time.Since(unclearSince) < identityGrace {
						time.Sleep(150 * time.Millisecond)

						continue
					}

				case answerIsOurs:
				}

				// Still worth the second look for the instances that carry no name
				// of their own, and for anything the check above cannot see.
				if failed := a.startupFailure(); failed != nil {
					return failed
				}

				return nil
			}
		}

		time.Sleep(150 * time.Millisecond)
	}

	return fmt.Errorf("the application did not become ready within %s:\n%s",
		StartupTimeout, a.logs.String())
}

// answeredBy says who replied on this instance's address.
type answeredBy int

const (
	// answerIsOurs means the reply carried this instance's own name, or there is
	// no name to check against.
	answerIsOurs answeredBy = iota

	// answerIsAStranger means the reply carried somebody else's name.
	answerIsAStranger

	// answerIsUnclear means the question could not be put or could not be
	// answered - which is not the same as an answer, and must not be read as one.
	answerIsUnclear
)

// whoAnswered asks what is listening on this instance's address what it is
// called.
//
// Every instance is started under a name nothing else is using, as APP_NAME, and
// GoFr says that name on its health address, which is public - so this is one
// request at a moment where no session exists yet. GoFr's word rather than the
// branding's: what an installation shows is QubitDesk and what its administrator
// adds, which nothing at start-up can set.
//
// Three answers rather than two, and the third is the one that matters. The
// request has a short deadline and this suite now runs several cases at once, so
// under load the identity request is the first thing to time out. Reading a
// timeout as "ours" accepts whatever is on the port, which is exactly the
// mix-up this check exists to prevent - and it surfaces three steps later as an
// account that already exists.
//
// A reply that is not a 200 carrying JSON names nobody, and what that means
// depends on the instance. One with a database never gives such a reply: GoFr
// answers the health address with the name whenever its server answers at all,
// as long as no readiness check is registered, and this application registers
// none. So on its address the reply is somebody else's - or, if a readiness
// check is ever added, its own 503 before it is ready - and the question is put
// again. The installer, which runs before there is a database, answers with its
// page; there the question cannot be put at all and the log is what is left to
// go on.
func (a *App) whoAnswered(client *http.Client) answeredBy {
	if a.marker == "" {
		return answerIsOurs
	}

	resp, err := client.Get(a.baseURL + "/.well-known/health")
	if err != nil {
		return answerIsUnclear
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK ||
		!strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		if a.dbDriver != "" {
			return answerIsUnclear
		}

		return answerIsOurs
	}

	var body struct {
		Data struct {
			Name string `json:"name"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return answerIsUnclear
	}

	if body.Data.Name != a.marker {
		return answerIsAStranger
	}

	return answerIsOurs
}

// instances counts the instances this process has started, so each can be given
// a name of its own.
var instances atomic.Uint64

// namesTheApp reports whether the caller set APP_NAME itself.
func namesTheApp(env []string) bool {
	for _, variable := range env {
		if strings.HasPrefix(variable, "APP_NAME=") {
			return true
		}
	}

	return false
}

// identityGrace is how long to keep asking an address what it is called before
// giving up on the question.
//
// Long enough that a busy machine gets its answer, short enough that an instance
// which cannot answer at all - the installer, which runs before there is a
// database - is not left waiting out its whole start-up deadline for a question
// nothing was ever going to reply to.
const identityGrace = 8 * time.Second

// errPortTaken is the one start-up failure worth simply trying again.
var errPortTaken = errors.New("the port was taken between choosing it and binding it")

// startupFailure is what the instance has already said went wrong, if anything.
//
// Its own function so the recognition can be tested without racing a port: what
// is being recognised is a sentence the application writes, and the sentence is
// the part that can change underneath this.
func (a *App) startupFailure() error {
	// One thing, worded by each of the three places that can find it. The
	// application asks whether anything answers on its ports before GoFr starts,
	// and GoFr asks again before it binds them; either says so and exits, which
	// makes theirs the usual sentences. The bind's own, on a Unix and on Windows,
	// is for a port taken between GoFr's question and the bind - and recognising
	// only the Unix one made the guard silently do nothing on the platform where
	// a developer is most likely to be running it by hand.
	for _, said := range []string{
		"is already in use",         // the application's
		"is blocked or unreachable", // GoFr's
		"address already in use",    // the bind's, on a Unix
		"normally permitted",        // and on Windows
	} {
		if strings.Contains(a.logs.String(), said) {
			return errPortTaken
		}
	}

	return nil
}

// processLog is what an instance has written, safe to read while it is still
// writing.
//
// exec copies the process's output into it from a goroutine of its own, and the
// cases read it while the instance runs - waiting for a line to appear, or
// naming the log in a failure. A bare bytes.Buffer shared that way is a data
// race, and the race detector reported it the first time a tagged suite was run
// under it: the suites that drive the harness are never part of the untagged
// race run.
type processLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *processLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.Write(p)
}

func (l *processLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.String()
}

// logBuffer builds a log holding one line, for the tests of the above.
func logBuffer(line string) *processLog {
	l := &processLog{}
	l.buf.WriteString(line)

	return l
}

func (a *App) stop() {
	if a.cmd.Process == nil {
		return
	}

	// Killing a process that has already gone fails, and there is nothing to do
	// about that but wait for the goroutine that saw it go.
	_ = a.cmd.Process.Kill()
	<-a.exited

	// Before testing.T gets to it: a SQLite database in write-ahead logging is
	// three files, and Windows lets go of them some time after the process dies.
	tempdir.Remove(a.dir)
}

// EmptyDatabase opens a database nothing has migrated - on the server the suite is
// pointed at, or in a SQLite file - and says which dialect it speaks.
//
// For a case that has to act on the server itself, which no instance does: the
// cases in test/integration/leftbehind_test.go make an account and databases of
// their own there, to stand in for an installation an empty password once
// reached.
func EmptyDatabase(t *testing.T) (dialect string, db *sql.DB) {
	t.Helper()

	dialect = "sqlite"
	conn := "file:" + filepath.Join(tempdir.New(t), "empty.db")

	if dsn := os.Getenv(DSNEnv); dsn != "" {
		_, dialect, conn = serverEnv(t, dsn)
	}

	db, err := sql.Open(dialect, conn)
	if err != nil {
		t.Fatalf("cannot open an empty %s database: %v", dialect, err)
	}

	// Registered after the database's own removal, so it runs before it.
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("cannot reach the empty %s database: %v", dialect, err)
	}

	return dialect, db
}

// SharedDatabase is a SQLite file that two instances started by one test can
// both open - which is how a case proves that what one start stored is what the
// next start applies.
//
// Its directory is removed the way an instance's own is, and for the same
// reason: the cases that shared a file made it under a t.TempDir of their own,
// and failed on Windows exactly as the instances' directories used to.
func SharedDatabase(t *testing.T) string {
	t.Helper()

	return filepath.Join(tempdir.New(t), "shared")
}

// Elsewhere is a database beside an instance's own, for a case that points the
// settings card at it.
type Elsewhere struct {
	// Card is the connection as the settings card names it, password included.
	Card map[string]any

	// DB is the database itself, to put something in before the card is pointed
	// at it.
	DB *sql.DB
}

// AnotherDatabase makes a database nothing has migrated beside the instance's
// own - a SQLite file in a folder of its own, or a database of its own on the
// server the suite is pointed at - so that a case can ask what the settings card
// makes of what it holds on every dialect the suite runs on.
func AnotherDatabase(t *testing.T) Elsewhere {
	t.Helper()

	dialect := "sqlite"
	name := filepath.Join(tempdir.New(t), "elsewhere")
	card := map[string]any{"dialect": dialect, "name": name}
	conn := "file:" + name + ".db"

	if dsn := os.Getenv(DSNEnv); dsn != "" {
		var env []string

		env, dialect, conn = serverEnv(t, dsn)
		card = map[string]any{}

		for field, value := range answerOf(env) {
			card[field] = value
		}
	}

	db, err := sql.Open(dialect, conn)
	if err != nil {
		t.Fatalf("cannot open another %s database: %v", dialect, err)
	}

	// Registered after the database's own removal, so it runs before it.
	t.Cleanup(func() { _ = db.Close() })

	if err := db.Ping(); err != nil {
		t.Fatalf("cannot reach another %s database: %v", dialect, err)
	}

	return Elsewhere{Card: card, DB: db}
}

// SharedServerDatabase is SharedDatabase's counterpart on the server the suite
// is pointed at: the DB_* variables of a database of its own that two instances
// started by one test can both be given, and nil where the suite runs on SQLite.
func SharedServerDatabase(t *testing.T) []string {
	t.Helper()

	dsn := os.Getenv(DSNEnv)
	if dsn == "" {
		return nil
	}

	env, _, _ := serverEnv(t, dsn)

	return env
}
