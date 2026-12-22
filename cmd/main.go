package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	// The timezone database, compiled in. Without it time.LoadLocation depends
	// on zoneinfo files being present on the host, which a scratch or distroless
	// container has none of - and the binary is meant to be self-contained. The
	// cost is a few hundred kilobytes; the alternative is every zone silently
	// resolving to UTC and every moment shown in the wrong one.
	_ "time/tzdata"

	"gofr.dev/pkg/gofr"
	"gofr.dev/pkg/gofr/container"
	"gofr.dev/pkg/gofr/logging"
	gofrmigration "gofr.dev/pkg/gofr/migration"
	"modernc.org/sqlite"

	appservice "github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	domainservice "github.com/dennis-dko/qubitdesk/internal/domain/service"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/announce"
	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/directory"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/imageupdate"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/kerberos"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/logsink"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/mailbox"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/openid"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/migration"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/selfupdate"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/tlsserver"
	v1 "github.com/dennis-dko/qubitdesk/internal/interface/api/v1"
	"github.com/dennis-dko/qubitdesk/internal/interface/api/v1/rest"
	"github.com/dennis-dko/qubitdesk/internal/interface/installer"
	"github.com/dennis-dko/qubitdesk/internal/interface/mcp"
	"github.com/dennis-dko/qubitdesk/internal/interface/web"
	"github.com/dennis-dko/qubitdesk/internal/support/backup"
	"github.com/dennis-dko/qubitdesk/internal/support/hosting"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

// version is stamped at build time via -ldflags "-X main.version=...".
var version = "dev"

// terminal records whether the process output is a console, decided during
// package initialisation - which is before main() replaces os.Stdout to capture
// the log, and therefore the last moment the answer is still the true one.
var terminal = isCharDevice(os.Stdout)

func isCharDevice(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

// runInstaller serves the first-run screen until a database has been chosen.
//
// It reads its own configuration rather than GoFr's, because GoFr has not been
// constructed yet - and cannot be, since constructing it is what needs the
// database. Only the port and the instance name are wanted, and both have a
// sensible answer without a database behind them.
func runInstaller() (installer.Result, error) {
	settings := appconfig.InstallerSettings()

	// A signal ends the wait, so a container that is stopped while sitting on
	// the installer exits instead of being killed.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := logging.NewLogger(logging.INFO)

	// The key the installation will run with, read where the application reads
	// it, so the installer can tell whether a backup's secrets will open under it.
	secrets, err := security.NewSealer(appconfig.SecretKeyFromEnvironment())
	if err != nil {
		return installer.Result{}, fmt.Errorf("SECRET_KEY cannot be used: %w", err)
	}

	return installer.Serve(ctx, installer.Config{
		Addr:           ":" + settings.HTTPPort,
		Version:        version,
		Token:          settings.SetupToken,
		DatasourceFile: appconfig.DatasourceFile,
		Prefill:        settings.Prefill,
		Chain:          appconfig.NewChain(migration.Versions()),
		Secrets:        secrets,
		Favicon:        web.Favicon(),
		Logf:           logger.Infof,
	})
}

// consoleLine renders a captured record for a human watching a terminal.
//
// Not an attempt to reproduce GoFr's own pretty printer, which would drift from
// it at the first release. It shows what is worth seeing while developing: the
// time, the level, the message, and the trace id when a request produced the
// line.
func consoleLine(r logsink.Record) string {
	line := fmt.Sprintf("%s %-6s %s", r.Time.Format("15:04:05"), r.Level, r.Message)

	if r.TraceID != "" {
		line += "  trace=" + r.TraceID
	}

	return line
}

// die reports why the process cannot continue, and stops it.
//
// restore undoes the log capture first, so the message goes to the real stderr
// rather than into a pipe whose reader will not outlive this call. Pass nil when
// nothing was captured.
func die(restore func(), format string, args ...any) {
	if restore != nil {
		restore()
	}

	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

// hostSuffix names the server in a failure message, or nothing for SQLite,
// which has none.
func hostSuffix(ds appconfig.Datasource) string {
	if ds.Host == "" {
		return ""
	}

	where := ds.Host
	if ds.Port != "" {
		where += ":" + ds.Port
	}

	return fmt.Sprintf(", host %s, user %q", where, ds.User)
}

// misreadLine is the line a failure message adds when the driver would misread
// the connection, or nothing. Where it does, that is usually why the connection
// failed, and the driver's own words do not say so: for a password typed in
// quotes of its own they say only that the password was wrong.
func misreadLine(misread error) string {
	if misread == nil {
		return ""
	}

	return fmt.Sprintf("  %v\n", misread)
}

// sqliteBusyTimeout is how long a writer waits for another writer to finish
// before giving up.
//
// Five seconds is far longer than any statement this application runs and far
// shorter than a person's patience. The alternative to waiting is the request
// failing, so the only way to be wrong here is to be too short.
const sqliteBusyTimeout = 5 * time.Second

// makeSQLiteWait gives every SQLite connection a busy timeout.
//
// SQLite serialises writers. Without a timeout the second one is refused outright
// with "database is locked (5) (SQLITE_BUSY)", which surfaces as a 500 for
// somebody whose only mistake was saving while somebody else saved - and, worse,
// as a failed session lookup that reads as "not signed in".
//
// A busy timeout is normally set in the connection string, and GoFr builds that
// itself - "file:name.db", with nowhere to put one. The driver's connection hook
// is the way in: it runs after every connection the pool opens, which is what
// matters, because a pragma belongs to one connection and the pool makes more of
// them whenever it needs to. Registered before gofr.New(), which is when the first
// connection is opened.
//
// Costs nothing on the other dialects: the hook belongs to the SQLite driver and
// is never called if nothing opens a SQLite connection.
func makeSQLiteWait() {
	pragma := fmt.Sprintf("PRAGMA busy_timeout = %d", sqliteBusyTimeout.Milliseconds())

	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		if _, err := conn.ExecContext(context.Background(), pragma, nil); err != nil {
			// Returned rather than swallowed: it fails the connection that could
			// not be configured, which is visible, instead of leaving a pool of
			// connections that quietly differ from each other.
			return fmt.Errorf("setting the SQLite busy timeout: %w", err)
		}

		return nil
	})
}

// tuneSQLite puts a SQLite database into write-ahead logging.
//
// SQLite's default journal makes a reader and a writer exclude each other, and
// without a busy timeout the loser is refused rather than made to wait. The
// symptom is a request failing with "database is locked (5) (SQLITE_BUSY)"
// whenever a save happens while another page is loading - a 500 for one person
// because somebody else was reading, and worse, a session lookup that fails the
// same way and reads as "not signed in".
//
// This was found by a browser test: the setup wizard's last step failed because
// the administration screen was loading beside it. Two ordinary users on the
// same installation would collide the same way.
//
// WAL lets readers and the writer proceed at once, and it persists in the
// database file rather than in the connection, so setting it once is enough.
// Concurrent *writers* still serialise, and that is what makeSQLiteWait covers:
// they now queue instead of one of them being refused.
func tuneSQLite(app *gofr.App, db container.DB, dialect string) {
	if dialect != "sqlite" || unavailable(db) {
		return
	}

	// A pragma answers with a row, so it is a query rather than an exec.
	var mode string

	if err := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		app.Logger().Warnf("could not switch SQLite to write-ahead logging: %v; "+
			"concurrent requests may fail with SQLITE_BUSY", err)

		return
	}

	if !strings.EqualFold(mode, "wal") {
		app.Logger().Warnf("SQLite stayed in %q journal mode; concurrent requests may fail "+
			"with SQLITE_BUSY", mode)
	}
}

// unavailable reports whether the container has no usable SQL datasource, which
// GoFr leaves nil when it cannot build one. How it leaves it is GoFr's to choose -
// up to v1.62 a typed nil pointer, which this comparison does not see - so
// TestAStartWithoutADatabaseIsToldApartFromOneWithIt asks GoFr itself.
func unavailable(db container.DB) bool {
	return db == nil
}

func main() {
	// Before anything else, and before the log is captured: this answers and
	// exits.
	//
	// It exists for the update to use. Replacing a binary and then restarting
	// into it is a bet that the new one runs at all, and if it does not, the
	// screen that could have put the old one back has gone with it. So the
	// update runs the downloaded file with this first and only keeps it if it
	// answers - which is a small thing to ask of a program about to become this
	// one. Being able to ask a binary what it is from a shell is worth having
	// anyway.
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println(version)
		os.Exit(0)
	}

	// The way back, and it has to be here rather than behind the interface: the
	// case it exists for is a version that installed and will not serve, where
	// there is no interface to press anything in. One flag, no database, no
	// configuration - it moves two files and says what it did.
	if len(os.Args) > 1 && (os.Args[1] == "--rollback" || os.Args[1] == "-rollback") {
		if err := selfupdate.Rollback(); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		fmt.Println("the previous version is back in place; start it again")
		os.Exit(0)
	}

	// The way back into an installation whose built-in administrator nobody can
	// sign in as. Here rather than behind the interface for the rollback's reason:
	// the case it exists for is the one where the interface is shut to everybody.
	if len(os.Args) > 1 && os.Args[1] == "recover" {
		os.Exit(recoverSystemUser())
	}

	// Capture the process output before anything writes to it. GoFr's logger
	// takes os.Stdout when gofr.New() constructs it and keeps it for the life
	// of the process, so this is the only moment at which the log viewer can be
	// given something to show. See the logsink package for what that costs.
	logs := logsink.New(logsink.DefaultCapacity)

	// The log viewer's own polls go to the console and not into what it shows;
	// see QuietRequestsTo. The route is the one RegisterRoutes gives the viewer.
	logs.QuietRequestsTo("/api/v1/admin/logs")

	if terminal {
		// Interception makes the output a pipe, and GoFr prints JSON when its
		// output is not a terminal. On a terminal that would be a regression in
		// readability for no gain, so the captured records are rendered back to
		// human lines on the way to the console.
		logs.SetPassthroughRenderer(consoleLine)
	}

	// The real console, kept before the capture takes its place: the one place a
	// line is sure to arrive however the process ends. See sayingWhy.
	console := os.Stderr

	restoreOutput, err := logs.Capture()
	if err != nil {
		// Not fatal: an application that refuses to start because it could not
		// install a log viewer has its priorities wrong.
		_, _ = os.Stderr.WriteString("could not capture the log for the viewer: " + err.Error() + "\n")
	} else {
		defer restoreOutput()
	}

	// The note a previous update left saying it was waiting for a restart, now
	// that this process is the version it was waiting for. Not the binary that
	// update moved aside: that stays as the way back until the next update
	// removes it, and removeLeftovers says why starting is not the moment to let
	// go of it.
	selfupdate.Cleanup()

	// An administered database connection is exported into the environment
	// before GoFr reads its configuration: GoFr lets real environment
	// variables win over its .env files, so this overrides them without
	// touching GoFr's API. It has to happen before gofr.New().
	// Three places a connection can come from, in order of precedence: the file
	// the installer or the settings screen wrote, then the environment, then a
	// person answering the installer.
	ds, configured := appconfig.LoadDatasource(appconfig.DatasourceFile)
	if !configured {
		ds, configured = appconfig.DatasourceFromEnvironment()
	}

	// Nothing anywhere: serve the installer until somebody chooses a database,
	// then carry on into the application in this same process. See the installer
	// package for why this cannot be a step of the in-application wizard.
	// The token this process's installer accepted, empty on every start that did
	// not serve one. It is what lets the browser that answered the installer be
	// handed a session instead of being sent to find the documented initial
	// password; see rest.SetupHandler.Claim for the conditions on that.
	var installerToken string

	// The backup that same answer uploaded to start the database from, with what
	// came with it; restored once the migrations have made the tables.
	var backupToRestore *restoreRequest

	// Whether that same answer asked for demo data, and in which language. Asked
	// once, of a database that has only just been chosen; a later start never
	// asks it again.
	var (
		demoWanted   bool
		demoLanguage string
	)

	if !configured {
		chosen, err := runInstaller()

		// Stopped while it waited - a container stopped, a service taken down -
		// is how a process nobody has configured yet ordinarily ends, and the
		// application ends on the same signal with a success. Dying on it wrote
		// "context canceled" as the last line and exited 1, which a service
		// manager records as a failed unit for a stop it asked for itself. The
		// installer has said why it stopped; the capture is let go so that line
		// reaches the console before the process does.
		if errors.Is(err, context.Canceled) {
			if restoreOutput != nil {
				restoreOutput()
			}

			os.Exit(0)
		}

		if err != nil {
			die(restoreOutput, "cannot run the installer: %v", err)
		}

		ds = chosen.Datasource
		installerToken = chosen.Token
		demoWanted, demoLanguage = chosen.Demo, chosen.Language
		if chosen.Restore != nil {
			backupToRestore = &restoreRequest{
				file:           chosen.Restore,
				passphrase:     chosen.RestorePassphrase,
				secretKey:      chosen.RestoreSecretKey,
				withoutSecrets: chosen.RestoreWithoutSecrets,
			}
		}
	}

	// Asked here and said once there is a logger, never refused: an installation
	// running on a connection the driver misreads keeps its data where that
	// connection took it, and refusing to start would cut it off from that data.
	// The installer and the settings screen refuse to choose one.
	misread := appconfig.Misreading(ds)

	// Proven before GoFr touches it, with the same drivers GoFr will use. GoFr
	// discovers an unreachable database part-way through its migrations and
	// exits on a message about a table it could not create, which describes
	// neither what is wrong nor where.
	if err := appconfig.ProbeDatasource(context.Background(), ds); err != nil {
		die(restoreOutput,
			"cannot reach the configured database.\n"+
				"  %v\n"+
				"%s"+
				"  dialect %q, name %q%s\n"+
				"  Remove DB_DIALECT and %s to choose a connection interactively instead.",
			err, misreadLine(misread), ds.Dialect, ds.Name, hostSuffix(ds), appconfig.DatasourceFile)
	}

	// An installation that ran on an empty PostgreSQL password up to v0.4.63, or on
	// one ending in a backslash, keeps its tables where that connection went, which
	// is not the database it names. GoFr v1.65.0 opens the one it names, and an
	// empty one would become a new installation with the data left in the other.
	// Ended here instead, the maintainer's choice of 2026-12-14, before GoFr opens
	// anything. A database that cannot be read is said once there is a logger, and
	// the start goes on.
	leftIn, leftErr := appconfig.LeftBehind(context.Background(), ds, appconfig.NewChain(migration.Versions()))
	if leftIn != "" {
		die(restoreOutput,
			"the configured database is empty, but this installation is kept elsewhere.\n"+
				"  DB_NAME names %q, which holds no installation, while %q holds a\n"+
				"  QubitDesk installation: up to v0.4.63 this connection went there\n"+
				"  instead, because its password - empty, or ending in a backslash -\n"+
				"  took the database's name for itself.\n"+
				"  Set DB_NAME=%s to go on with that installation, or connect as an\n"+
				"  account of its own to set up a new one in %q.",
			ds.Name, leftIn, leftIn, ds.Name)
	}

	if err := appconfig.ApplyDatasource(ds); err != nil {
		die(restoreOutput, "cannot apply the configured datasource: %v", err)
	}

	// The administered metrics and tracing settings, read out of the database
	// before GoFr opens it: GoFr binds the metrics port and builds the trace
	// exporter inside gofr.New(), so this is the last moment either can be
	// influenced. See the config package for why an empty value overrides a
	// configured one.
	//
	// The error is carried rather than reported: there is nowhere to report it yet,
	// because the logger belongs to the application that does not exist until the
	// next line.
	// What the configuration file says, taken before the stored settings are
	// applied over it. After that there is no reading it back: ApplyTelemetry
	// works by setting environment variables, and a real environment variable
	// beats the file it came from.
	//
	// It is what "follow the configuration file" means, and therefore what the
	// restart card needs in order to answer honestly about a setting somebody has
	// cleared: the comparison is between what the next start would use and what
	// this one is using, and for a cleared setting the first of those is here.
	fileTelemetry := appconfig.TelemetryFromConfig()

	telemetry, telemetryErr := appconfig.StoredTelemetry(context.Background(), ds)
	if telemetryErr == nil {
		if err := appconfig.ApplyTelemetry(telemetry); err != nil {
			die(restoreOutput, "cannot apply the administered telemetry settings: %v", err)
		}
	}

	// The log level is the one telemetry setting that does not have to wait for a
	// restart, and this is what buys that.
	//
	// The framework is left at its most verbose and the level is applied on the
	// way out, where the captured output is drained. Raising or lowering it is
	// then a store in one place with a mutex around it, and takes effect on the
	// next line. Sink.SetLevel says why that was built rather than using the
	// framework's ChangeLevel, and what has become of the reason.
	//
	// Only where the output is actually captured. Without capture there is
	// nothing between the framework and the console to apply a level, so the
	// framework keeps deciding and the setting keeps needing a restart - which is
	// the behaviour every version until now had.
	//
	// The file's own level is read first and kept: once LOG_LEVEL has been
	// widened below, there is no reading it back, and it is what an administrator
	// clearing the field to "follow the configuration file" is asking for.
	var applyLogLevel func(string)

	if restoreOutput != nil {
		applyLogLevel = func(level string) {
			if strings.TrimSpace(level) == "" {
				// The file's own, captured above. It used to be read here with
				// EffectiveLogLevel(model.Telemetry{}), which reads the environment -
				// and by this point ApplyTelemetry has already written the stored
				// level into it. So clearing the field to "follow the configuration
				// file" handed back the level that had just been cleared.
				level = fileTelemetry.LogLevel
			}

			logs.SetLevel(level)
		}

		applyLogLevel(appconfig.EffectiveLogLevel(telemetry))

		if err := os.Setenv("LOG_LEVEL", "DEBUG"); err != nil {
			die(restoreOutput, "cannot open the log for filtering: %v", err)
		}
	}

	// Before gofr.New(), which opens the first connection: the hook and the
	// function have to be in place before there is anything to configure.
	makeSQLiteWait()

	if err := sqldb.MakeSQLiteLowerEveryLetter(); err != nil {
		die(restoreOutput, "cannot make SQLite's lower() lower every letter: %v", err)
	}

	// The build's own version, where GoFr will look for it. GoFr labels its
	// app_info metric with APP_VERSION, which is where monitoring reads the
	// running build from; set in configs/.env instead, as it once was, it was a
	// constant, and every release reported 0.0.1 while its footer said the
	// version that had been built. Exported rather than passed, because GoFr
	// reads it from its configuration and lets the real environment win over the
	// file, the same lever ApplyDatasource uses.
	if err := os.Setenv("APP_VERSION", version); err != nil {
		die(restoreOutput, "cannot publish the build version: %v", err)
	}

	// Before gofr.New(), which exits on a port in use without the reason reaching
	// the console; see PortInUse. A second copy started by mistake, or a stale one
	// still holding the port, is the ordinary way here.
	if err := appconfig.PortInUse(context.Background()); err != nil {
		die(restoreOutput, "cannot start: %v.\n"+
			"  Another process is listening there - perhaps a second copy of this\n"+
			"  application. Stop it, or choose another port.", err)
	}

	app := gofr.New()

	if telemetryErr != nil {
		// Debug rather than a warning, because the ordinary cause is a first
		// start: the settings table is created by the migrations below, so there
		// is nothing to read yet. A database that is genuinely unreachable was
		// refused above, by a message that says so.
		app.Logger().Debugf("no administered metrics or tracing settings were read (%v); "+
			"the configuration file's values apply", telemetryErr)
	}

	cfg := appconfig.Load(app.Config)

	// A setting written so it cannot be used falls back to its default. Said here,
	// at start, where whoever set it will look for why it does not apply.
	for _, unusable := range cfg.Unusable {
		app.Logger().Warnf("configuration: %s", unusable)
	}

	// After GoFr's own line naming the database it was given, which is the line
	// this one corrects.
	if misread != nil {
		app.Logger().Warnf("database: %v", misread)
	}
	if leftErr != nil {
		app.Logger().Warnf("database: could not tell whether this installation is kept in another "+
			"database: %v", leftErr)
	}
	app.Logger().Infof("QubitDesk %s starting (dialect=%s)", version, cfg.Dialect)

	db := app.GetSQL()

	// Before the migrations, because they are the first writes.
	tuneSQLite(app, db, cfg.Dialect)

	// Schema first: the binary provisions its own database on first start, so
	// a deployment needs no separate migration step.
	overOneConnection(db, app.Config, func() {
		app.Migrate(sayingWhy(migration.All(cfg.Dialect), console))
	})

	if unavailable(db) {
		// Without this the app starts happily and every request panics on a
		// nil datasource, which surfaces as a 500 and a stack trace instead of
		// the actual problem. Refuse to start and say what to check.
		//
		// Written straight to stderr rather than logged, and only after the
		// capture is undone: a Fatal goes through the pipe the log viewer reads
		// from, and the process exits before that reader is scheduled - so the
		// one message an operator actually needs is the one that would go
		// missing. See the logsink package.
		die(restoreOutput,
			"no database connection.\n"+
				"  configured dialect: %q\n"+
				"  GoFr reads ./configs relative to the working directory, so start the\n"+
				"  binary from the directory holding configs/.\n"+
				"  To choose a connection interactively, remove DB_DIALECT and %s and\n"+
				"  start again - the installer is served in its place.",
			cfg.Dialect, appconfig.DatasourceFile)
	}

	// The key that encrypts what a database dump must not give away. Built before
	// the repositories, because two of them are handed it - and refused here
	// rather than at the first sign-in with a second factor, which is where a key
	// that cannot work would otherwise be discovered.
	secrets, secretsErr := security.NewSealer(cfg.SecretKey)
	if secretsErr != nil {
		die(restoreOutput,
			"SECRET_KEY cannot be used: %v\n"+
				"  It encrypts the second factors and the directory password in the\n"+
				"  database, so starting without it would read every one of them as\n"+
				"  rubbish.\n"+
				"  Generate one with `openssl rand -base64 32`, or unset SECRET_KEY\n"+
				"  to store those values in the clear as before.",
			secretsErr)
	}

	if !secrets.Enabled() {
		app.Logger().Warn("SECRET_KEY is not set: second factors and the directory " +
			"password are stored in the clear, so a copy of the database gives both away. " +
			"Generate one with `openssl rand -base64 32`")
	}

	userRepo := sqldb.NewUserRepository(db, cfg.Dialect).WithSecrets(secrets)
	roleRepo := sqldb.NewRoleRepository(db, cfg.Dialect)
	sessionRepo := sqldb.NewSessionRepository(db, cfg.Dialect)
	settingsRepo := sqldb.NewSettingsRepository(db, cfg.Dialect)
	pictureRepo := sqldb.NewPictureRepository(db, cfg.Dialect)
	identityRepo := sqldb.NewOpenIDIdentityRepository(db, cfg.Dialect)
	tokenRepo := sqldb.NewAPITokenRepository(db, cfg.Dialect)
	passkeyRepo := sqldb.NewPasskeyRepository(db, cfg.Dialect)
	directoryRunRepo := sqldb.NewDirectoryRunRepository(db, cfg.Dialect)
	// The contacts say which accounts they sign in to the portal with, and
	// such an account is given no role that administers, from either side.
	contactRepo := sqldb.NewContactRepository(db, cfg.Dialect)
	adminEventRepo := sqldb.NewAdminEventRepository(db, cfg.Dialect)
	// The general catalog names the classes a definition belongs to, there as on
	// the Assets screen.
	generalCatalogRepo := sqldb.NewGeneralCatalogRepository(db, cfg.Dialect)
	classDefinitionRepo := sqldb.NewClassDefinitionRepository(db, cfg.Dialect)
	adminLog := appservice.NewAdminLogService(adminEventRepo, userRepo, roleRepo, contactRepo).
		WithCatalog(generalCatalogRepo)
	recovery := appservice.NewRecoveryService(userRepo, passkeyRepo, sessionRepo, adminEventRepo)

	auth := appservice.NewAuthService(userRepo, roleRepo)
	apiTokens := appservice.NewAPITokenService(tokenRepo, sessionRepo, userRepo, auth)
	passkeys := appservice.NewPasskeyService(passkeyRepo, userRepo)
	settingsService := appservice.NewSettingsService(settingsRepo, roleRepo, userRepo).
		WithSecrets(secrets)

	// The day a lock lasts to is read where the account keeps its days, which for
	// most is the installation's zone, read per request like the handlers' own.
	auth.WithInstanceTimezone(settingsService.Timezone)

	// The administered directory schedule wins over the configuration file, the
	// same way the administered database connection and log level do.
	//
	// Resolved into cfg here, before anything reads it: a cron job is registered
	// while the application starts and cannot be added to a scheduler that is
	// already running - which is why changing it needs a restart - and the restart
	// card compares what the next start would run against what cfg says this
	// process is running - and for an empty stored schedule, the next start runs
	// the file's, which is why it is kept before cfg is overwritten.
	fileSchedule := cfg.LDAPSyncSchedule

	// Whether a directory is configured, for the line that says what a keytab
	// amounts to: a ticket names somebody, and the directory is where that name
	// becomes an account.
	directoryConfigured := false

	if stored, err := settingsService.LDAP(context.Background()); err != nil {
		// Not fatal, and not loud: on a first start the settings table has only
		// just been created by the migrations, so there is nothing to read yet.
		app.Logger().Debugf("could not read the administered directory schedule (%v); "+
			"the configuration file's value applies", err)
	} else {
		directoryConfigured = stored.Enabled

		if stored.SyncSchedule != "" {
			cfg.LDAPSyncSchedule = stored.SyncSchedule
		}
	}
	setup := appservice.NewSetupService(settingsService, userRepo)

	// The directory starts unconfigured and is loaded from the settings once
	// the database is reachable, so a broken LDAP entry cannot stop start-up.
	ldapClient := directory.New()

	// The environment's values are the floor: anything the administrator has not
	// overridden from the Settings screen keeps coming from here.
	limits := appservice.NewLimitsProvider(settingsService, model.Limits{
		SessionLifetimeHours:   cfg.SessionLifetime.Hours(),
		SessionIdleMinutes:     cfg.SessionIdle.Minutes(),
		RateLimit:              cfg.RateLimit,
		RateLimitWindowSeconds: int(cfg.RateLimitWindow.Seconds()),
		LDAPSyncMaxDeleteRatio: cfg.LDAPSyncMaxDeleteRatio,
	})

	// The framework already measures the machinery; these measure the work. See
	// the service package for why each one is here and why none of them carries
	// a person's name as a label.
	registerBusinessMetrics(app)

	sessions := appservice.NewSessionService(userRepo, roleRepo, sessionRepo, auth, cfg.SessionLifetime).
		WithExternalAuth(ldapClient, model.NewAccountRoles()).
		WithLimits(limits).
		WithMetrics(app.Metrics())

	// The account repository answers what an account would leave behind and
	// removes it, so the two cannot disagree about which tickets are its own.
	ldapSync := appservice.NewLDAPSyncService(ldapClient, userRepo, roleRepo, userRepo,
		userRepo, sessionRepo, directoryRunRepo, cfg.LDAPSyncMaxDeleteRatio, model.NewAccountRoles()).
		WithLimits(limits).
		WithMetrics(app.Metrics())

	users := appservice.NewUserApplicationService(userRepo, roleRepo, userRepo, userRepo, contactRepo).
		WithPasskeys(passkeyRepo)
	roles := appservice.NewRoleApplicationService(roleRepo, contactRepo).WithCatalog(generalCatalogRepo)
	queueRepo := sqldb.NewQueueRepository(db, cfg.Dialect)
	catalogRepos := appservice.TicketCatalogRepositories{
		States:     sqldb.NewTicketStateRepository(db, cfg.Dialect),
		Priorities: sqldb.NewTicketPriorityRepository(db, cfg.Dialect),
		Types:      sqldb.NewTicketTypeRepository(db, cfg.Dialect),

		UnlockTypes: sqldb.NewUnlockStateTypeRepository(db, cfg.Dialect),
	}
	levelRepo := sqldb.NewServiceLevelRepository(db, cfg.Dialect)
	templateRepo := sqldb.NewResponseTemplateRepository(db, cfg.Dialect)
	addressRepo := sqldb.NewSystemAddressRepository(db, cfg.Dialect)
	fieldRepo := sqldb.NewDynamicFieldRepository(db, cfg.Dialect)
	queues := appservice.NewQueueApplicationService(queueRepo, roleRepo, levelRepo).WithTemplates(templateRepo).
		WithSystemAddresses(addressRepo)
	customerRepos := appservice.TicketCustomerRepositories{
		Contacts:      contactRepo,
		Organisations: sqldb.NewOrganisationRepository(db, cfg.Dialect),
	}
	customers := appservice.NewCustomerApplicationService(customerRepos.Organisations, customerRepos.Contacts).
		WithPortalAccounts(appservice.PortalAccounts{Users: userRepo, Roles: roleRepo, Purger: userRepo}).
		WithDynamicFields(fieldRepo)
	ticketCatalog := appservice.NewTicketCatalogApplicationService(catalogRepos)
	sysConfig := appservice.NewSysConfigService(settingsRepo)
	calendarRepo := sqldb.NewCalendarRepository(db, cfg.Dialect)
	calendars := appservice.NewCalendarApplicationService(calendarRepo).WithConfig(sysConfig)
	macroRepo := sqldb.NewMacroRepository(db, cfg.Dialect)
	planRepo := sqldb.NewExecPlanRepository(db, cfg.Dialect)
	automationRefs := appservice.MacroReferences{
		Catalog: catalogRepos, Customers: customerRepos, Queues: queueRepo, Users: userRepo, Roles: roleRepo,
		Levels: levelRepo, Addresses: addressRepo, Fields: fieldRepo,
	}
	// What becomes of a message that arrives: set up beside the mailboxes,
	// asked by the intake before anything of a message is written.
	mailFilters := appservice.NewMailFilterApplicationService(sqldb.NewMailFilterRepository(db, cfg.Dialect),
		appservice.MailFilterReferences{MacroReferences: automationRefs, Levels: levelRepo})
	sysConfig.WithCheck(model.ConfigTimeWorkingHours, calendars.CanBeTheInstallations)
	jobRepo := sqldb.NewJobRepository(db, cfg.Dialect)
	ticketRepo := sqldb.NewTicketRepository(db, cfg.Dialect)
	// The profiles a mailbox or the outgoing server signs in to its provider
	// through, and the access tokens they get: one service for the routes, the
	// readings and the sending alike, so that one lock holds every renewal of a
	// refresh token and every write of one.
	mailOAuth := appservice.NewMailOAuthApplicationService(sqldb.NewMailOAuthProfileRepository(db, cfg.Dialect),
		secrets).WithClient(mailbox.NewOAuth(15 * time.Second))
	// The server mail goes out through: set up on the communication screen, read
	// by an answer written to go out and by the minute's sending.
	outgoingMail := appservice.NewOutgoingMailApplicationService(settingsRepo, secrets, mailbox.CheckOutgoing).
		WithSignInProfiles(mailOAuth)

	tickets := appservice.NewTicketApplicationService(ticketRepo, queueRepo,
		catalogRepos, customerRepos, userRepo, roleRepo, func(ctx context.Context) string {
			name, err := settingsService.Timezone(ctx)
			if err != nil {
				return model.DefaultTimezone
			}

			return name
		}).WithMetrics(app.Metrics()).WithConfig(sysConfig).WithOutgoing(outgoingMail.OutgoingMail).
		WithMailFilters(mailFilters).WithSystemAddresses(addressRepo).WithDynamicFields(fieldRepo).
		WithServiceLevels(levelRepo, calendarRepo, func(ctx context.Context) string {
			place, err := settingsService.HolidayPlace(ctx)
			if err != nil {
				return ""
			}

			return place
		})
	automation := appservice.NewAutomationService(appservice.AutomationRepositories{
		Jobs: jobRepo, Macros: macroRepo, Plans: planRepo, Runs: sqldb.NewJobRunRepository(db, cfg.Dialect),
	}, ticketRepo, tickets, func(ctx context.Context) string {
		name, err := settingsService.Timezone(ctx)
		if err != nil {
			return model.DefaultTimezone
		}

		return name
	})

	// The jobs whose event-based plans wait for what a person's change did run
	// once the change is written - to the end, though the request that made the
	// change may be gone by then, and without failing that change: the run keeps
	// what it could not do, and anything else goes to the log.
	tickets.WithEvents(func(ctx context.Context, ticketID uint, events []model.TicketEvent) {
		if err := automation.OnEvents(context.WithoutCancel(ctx), ticketID, events); err != nil {
			app.Logger().Errorf("automation on ticket %d: %v", ticketID, err)
		}
	})

	// What any change did to a ticket is sent to the agents around it once the
	// change is written, the same way and for the same reasons as the jobs run:
	// to the end, and without failing the change.
	notifications := appservice.NewNotificationService(appservice.NotificationSources{
		Definitions: sqldb.NewNotificationDefinitionRepository(db, cfg.Dialect),
		Sent:        sqldb.NewNotificationRepository(db, cfg.Dialect),
		Tickets:     ticketRepo, Roles: roleRepo, Refs: automationRefs,
	}, func(ctx context.Context) string {
		name, err := settingsService.Timezone(ctx)
		if err != nil {
			return model.DefaultTimezone
		}

		return name
	})
	// Where an announcement to everybody starts. One per process, held here
	// because three things need it: the ticket service, whose every change is
	// a nudge to whoever has tickets on screen; the update handler, which says
	// what is about to happen; and the stream middleware, which carries both.
	hub := announce.New()

	tickets.WithNotifications(func(ctx context.Context, ticketID uint, events []model.TicketEvent, by uint,
		article *model.Article,
	) {
		if err := notifications.OnTicketEvents(context.WithoutCancel(ctx), ticketID, events, by, article); err != nil {
			app.Logger().Errorf("notifications on ticket %d: %v", ticketID, err)
		}

		hub.Tell(announce.TicketsChanged)
	})

	// What this installation is called in a language, wherever the server names
	// it itself: the prompt a passkey device shows and an authenticator's entry.
	//
	// Without the settings it is still QubitDesk, which is what it is
	// called whatever they say.
	instanceNameIn := func(ctx context.Context, language string) string {
		branding, err := settingsService.Branding(ctx)
		if err != nil {
			return model.Brand
		}

		return branding.NameIn(language)
	}

	pictures := appservice.NewPictureService(pictureRepo)
	// Signing in through the provider configured under Settings, read per sign-in
	// so a change there holds from the next one. Ten seconds for every request to
	// the provider: a sign-in waits on them, and one that has stopped answering
	// should cost a person that long and no longer.
	openIDSignIn := appservice.NewOpenIDService(identityRepo, userRepo, settingsService.OpenID,
		openid.New(10*time.Second))

	userSheets := appservice.NewUserWorkbookService(userRepo, roleRepo, users)
	roleSheets := appservice.NewRoleWorkbookService(roleRepo, roles)

	userDomain := domainservice.NewUserDomainService(userRepo, roleRepo, contactRepo)

	// The services the demo writes through, which the routes below are handed
	// as well: one of each, so the demo is held to exactly what a request is.
	levels := appservice.NewSLAApplicationService(levelRepo, calendarRepo)
	// The mailboxes tickets arrive through, read every minute below. Fifty
	// messages a mailbox a minute: a backlog is worked through over the minutes
	// that follow rather than in one reading nobody can wait for.
	mailAccountRepo := sqldb.NewMailAccountRepository(db, cfg.Dialect)
	mailOAuth.WithUsers(mailAccountRepo, outgoingMail.OutgoingMail)
	mailIntake := appservice.NewMailIntakeApplicationService(mailAccountRepo, tickets, secrets,
		func(ctx context.Context, account model.MailAccount, password string,
			receive func(context.Context, []byte) error,
		) (int, []string, error) {
			report, err := mailbox.Read(ctx, account, password,
				mailbox.Limits{Messages: 50, Bytes: model.MaxMailBytes}, receive)

			return report.Taken, report.Failed, err
		}, mailbox.Parse).WithSignInProfiles(mailOAuth).
		WithReread(func(ctx context.Context, account model.MailAccount, password string,
			receive func(context.Context, []byte) error,
		) (int, []string, error) {
			report, err := mailbox.Reread(ctx, account, password,
				mailbox.Limits{Messages: 50, Bytes: model.MaxMailBytes}, receive)

			return report.Taken, report.Failed, err
		})

	templates := appservice.NewResponseTemplateApplicationService(templateRepo, tickets, automationRefs)
	faq := appservice.NewFAQApplicationService(sqldb.NewFAQCategoryRepository(db, cfg.Dialect),
		sqldb.NewFAQArticleRepository(db, cfg.Dialect), userRepo)
	configItems := appservice.NewConfigItemApplicationService(sqldb.NewConfigItemRepository(db, cfg.Dialect),
		appservice.ConfigItemSources{
			Definitions: classDefinitionRepo, Catalog: generalCatalogRepo, Contacts: contactRepo,
			Organisations: customerRepos.Organisations, Users: userRepo,
		})
	changeRepo := sqldb.NewChangeRepository(db, cfg.Dialect)
	changes := appservice.NewChangeApplicationService(changeRepo, generalCatalogRepo,
		userRepo, roleRepo, func(ctx context.Context) string {
			name, err := settingsService.Timezone(ctx)
			if err != nil {
				return model.DefaultTimezone
			}

			return name
		})
	workOrders := appservice.NewWorkOrderApplicationService(sqldb.NewWorkOrderRepository(db, cfg.Dialect),
		changeRepo, generalCatalogRepo, userRepo, roleRepo)
	links := appservice.NewLinkApplicationService(sqldb.NewLinkRepository(db, cfg.Dialect), tickets, configItems).
		WithChanges(changes)
	ticketSearches := appservice.NewTicketSearchApplicationService(sqldb.NewTicketSearchRepository(db, cfg.Dialect))

	demo := appservice.NewDemoService(userRepo, auth, tickets, catalogRepos, queues, levels, customers, faq,
		templates).WithInventory(configItems, generalCatalogRepo, links).
		WithChanges(changes, workOrders, generalCatalogRepo, links)

	// The built-in administrator is created after the migrations have run, so
	// there is always a way in even on a brand new database.
	prepare := func(ctx *gofr.Context) error {
		// The backup the installer was given, first: the key and the zone below are
		// then asked of the installation as it was restored.
		if backupToRestore != nil {
			if err := restoreBackup(ctx, db, cfg.Dialect, *backupToRestore, secrets); err != nil {
				return restoreFailed(err, os.Remove)
			}

			backupToRestore = nil
		}

		// Before anything writes a moment. MySQL keeps one without its zone, so a
		// process in another zone than the one that wrote them reads every stored
		// day as another; see StorageZoneService.
		if cfg.Dialect == sqldb.DialectMySQL {
			if err := appservice.NewStorageZoneService(settingsRepo, time.Local, hosting.ZoneName()).
				Verify(ctx); err != nil {
				return err
			}
		}

		// Before anything reads a secret, and before the built-in administrator
		// exists: a key that is not this installation's key has to stop the start
		// rather than surface later as second factors that stopped working.
		if err := appservice.NewSecretsService(settingsRepo, secrets).Verify(ctx); err != nil {
			return err
		}

		// And what was written before a key was configured comes under it. Zero on
		// every start after the first; reported when it is not, because "encryption
		// is on" and "the rows from before are still in the clear" are different
		// states and whoever just turned this on is owed the difference.
		moved, err := sqldb.SealStoredSecrets(ctx, db, cfg.Dialect, secrets)
		if err != nil {
			return err
		}

		if moved > 0 {
			ctx.Logger.Warnf("encrypted %d stored secret(s) that predate SECRET_KEY", moved)
		}

		created, err := auth.EnsureSystemUser(ctx)
		if err != nil {
			return err
		}

		if created {
			ctx.Logger.Warnf(
				"created the built-in administrator %q with the initial password %q - change it on first sign-in",
				appservice.SystemUserEmail, appservice.SystemUserPassword)
		} else if cfg.AuthEnabled() {
			// On every start while it is true, as authentication switched off and
			// plain HTTP are: the password is in the README, and the line above was
			// written once, long before anybody reads the log of a restart. A read
			// that fails here says nothing about the password, and a warning is no
			// reason to stop a start.
			if initial, err := auth.SystemUserOpensWithInitialPassword(ctx); err == nil && initial {
				ctx.Logger.Warnf("the built-in administrator %q still opens with the documented initial "+
					"password - anybody who can reach this installation can sign in as it; sign in and change it",
					appservice.SystemUserEmail)
			}
		}

		// The searches every agent finds shared from the first day, in the name of
		// the built-in administrator, which nobody erases - and never a reason to
		// stop a start, as the demo below is not.
		if created {
			admin, err := userRepo.GetByEmail(ctx, appservice.SystemUserEmail)
			if err == nil {
				err = ticketSearches.ShipShared(ctx, admin.ID)
			}

			if err != nil {
				ctx.Logger.Errorf("the shared searches an installation ships were not kept: %v", err)
			}
		}

		// The demo, where whoever answered this process's installer asked for it:
		// after the built-in administrator exists, because it is written in that
		// account's name, and never a reason to stop - an installation without its
		// demo is an installation that works.
		if demoWanted {
			summary, err := demo.Seed(ctx, demoLanguage)

			switch {
			case err != nil:
				ctx.Logger.Errorf("the demo data was added only in part: %v", err)
			case summary.Skipped != "":
				ctx.Logger.Warnf("no demo data was added: %s", summary.Skipped)
			default:
				ctx.Logger.Infof("added demo data in the built-in administrator's name: %d organisations, "+
					"%d contacts, %d configuration items, %d tickets with %d articles, %d knowledge base articles, "+
					"%d templates and %d changes with %d work orders", summary.Organisations, summary.Contacts,
					summary.ConfigItems, summary.Tickets, summary.Articles, summary.FAQArticles, summary.Templates,
					summary.Changes, summary.WorkOrders)
			}

			demoWanted = false
		}

		// Load the directory settings now that the database is up. A failure
		// here only means no LDAP; it must not stop the application.
		ldapConfig, err := settingsService.LDAP(ctx)
		if err != nil {
			ctx.Logger.Errorf("could not read the LDAP settings: %v", err)

			return nil
		}

		ldapClient.Configure(ldapConfig)

		if ldapConfig.Enabled {
			ctx.Logger.Infof("LDAP authentication enabled against %s:%d", ldapConfig.Host, ldapConfig.Port)
		}

		// The metrics and tracing settings were read before this application
		// existed, and that read is allowed to fail: on a first start the table
		// below has only just been created, which says nothing and deserves no
		// mention. What must not pass silently is a failure with something
		// actually stored - the screen would then show settings this process is
		// not running on, and nothing anywhere would say why.
		//
		// Read again here, through GoFr's own connection and after the
		// migrations, which is what tells the two cases apart.
		if telemetryErr != nil {
			stored, err := settingsService.Telemetry(ctx)
			if err == nil && stored.Administered() {
				// The reason is carried through rather than summarised: it says
				// whether this is worth a restart or needs the settings corrected
				// first, and the two have different remedies.
				ctx.Logger.Warnf(
					"the administered metrics and tracing settings were not applied to this process "+
						"(%v), which is therefore running on the configuration file's values",
					telemetryErr)
			}
		}

		return nil
	}

	// GoFr runs its start hooks inside Run, and a hook that fails makes Run release
	// what start-up opened and exit 1 from inside - the status a supervisor that
	// restarts on failure has to read. GoFr's line saying why goes through the
	// capture and the exit can overtake it, so the reason is said past the pipe
	// here first, as a failed migration's is. A start the operator stopped is no
	// failure: Run returns for that, and the process ends with 0.
	app.OnStart(func(ctx *gofr.Context) error {
		err := prepare(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			// Best effort, like every line to a console.
			_, _ = fmt.Fprintf(console, "the application did not start: %v\n", err)
		}

		return err
	})

	if cfg.AuthEnabled() {
		app.Logger().Infof("authentication enabled; sign in at / with an account's email address")
	} else {
		app.Logger().Warn(
			"AUTH_ENABLED is false: every request has full administrative access. " +
				"Set AUTH_ENABLED=true to enforce sign-in and role permissions")
	}

	authorizer := rest.NewAuthorizer(cfg.AuthEnabled())

	// Notifications pushed to the browsers people subscribe, where the
	// installation allows it at all - which it ships not doing.
	push := appservice.NewPushService(settingsRepo, sqldb.NewPushSubscriptionRepository(db, cfg.Dialect)).
		WithSecrets(secrets)
	notifications.WithPush(push)

	// Built here rather than inline, because both the middleware that reads it and
	// the handler that clears it need the same instance - two would mean the
	// switch takes effect for one of them and not the other.
	maintenanceState := rest.CachedMaintenanceState(settingsService.Maintenance)

	// Order matters, and GoFr applies middleware in registration order:
	// security headers first so they are set even on a rejected request, then
	// the rate limit, then the cookie queue wrapping the two authentication
	// paths, and only then the UI.
	// And its end. Every other request finishes by itself, which is what lets the
	// HTTP server drain before exiting; an announcement stream does not, by
	// design, so a shutdown would sit out its whole timeout on connections that
	// are behaving exactly as intended. On the restart path that would be added
	// straight onto the time the application is unavailable.
	//
	// A second listener for the same signals GoFr handles. signal.Notify supports
	// that, and the alternative is reaching into how GoFr shuts down.
	go func() {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

		<-signals
		hub.Close()
	}()

	// Outermost, because everything after it is written for traffic that arrived
	// through the front door. While HTTPS is served from this process, GoFr's
	// plain port answers only the loopback address that front end dials from,
	// and sends the network to the encrypted address instead.
	//
	// The flag is set below, once the HTTPS listener is bound rather than once it
	// has been asked for: an installation whose port 443 was refused still serves
	// on the plain one, and redirecting it to a port with nothing behind it would
	// turn a warning in the log into an outage.
	var httpsFrontEnd atomic.Bool

	// A sign-in with the browser's Kerberos ticket, where a keytab is given. Read
	// once, at start, like a certificate's key: a keytab that cannot be read turns
	// the sign-in off and says so, rather than stopping an installation whose
	// passwords still work.
	var kerberosAcceptor *kerberos.Acceptor

	if cfg.KerberosKeytab != "" {
		acceptor, err := kerberos.Load(cfg.KerberosKeytab, cfg.KerberosServicePrincipal, app.Logger())
		if err != nil {
			app.Logger().Errorf("could not read the Kerberos keytab: %v; signing in with a ticket is off", err)
		} else {
			kerberosAcceptor = acceptor

			// Not "on" without a directory, which the sign-in screen is then
			// never offered - it is offered as soon as one is configured, without
			// a restart.
			if directoryConfigured {
				app.Logger().Infof("signing in with a Kerberos ticket of realm %s is on", acceptor.Realm())
			} else {
				app.Logger().Warnf("the Kerberos keytab of realm %s was read, but no directory is configured "+
					"to look a ticket's owner up in, so signing in with a ticket is offered to nobody "+
					"until one is configured under Settings", acceptor.Realm())
			}
		}
	}

	app.UseMiddleware(tlsserver.KeepThePlainPortLocal(httpsFrontEnd.Load, cfg.TLSPort))
	// Then the size of it, before anything below reads a body - which all of them
	// do. A request being sent to the encrypted address instead is not worth
	// measuring first.
	app.UseMiddleware(rest.LimitRequestBody())
	app.UseMiddleware(rest.SecurityHeaders(cfg.HSTSMaxAge))
	app.UseMiddleware(rest.NewRateLimiter(cfg.RateLimit, cfg.RateLimitWindow).
		WithTrustedProxies(cfg.TrustedProxies).
		WithLimits(limits.RateLimit).Middleware())
	// A program speaking the Model Context Protocol with no token at all is told
	// to authenticate, before the CSRF check below would call it a forgery.
	app.UseMiddleware(mcp.Gate(rest.APITokenHeader))
	// Before the authentication middleware, so a forged request is turned away
	// without a session ever being resolved for it.
	app.UseMiddleware(rest.CSRFMiddleware())
	app.UseMiddleware(rest.CookieMiddleware())
	// After both, so the ticket sign-in is inside the CSRF check and can set its
	// cookie like the others.
	app.UseMiddleware(rest.KerberosTicket(kerberosAcceptor))
	app.UseMiddleware(rest.SessionMiddleware(sessions))
	// Tokens are checked after sessions and only fill in when no session was
	// found, so a browser session always wins over a stray header.
	app.UseMiddleware(rest.APITokenMiddleware(apiTokens))

	// After both authentication paths, because the exemption for whoever
	// administers the installation needs to know who is calling - placed earlier
	// it would turn away the only people who can end maintenance mode. Before the
	// UI, so the assets are still served and the page can render the notice.
	app.UseMiddleware(rest.MaintenanceMiddleware(maintenanceState, authorizer))

	// After both authentication paths for the same reason: an administrative change is
	// recorded with who made it, and only once it has gone through.
	app.UseMiddleware(rest.AdministrationLog(adminLog, app.Logger()))

	// The two things this application says without being asked: that it is about
	// to restart into a new version, and that the account holding the connection
	// may suddenly do more, or less, than it could a moment ago. After the session
	// middleware, which is what makes a stream belong to somebody, and before the
	// interface, which would otherwise answer for a path it does not own.
	app.UseMiddleware(rest.EventStream(hub, auth, authorizer))

	if cfg.UIEnabled {
		// GoFr's AddStaticFiles only serves a directory from disk, which would
		// defeat the single-binary goal, so the embedded UI is installed as
		// middleware instead. The assets stay public: the sign-in form has to
		// be reachable before there is a session.
		// The served document carries this installation's own name and mark,
		// rather than the shipped defaults with a script correcting them a round
		// trip later.
		app.UseMiddleware(web.Handler(brandingFor(settingsService)))
	}

	// Read per request rather than cached, so changing the instance zone takes
	// effect at once instead of at the next restart.
	instanceTimezone := rest.InstanceTimezoneFunc(func(ctx context.Context) string {
		name, err := settingsService.Timezone(ctx)
		if err != nil {
			return model.DefaultTimezone
		}

		return name
	})

	// Backups of the whole installation, sealed with BACKUP_PASSPHRASE and kept in
	// BACKUP_DIR, on the schedule saved on their card, read in the installation's
	// timezone. deploy/OPERATION.md says where the folder belongs.
	backups := appservice.NewBackupService(settingsRepo,
		func(ctx context.Context, w io.Writer) (int64, error) {
			schema, err := sqldb.SchemaVersion(ctx, db)
			if err != nil {
				return 0, err
			}

			return sqldb.Dump(ctx, db, sqldb.BackupHeader{
				Application: version, Dialect: cfg.Dialect, Schema: schema, CreatedAt: time.Now().UTC(),
			}, w)
		},
		backup.NewDirectory(cfg.BackupDir), cfg.BackupPassphrase,
		func(ctx context.Context) *time.Location {
			zone, err := time.LoadLocation(instanceTimezone(ctx))
			if err != nil {
				return time.UTC
			}

			return zone
		})

	// In the language that asked, where there is one: an installation that has
	// named itself in German and is read in German is named so on the prompt of
	// the device a passkey is made on.
	instanceName := func(ctx *gofr.Context) string {
		return instanceNameIn(ctx, strings.TrimSpace(ctx.Param("lang")))
	}

	setupHandler := rest.NewSetupHandler(setup, authorizer)

	// Only where this process served an installer. On every other start there is
	// no token, and the claim then has no working path at all rather than one
	// guarded by a comparison against an empty string.
	if installerToken != "" {
		setupHandler = setupHandler.FromInstaller(installerToken, sessions)
	}

	// A password reset, and an account taken out of use, have to reach the
	// sessions as well: a cookie is not re-checked against the password that
	// opened it, so without this the account somebody was locked out of stays
	// open wherever it already was. An account's own and a contact's portal
	// account alike.
	resetEnds := rest.NewSessionEnder(func(ctx context.Context, userID uint) error {
		return sessions.LogoutOthers(ctx, userID, "")
	})

	// What this binary's migrations say about a database, which a connection is
	// measured against before it is saved or restarted into.
	chain := appconfig.NewChain(migration.Versions())

	handlers := v1.Handlers{
		Auth: rest.NewAuthHandler(sessions, authorizer, instanceName, instanceTimezone).
			WithMaintenance(maintenanceState).
			// The Android app's sign-in: it shows the web interface, and is
			// connected by a token's code rather than a password typed on a phone.
			WithTokens(apiTokens).
			// Only with a directory: a ticket names somebody, and the directory is
			// where that name becomes an account.
			WithKerberos(func() bool { return kerberosAcceptor != nil && ldapClient.Enabled() }),
		Users: rest.NewUserHandler(users, userDomain, authorizer, auth, instanceTimezone).
			WithSessionEnder(resetEnds).
			WithRecovery(recovery),
		Roles:    rest.NewRoleHandler(roles, authorizer),
		Catalog:  rest.NewTicketCatalogHandler(ticketCatalog, authorizer),
		Queues:   rest.NewQueueHandler(queues, authorizer),
		Tickets:  rest.NewTicketHandler(tickets, authorizer),
		Customer: rest.NewCustomerHandler(customers, authorizer).WithSessionEnder(resetEnds),
		Me: rest.NewMeHandler(auth, sessions, authorizer, instanceTimezone).WithPictures(pictures).
			WithOutgoing(outgoingMail.OutgoingMail),
		Push:     rest.NewPushHandler(push, authorizer),
		Tokens:   rest.NewAPITokenHandler(apiTokens, authorizer),
		LDAPSync: rest.NewLDAPSyncHandler(ldapSync, authorizer),
		Setup:    setupHandler,
		Logs:     rest.NewLogHandler(logs, authorizer),
		Restart: rest.NewRestartHandler(settingsService, authorizer, cfg, ds, applyLogLevel != nil, fileTelemetry).
			WithFileSchedule(fileSchedule).
			WithMigrationChain(chain).
			WithDirectorySync(ldapSync),
		Update: rest.NewUpdateHandler(authorizer,
			selfupdate.New(cfg.UpdateFeed, cfg.UpdateToken), hub, version, cfg.UpdateCheck).
			// Present only where the deployment added the overlay that runs it;
			// see deploy/compose.update.yaml for what that grants and why the
			// application is not the thing granted it.
			WithImageUpdater(imageupdate.New(os.Getenv("QUBITDESK_UPDATE_REQUESTS"))).
			WithConnection(ds).
			WithMigrationChain(chain),
		Backups:     rest.NewBackupHandler(backups, authorizer),
		Pictures:    rest.NewPictureHandler(pictures, authorizer),
		OutOfOffice: rest.NewOutOfOfficeHandler(userDomain, authorizer, instanceTimezone),
		Holidays:    rest.NewHolidayHandler(settingsService, authorizer),
		Sheets:      rest.NewSheetHandler(userSheets, roleSheets, authorizer),
		Passkeys: rest.NewPasskeyHandler(passkeys, sessions, authorizer, instanceName).
			WithMaintenance(maintenanceState).
			WithTimezone(instanceTimezone),
		OpenID: rest.NewOpenIDHandler(openIDSignIn, sessions, authorizer).
			WithMaintenance(maintenanceState).
			WithTimezone(instanceTimezone),
		Exports:  rest.NewExportHandler(appservice.NewAccountExportService(userRepo), authorizer),
		AdminLog: rest.NewAdminLogHandler(adminLog, authorizer),
		Settings: rest.NewSettingsHandler(settingsService, authorizer, limits,
			cfg.Dialect, cfg.Telemetry, version,
			ldapClient.Configure,
			func(ctx *gofr.Context, config model.LDAPConfig) error {
				return ldapClient.TestConnection(ctx, config)
			}).WithMaintenance(maintenanceState).
			WithAnnouncements(hub).
			WithLiveLogLevel(applyLogLevel, logs.Level).
			WithRunningConnection(ds).
			WithMigrationChain(chain).
			WithFileTelemetry(fileTelemetry).
			WithFileSchedule(fileSchedule).
			WithOpenIDCheck(openIDSignIn.Check),

		SysConfig: rest.NewSysConfigHandler(sysConfig, authorizer),
		Calendars: rest.NewCalendarHandler(calendars, authorizer),
		Levels:    rest.NewServiceLevelHandler(levels, authorizer),
		Macros:    rest.NewMacroHandler(appservice.NewMacroApplicationService(macroRepo, automationRefs), authorizer),
		Plans:     rest.NewExecPlanHandler(appservice.NewExecPlanApplicationService(planRepo), authorizer),
		Jobs: rest.NewJobHandler(
			appservice.NewJobApplicationService(jobRepo, macroRepo, planRepo, automationRefs), automation, authorizer),

		Notifications: rest.NewNotificationDefinitionHandler(appservice.NewNotificationDefinitionApplicationService(
			sqldb.NewNotificationDefinitionRepository(db, cfg.Dialect), automationRefs), authorizer),
		Told:      rest.NewNotificationHandler(notifications, authorizer),
		Templates: rest.NewResponseTemplateHandler(templates, authorizer),
		Addresses: rest.NewSystemAddressHandler(appservice.NewSystemAddressApplicationService(addressRepo, queueRepo),
			authorizer),
		MailAccounts: rest.NewMailAccountHandler(appservice.NewMailAccountApplicationService(
			mailAccountRepo, queueRepo, secrets, mailbox.Check).WithSignInProfiles(mailOAuth), mailIntake, authorizer),
		MailServer:     rest.NewMailServerHandler(outgoingMail, authorizer),
		MailFilters:    rest.NewMailFilterHandler(mailFilters, authorizer),
		MailOAuth:      rest.NewMailOAuthHandler(mailOAuth, authorizer),
		TicketSearches: rest.NewTicketSearchHandler(ticketSearches, authorizer),
		Fields:         rest.NewDynamicFieldHandler(appservice.NewDynamicFieldApplicationService(fieldRepo), authorizer),
		Widgets: rest.NewDashboardWidgetHandler(appservice.NewDashboardWidgetApplicationService(
			sqldb.NewDashboardWidgetRepository(db, cfg.Dialect), sqldb.NewTicketSearchRepository(db, cfg.Dialect)).
			WithRoleDashboards(sqldb.NewRoleDashboardRepository(db, cfg.Dialect), roleRepo),
			authorizer),
		FAQ:    rest.NewFAQHandler(faq, authorizer),
		Portal: rest.NewPortalHandler(tickets, authorizer),
		GeneralCatalog: rest.NewGeneralCatalogHandler(
			appservice.NewGeneralCatalogApplicationService(generalCatalogRepo), authorizer),
		ClassDefinitions: rest.NewClassDefinitionHandler(appservice.NewClassDefinitionApplicationService(
			generalCatalogRepo, classDefinitionRepo), authorizer),
		ConfigItems: rest.NewConfigItemHandler(configItems, authorizer),
		Links:       rest.NewLinkHandler(links, authorizer),
		Changes:     rest.NewChangeHandler(changes, workOrders, authorizer),
	}

	v1.RegisterRoutes(app, handlers)

	// The Model Context Protocol, for an assistant reading and working tickets
	// with its user's token. Last in the chain, behind the interface, which hands
	// every API path on: what comes before it - the limit, the token, the
	// maintenance switch - is what an API request meets, and this is one.
	assistant, err := mcp.Endpoint(v1.ToolRoutes(handlers), mcp.Server{Version: version, Logger: app.Logger()})
	if err != nil {
		die(restoreOutput, "cannot serve the MCP endpoint: %v", err)
	}

	app.UseMiddleware(assistant)

	// What a ticket is owed without anybody asking: a wait that is over moves
	// the ticket on, a lock that has run its time is freed, and a reminder that
	// has come is told. Every minute.
	app.AddCronJob("* * * * *", "ticket-housekeeping", func(ctx *gofr.Context) {
		moved, freed, err := tickets.Housekeep(ctx, time.Now())
		if err != nil {
			ctx.Logger.Errorf("ticket housekeeping: %v", err)

			return
		}

		if moved > 0 || freed > 0 {
			ctx.Logger.Infof("ticket housekeeping moved %d ticket(s) whose wait was over and freed %d lock(s)",
				moved, freed)
		}

		reminded, err := tickets.Remind(ctx, time.Now())
		if err != nil {
			ctx.Logger.Errorf("ticket reminders: %v", err)

			return
		}

		if reminded > 0 {
			ctx.Logger.Infof("ticket housekeeping reminded of %d ticket(s) whose reminder was due", reminded)
		}

		escalated, err := tickets.Escalate(ctx, time.Now())
		if err != nil {
			ctx.Logger.Errorf("ticket escalations: %v", err)

			return
		}

		if escalated > 0 {
			ctx.Logger.Infof("ticket housekeeping told %d ticket(s)' agents what their service level warns of", escalated)
		}
	})

	// The jobs whose time-based plans owe them a run. Every minute.
	app.AddCronJob("* * * * *", "automation-time-plans", func(ctx *gofr.Context) {
		ran, err := automation.RunDue(ctx, time.Now())
		if err != nil {
			ctx.Logger.Errorf("automation: %v", err)

			return
		}

		if ran > 0 {
			ctx.Logger.Infof("automation ran %d job(s) whose time had come", ran)
		}
	})

	// The mailboxes, read every minute: what arrived becomes tickets and
	// answers. A reading still running when the next minute comes is left to
	// finish rather than joined by a second.
	app.AddCronJob("* * * * *", "mail-intake", func(ctx *gofr.Context) {
		readings, err := mailIntake.ReadAll(ctx)
		if err != nil {
			ctx.Logger.Errorf("reading the mailboxes: %v", err)

			return
		}

		for _, reading := range readings {
			switch {
			case reading.Err != nil:
				ctx.Logger.Errorf("reading the mailbox %q: %v", reading.Name, reading.Err)
			case len(reading.Failed) > 0:
				ctx.Logger.Warnf("the mailbox %q: %d message(s) could not be taken in", reading.Name,
					len(reading.Failed))
			}

			if reading.Opened+reading.Answered > 0 {
				ctx.Logger.Infof("the mailbox %q opened %d ticket(s) and answered %d", reading.Name,
					reading.Opened, reading.Answered)
			}
		}
	})

	// What waits to go out by mail, handed to the outgoing server every minute,
	// as the intake reads what comes in: a server that answers slowly holds up
	// nobody's answer.
	mailOutbox := appservice.NewMailOutboxService(sqldb.NewMailOutboxRepository(db, cfg.Dialect),
		outgoingMail.ForSending, mailbox.Compose, mailbox.Recipients, mailbox.Send, mailbox.Temporary).
		WithNotifications(sqldb.NewNotificationMailRepository(db, cfg.Dialect), mailbox.ComposeNotification)

	app.AddCronJob("* * * * *", "mail-sending", func(ctx *gofr.Context) {
		report, err := mailOutbox.SendDue(ctx)
		if err != nil {
			ctx.Logger.Errorf("sending the mail that waits: %v", err)

			return
		}

		if report.Sent+report.Retried+report.Failed > 0 {
			ctx.Logger.Infof("mail sent: %d, to be tried again: %d, given up: %d",
				report.Sent, report.Retried, report.Failed)
		}
	})

	// What the agents were told, pushed to the browsers they subscribed. Every
	// minute, in the background rather than in the request that raised them: a
	// push service that answers slowly holds up nobody's save.
	app.AddCronJob("* * * * *", "send-notifications", func(ctx *gofr.Context) {
		sent, err := notifications.SendUnsent(ctx)
		if err != nil {
			ctx.Logger.Errorf("sending notifications: %v", err)
		}

		if sent > 0 {
			ctx.Logger.Debugf("sent %d notification(s)", sent)
		}
	})

	// A month of what the automation did, and no more.
	app.AddCronJob("10 3 * * *", "prune-job-runs", func(ctx *gofr.Context) {
		removed, err := automation.Prune(ctx)
		if err != nil {
			ctx.Logger.Errorf("pruning job runs: %v", err)

			return
		}

		if removed > 0 {
			ctx.Logger.Infof("pruned %d job run(s)", removed)
		}
	})

	// Expired sessions would otherwise accumulate forever.
	app.AddCronJob("0 3 * * *", "prune-expired-sessions", func(ctx *gofr.Context) {
		removed, err := sessions.PruneExpired(ctx)
		if err != nil {
			ctx.Logger.Errorf("pruning sessions: %v", err)

			return
		}

		if removed > 0 {
			ctx.Logger.Infof("pruned %d expired session(s)", removed)
		}
	})

	app.AddCronJob("* * * * *", "backup", scheduledBackup(backups, time.Now))

	// Directory reconciliation. Off unless a schedule is configured, because a
	// run deletes the accounts the directory no longer holds.
	if cfg.LDAPSyncSchedule != "" {
		app.Logger().Infof("directory reconciliation scheduled at %q", cfg.LDAPSyncSchedule)

		app.AddCronJob(cfg.LDAPSyncSchedule, "ldap-sync", scheduledSync(ldapSync, app.Metrics()))
	}

	if stop := startTLS(app.Logger(), appconfig.ServedPort(app.Config), cfg); stop != nil {
		httpsFrontEnd.Store(true)

		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), tlsShutdownGrace)
			defer cancel()

			if err := stop(ctx); err != nil {
				app.Logger().Errorf("stopping the HTTPS server: %v", err)
			}
		}()
	}

	// Run returns once GoFr's shutdown has finished with the requests under way,
	// or given up on them at SHUTDOWN_GRACE_PERIOD - since v1.62.0, before which it
	// returned as the stop began and main had to wait a second time itself. The
	// HTTPS front end is stopped by the deferred call above, so an answer on its
	// way through it has left the backend first.
	app.Run()
}

// sayingWhy hands each migration to GoFr unchanged, except that one which fails
// says so on the real console before GoFr ends the process.
//
// GoFr rolls a failed migration back and calls Fatal, and a Fatal goes through
// the pipe the log viewer reads - the loss the logsink package describes - so the
// reason could be gone before anything passed it on: measured, a start on a
// database already holding a table of the same name exited 1 with an empty log
// in one of its first two runs. A migration is this application's own, so it
// says why itself, past the pipe, while GoFr still has the rollback to do.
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

// registerBusinessMetrics declares the ones this application records itself.
//
// Declaring is not publishing, which is worth knowing before writing an alert
// against one of these. The registration creates the instrument; the exporter
// emits a series only once it has a value, so a fresh installation that has had
// no refused sign-in publishes no qubitdesk_signin_failures_total at all rather than
// publishing it as zero.
//
// So "nothing has gone wrong yet" and "this metric does not exist" are the same
// empty query result here. An alert has to treat an absent series as absent
// rather than as a healthy zero - absent() in Prometheus - and a dashboard panel
// is empty until the first event rather than flat at zero.
func registerBusinessMetrics(app *gofr.App) {
	m := app.Metrics()

	m.NewCounter(appservice.MetricSignInFailures,
		"Refused sign-ins with a password or a Kerberos ticket, by reason.")
	m.NewCounter(appservice.MetricDirectoryAccounts,
		"Accounts the directory synchronisation created or deleted.")
	m.NewCounter(appservice.MetricDirectoryRuns,
		"Scheduled directory synchronisations, by what each came to.")
	m.NewCounter(appservice.MetricTicketsOpened,
		"Tickets opened, by how they arrived.")
}

// tlsShutdownGrace bounds how long the HTTPS listener is given to drain.
const tlsShutdownGrace = 10 * time.Second

// startTLS puts a Let's Encrypt terminated HTTPS listener in front of GoFr's
// plain one, and returns its shutdown function.
//
// GoFr owns its listener and accepts only a static certificate pair, so
// automatic certificates are terminated in front of it and proxied to
// localhost, at backendPort.
//
// Returns nil when TLS is switched off and when it cannot start, which is not
// fatal: the process carries on over plain HTTP, and every way it can fail -
// no way to a certificate among them, which tlsserver.Start refuses itself - is
// reported in the one line the guides quote.
func startTLS(logger logging.Logger, backendPort int, cfg appconfig.Config) func(context.Context) error {
	if !cfg.TLSEnabled {
		logger.Warn(
			"TLS_ENABLED is false: traffic is served over plain HTTP. " +
				"Set TLS_ENABLED=true with TLS_DOMAINS to serve HTTPS with Let's Encrypt")

		return nil
	}

	stop, err := tlsserver.Start(tlsserver.Config{
		Domains:   cfg.TLSDomains,
		Email:     cfg.TLSEmail,
		CacheDir:  cfg.TLSCacheDir,
		HTTPSPort: cfg.TLSPort,
		HTTPPort:  cfg.HTTPPort,
		Backend:   fmt.Sprintf("127.0.0.1:%d", backendPort),
		Staging:   cfg.TLSStaging,
		CertFile:  cfg.TLSCertFile,
		KeyFile:   cfg.TLSKeyFile,
	}, logger)
	if err != nil {
		logger.Errorf("could not start HTTPS: %v; continuing without HTTPS", err)

		return nil
	}

	if cfg.TLSStaging {
		logger.Warn("TLS_STAGING is on: certificates come from Let's Encrypt's test " +
			"authority and browsers will not trust them")
	}

	return stop
}

// brandingFor answers what the instance is called, for the served document.
//
// Read per request, and deliberately not cached.
//
// It was cached for five seconds at first, on the reasoning that this is on the
// path of every page load. What that bought was one small SELECT of a table with
// a handful of rows; what it cost was that saving and reloading to look at the
// result showed the old one, which is exactly what somebody does immediately
// after saving. A correctness problem in the one workflow this feature has,
// traded for a query nobody would have noticed.
func brandingFor(settings *appservice.SettingsService) web.BrandingFunc {
	return func(ctx context.Context) web.Branding {
		branding, err := settings.Branding(ctx)
		if err != nil {
			// The database being unreachable is not a reason to serve no page. The
			// shipped title and mark are wrong but present, and every other screen
			// is about to report the real problem.
			return web.Branding{}
		}

		return web.Branding{
			// What the tab is called, which is the only title this document has.
			// The header's name is put there by the interface once it has loaded,
			// and the two are only the same until somebody sets them apart.
			Title: branding.TabName(),
		}
	}
}
