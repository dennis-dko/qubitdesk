package config

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	gofrconfig "gofr.dev/pkg/gofr/config"
	"gofr.dev/pkg/gofr/logging"

	// Registered for the connection test only. GoFr opens the application's
	// own connection; these let the settings screen probe a target before
	// anyone restarts into it. They are the same drivers GoFr uses, so a
	// successful probe means the real connection will work too - and their
	// parsers say what GoFr's connection string will be read as; see Misreading.
	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	_ "modernc.org/sqlite"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DatasourceFile is where the administered database connection is stored.
//
// It is a file, not a row in the database: the settings describe which
// database to open, so storing them inside that database would make it
// impossible to point the application somewhere else.
const DatasourceFile = "configs/datasource.json"

// Datasource is the administered database connection.
type Datasource struct {
	Dialect  string `json:"dialect"`
	Name     string `json:"name"`
	Host     string `json:"host,omitempty"`
	Port     string `json:"port,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	SSLMode  string `json:"sslMode,omitempty"`
}

// SupportedDialects are the databases this application can open, in the order
// they are offered.
//
// One list rather than a set of literals repeated per switch, because the same
// three names also have to appear in two dropdowns - the installer's and the
// Settings screen's - and nothing about a fourth being added would make anyone
// remember all four places. A test compares the markup against this.
func SupportedDialects() []string {
	return []string{"sqlite", "postgres", "mysql"}
}

// postgresSSLModes are the SSL modes lib/pq takes, spelt as it spells them.
var postgresSSLModes = []string{
	string(pq.SSLModeDisable), string(pq.SSLModeAllow), string(pq.SSLModePrefer),
	string(pq.SSLModeRequire), string(pq.SSLModeVerifyCA), string(pq.SSLModeVerifyFull),
}

// Validate reports why the connection cannot be used, if it cannot.
//
// The complaints name themselves rather than being prose. This is the one
// validation somebody meets constantly - it fires on every Test connection with
// a field still empty - and it used to answer "missing: host, user" in English,
// on a screen that was otherwise entirely German, beside labels that call those
// fields something else. A field this names is one the interface can mark and
// translate, because it is the name the payload uses.
func (d Datasource) Validate() error {
	switch strings.ToLower(d.Dialect) {
	case "sqlite":
		if strings.TrimSpace(d.Name) == "" {
			return apperror.InvalidFields("name")
		}

		return nil
	case "postgres", "mysql":
		var missing []string

		if strings.TrimSpace(d.Host) == "" {
			missing = append(missing, "host")
		}

		if strings.TrimSpace(d.Name) == "" {
			missing = append(missing, "name")
		}

		if strings.TrimSpace(d.User) == "" {
			missing = append(missing, "user")
		}

		// A port, not only a number: 70000 was saved and failed on connecting,
		// where the directory's port was already held to the same bounds.
		if d.Port != "" {
			if port, err := strconv.Atoi(d.Port); err != nil || port < 1 || port > model.MaxPort {
				missing = append(missing, "port")
			}
		}

		// All of them at once. Being told about the host, filling it in, and
		// then being told about the user is being told half of what is wrong -
		// and the port used to be checked only once the other three were
		// already right, so a form with an empty host and a port of "prod"
		// needed two attempts to learn both.
		if len(missing) > 0 {
			return apperror.InvalidFields(missing...)
		}

		// lib/pq takes these words, in lower case, and a mode it does not take
		// failed only when the connection string was read back, where Misreading
		// blamed quotes and backslashes in values that held neither. MySQL's mode
		// is GoFr's to read, and what it does not know of it means no TLS.
		if strings.EqualFold(d.Dialect, "postgres") && d.SSLMode != "" && !slices.Contains(postgresSSLModes, d.SSLMode) {
			modes := strings.Join(postgresSSLModes, ", ")

			return apperror.Invalidf("PostgreSQL knows no SSL mode %q; use one of %s", d.SSLMode, modes).
				WithCode("unsupportedSSLMode", d.SSLMode, modes)
		}

		return nil
	default:
		return apperror.Invalidf("unsupported dialect %q; use %s",
			d.Dialect, strings.Join(SupportedDialects(), ", ")).
			WithCode("unsupportedDialect", d.Dialect, strings.Join(SupportedDialects(), ", "))
	}
}

// configLocation is where GoFr looks for its .env files, and therefore where
// DatasourceFromEnvironment has to look too.
//
// Named exactly as GoFr names it, and unexported for the same reason it is a
// constant at all: it mirrors an internal decision of a dependency, it is
// resolved from the process working directory rather than from the binary, and
// nothing outside this package has any business asking. It was ConfigLocation,
// which was the tree's one instance of the stutter this project's own naming
// rule forbids - config.ConfigLocation - and it had no caller to justify being
// exported.
const configLocation = "./configs"

// DatasourceFromEnvironment reads the connection GoFr would assemble from its
// configuration, password included.
//
// Used to probe it before GoFr does. GoFr's failure here is a fatal from inside
// its migration step - "failed to create gofr_migration table, err: dial tcp" -
// which names the symptom and not the cause, and arrives through the pipe the
// log viewer reads from, moments before the process exits. Checking first turns
// that into a sentence naming the host and the actual refusal.
//
// The second return value is false when no dialect is configured, which is the
// case that sends the binary to its installer instead. That makes this the
// switch between installer and application, so it has to see exactly what GoFr
// will: .env, then the stage's own file, then real environment variables. GoFr's
// own reader is used rather than a second implementation of that precedence,
// because the two disagreeing would mean an installation that runs the
// installer and then connects somewhere else - or the reverse, which is worse.
func DatasourceFromEnvironment() (Datasource, bool) {
	cfg := gofrConfig()

	dialect := strings.TrimSpace(cfg.Get("DB_DIALECT"))
	if dialect == "" {
		return Datasource{}, false
	}

	return Datasource{
		Dialect:  dialect,
		Name:     strings.TrimSpace(cfg.Get("DB_NAME")),
		Host:     strings.TrimSpace(cfg.Get("DB_HOST")),
		Port:     strings.TrimSpace(cfg.Get("DB_PORT")),
		User:     strings.TrimSpace(cfg.Get("DB_USER")),
		Password: cfg.Get("DB_PASSWORD"),
		SSLMode:  strings.TrimSpace(cfg.Get("DB_SSL_MODE")),
	}.AsStored(), true
}

// Installer is what the first-run screen needs before GoFr exists.
type Installer struct {
	// HTTPPort is the port the application would have used, so the installer
	// answers where the operator already looked.
	HTTPPort string

	// SetupToken is SETUP_TOKEN, empty when one should be generated.
	SetupToken string

	// Prefill is whatever the environment already supplied. An operator who set
	// DB_HOST in a compose file but forgot DB_DIALECT should not retype the
	// rest.
	Prefill Datasource
}

// InstallerSettings reads the few settings the first-run screen needs.
//
// Separate from Load because that takes GoFr's config, and GoFr cannot be
// constructed before the database question is answered - which is the question
// the installer exists to answer.
func InstallerSettings() Installer {
	cfg := gofrConfig()

	return Installer{
		HTTPPort:   strconv.Itoa(ServedPort(cfg)),
		SetupToken: strings.TrimSpace(cfg.Get("SETUP_TOKEN")),
		Prefill: Datasource{
			Dialect: strings.TrimSpace(cfg.Get("DB_DIALECT")),
			Name:    strings.TrimSpace(cfg.Get("DB_NAME")),
			Host:    strings.TrimSpace(cfg.Get("DB_HOST")),
			Port:    strings.TrimSpace(cfg.Get("DB_PORT")),
			User:    strings.TrimSpace(cfg.Get("DB_USER")),
			SSLMode: strings.TrimSpace(cfg.Get("DB_SSL_MODE")),
		},
	}
}

// gofrConfig reads the .env layering the way GoFr will, with a logger that
// discards: this runs before the application has said anything, and "Loaded
// config from file" twice in the first two lines invites the reader to look for
// a bug that is not there.
func gofrConfig() Provider {
	location := ""
	if _, err := os.Stat(configLocation); err == nil {
		location = configLocation
	}

	return gofrconfig.NewEnvFile(location, logging.NewFileLogger(""))
}

// LoadDatasource reads the administered connection, if one has been saved.
func LoadDatasource(path string) (Datasource, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Datasource{}, false
	}

	var ds Datasource
	if err := json.Unmarshal(raw, &ds); err != nil {
		return Datasource{}, false
	}

	if ds.Dialect == "" {
		return Datasource{}, false
	}

	return ds, true
}

// AsStored is the connection the way SaveDatasource writes it, and so the way the
// next start reads it back.
//
// SQLite is a local file and uses none of the server fields. Clearing them keeps
// a password from a previous server connection from lingering in the file long
// after it stopped being used - and whoever goes on with the value in hand, as
// the application does after its installer, has to clear them too, or it holds
// fields the file does not and the restart card reads that as a change waiting.
func (d Datasource) AsStored() Datasource {
	if strings.EqualFold(d.Dialect, "sqlite") {
		d.Host, d.Port, d.User, d.Password, d.SSLMode = "", "", "", "", ""
	}

	return d
}

// SaveDatasource writes the connection for the next start.
//
// Not one the driver would read otherwise than it is written here: the next
// start would open it as the driver reads it, with another password or another
// database than the one typed. See Misreading.
func SaveDatasource(path string, ds Datasource) error {
	if err := ds.Validate(); err != nil {
		return err
	}

	if err := Misreading(ds); err != nil {
		return err
	}

	ds = ds.AsStored()

	// 0700, to match the file it is being made for. The file is 0600 because it
	// holds a database password, and a directory anybody may list is a directory
	// that says where the password is kept and under what name - which is most of
	// what somebody looking for it needs. Nothing legitimate reads this as another
	// user: the application writes it and the application reads it back at start.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(ds, "", "  ")
	if err != nil {
		return err
	}

	// Written whole beside the file and moved over it, never written in place.
	// os.WriteFile empties a file before it writes, so a save that failed part way
	// - a full disk - left the working connection cut off in the middle, and the
	// next start served the installer as if nothing had been configured. A rename
	// replaces the file whole or not at all. A name of its own for each save, so
	// two at once cannot empty each other's copy before it is moved; CreateTemp
	// makes it 0600, which the file needs because it holds a database password.
	staged, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}

	// Once the rename has happened the name is gone and this removes nothing.
	defer func() { _ = os.Remove(staged.Name()) }()

	if _, err := staged.Write(raw); err != nil {
		_ = staged.Close()

		return err
	}

	// On the disk before the rename: the rename can be recorded before the data
	// it points at, and a power cut between the two leaves an empty file - after
	// which the next start serves the installer as if nothing had been configured.
	if err := staged.Sync(); err != nil {
		_ = staged.Close()

		return err
	}

	if err := staged.Close(); err != nil {
		return err
	}

	return os.Rename(staged.Name(), path)
}

// ProbeDatasource opens the connection and runs a trivial query.
//
// All the start asks, and Misreading is not part of it: an installation that has
// been running on a misread connection keeps its data where that connection took
// it, and refusing to start would cut it off from that data - so main says it
// instead. Everywhere a connection is being chosen, ChooseDatasource refuses it.
//
// The connection is opened and closed here rather than handed to the
// application: this is a probe, not a switch.
func ProbeDatasource(ctx context.Context, ds Datasource) error {
	if err := ds.Validate(); err != nil {
		return err
	}

	db, err := openAndProbe(ctx, ds)
	if err != nil {
		return err
	}

	return db.Close()
}

// openDatabase opens the connection with the driver GoFr will use, after making
// a SQLite file that is not there yet readable only by the user the process
// runs as.
//
// On SQLite the file is the installation - every account, every password hash,
// every recorded hour - and the driver makes a new one 0644, and its -wal and
// -shm after it, so anybody with an account on the machine could copy it while
// the file naming a server's password is written 0600. An empty file is a
// database the driver opens as new, and the two beside it take its mode - both
// measured with modernc.org/sqlite v1.64.0. Made before the driver opens it
// rather than tightened afterwards, because whoever opens a file in between
// keeps reading it however its mode changes later.
func openDatabase(ds Datasource) (*sql.DB, error) {
	driver, dsn, err := driverDSN(ds)
	if err != nil {
		return nil, err
	}

	// O_EXCL, so a file already there - an installation in use - is never
	// touched. A name holding ? or # may be cut there by the driver, which would
	// then open another file than this one names, so that one is left to the
	// driver; so is any failure to make the file, which the driver meets in
	// turn and reports in the words it always has.
	if driver == "sqlite" && !strings.ContainsAny(ds.Name, "?#") {
		if made, err := os.OpenFile(ds.SQLiteFile(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err == nil {
			_ = made.Close()
		}
	}

	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("cannot open the connection: %w", err)
	}

	return db, nil
}

// openAndProbe opens the connection and runs a trivial query, and hands the
// connection back open for whoever has more to ask of it.
func openAndProbe(ctx context.Context, ds Datasource) (*sql.DB, error) {
	db, err := openDatabase(ds)
	if err != nil {
		return nil, err
	}

	probeCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	if err := db.PingContext(probeCtx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("cannot reach the database: %w", err)
	}

	// A ping can succeed against a server while the named database is missing
	// or unreadable, so a real statement is issued too.
	if _, err := db.ExecContext(probeCtx, "SELECT 1"); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("connected, but the database is not usable: %w", err)
	}

	return db, nil
}

// testTimeout keeps an unreachable host from holding the request open.
const testTimeout = 8 * time.Second

// OpenDatasource opens the connection the application would, for a command that
// works on its database beside a running server rather than as one - GoFr
// cannot be started for that, because its start refuses a port the server
// already holds. It pings before handing the connection over, so an unreachable
// database is said at once rather than at the first statement.
func OpenDatasource(ctx context.Context, ds Datasource) (*sql.DB, error) {
	db, err := openDatabase(ds)
	if err != nil {
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("cannot reach the database: %w", err)
	}

	return db, nil
}

// SecretKeyFromEnvironment is SECRET_KEY where the application reads it - the
// environment, or the configuration files GoFr would load - for a command that
// starts no application and still has to read what the key sealed.
func SecretKeyFromEnvironment() string {
	return gofrConfig().Get("SECRET_KEY")
}

// driverDSN builds the driver name and connection string for a probe.
//
// The port comes from DefaultPortFor rather than being defaulted per branch here,
// which is what lets this claim to probe the connection GoFr will open: the same
// function fills it in for GoFr, in ApplyDatasource.
func driverDSN(ds Datasource) (driver, dsn string, err error) {
	port := DefaultPortFor(ds.Dialect, ds.Port)

	switch strings.ToLower(ds.Dialect) {
	case "sqlite":
		return "sqlite", "file:" + ds.SQLiteFile(), nil
	case "postgres":
		sslMode := ds.SSLMode
		if sslMode == "" {
			sslMode = "disable"
		}

		// connect_timeout, which GoFr's string does not carry, because it is the
		// only bound lib/pq puts on connecting: its Driver has no OpenConnector, so
		// database/sql connects through it without the probe's context, and the
		// handshake has no deadline but this one. Without it a server that takes
		// the connection and never answers held the probe for as long as it liked.
		return "postgres", fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s connect_timeout=%d",
			quotePostgres(ds.Host), quotePostgres(port), quotePostgres(ds.User), quotePostgres(ds.Password),
			quotePostgres(ds.Name), quotePostgres(sslMode), int(testTimeout/time.Second)), nil
	case "mysql":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true",
			ds.User, ds.Password, ds.Host, port, ds.Name)

		if tls := mysqlTLSParam(ds.SSLMode); tls != "" {
			dsn += "&" + tls
		}

		return "mysql", dsn, nil
	default:
		return "", "", fmt.Errorf("unsupported dialect %q", ds.Dialect)
	}
}

// Misreading refuses a connection the driver would read otherwise than it was
// typed, and answers nil for one it reads as it stands.
//
// driverDSN writes the connection string the way GoFr will, because a probe that
// connected differently would not be a probe. So no probe can see this: it
// connects exactly as wrongly as GoFr will, and succeeds where GoFr will. The
// string is read back by the driver's own parser instead, and what comes out is
// compared with what went in.
//
// GoFr writes MySQL's values as they are, and a colon in the user, a question
// mark in the database's name and an IPv6 address without its brackets do not
// survive that. PostgreSQL's it has quoted since v1.65.0, apart from a value that
// already looks quoted - see quotePostgres - so what is left to refuse there is a
// value typed with quotes or escapes of its own. Up to v1.64.0 it quoted nothing,
// which is why this exists: an empty password took "dbname=qubitdesk" for itself,
// and against a server that asks for none the application created its tables in
// the database named after the account while its log named the one it had been
// given.
//
// The host is not compared for PostgreSQL: "h1,h2" is a list the driver fails
// over between, and reads back as its first entry by design.
func Misreading(ds Datasource) error {
	driver, dsn, err := driverDSN(ds)
	if err != nil {
		return err
	}

	switch driver {
	case "postgres":
		read, err := pq.NewConfig(dsn)

		// lib/pq refuses a handful of PG* environment variables, and the real
		// connection fails on them just the same - with words that name the
		// variable, which the probe passes on. Calling that a misreading of what
		// was typed would send somebody to look at their password.
		if err != nil && strings.HasPrefix(err.Error(), "pq: environment variable") {
			return nil
		}

		if err != nil || read.User != ds.User || read.Password != ds.Password || read.Database != ds.Name {
			return postgresMisread()
		}
	case "mysql":
		read, err := mysql.ParseDSN(dsn)

		if err != nil || read.User != ds.User || read.Passwd != ds.Password || read.DBName != ds.Name ||
			read.Addr != ds.Host+":"+DefaultPortFor(ds.Dialect, ds.Port) {
			return apperror.Invalidf("MySQL would not receive this connection as typed: GoFr " +
				"writes it without escaping, and a colon in the user, a question mark or a slash " +
				"in the database's name, or an IPv6 address without its square brackets does " +
				"not survive that").WithCode("mysqlMisread")
		}
	}

	return nil
}

// postgresMisread is Misreading's refusal for a PostgreSQL value the driver
// would read otherwise.
func postgresMisread() error {
	return apperror.Invalidf("PostgreSQL would not receive this connection as typed: where a " +
		"user, a password or a database's name is in single quotes, or has a backslash before a " +
		"space, a quote or a backslash, GoFr passes the value on unchanged and PostgreSQL reads " +
		"it without those quotes and backslashes").
		WithCode("postgresMisread")
}

// mysqlTLSParam maps a stored SSL mode onto the DSN parameter the MySQL driver
// reads, the way GoFr does.
//
// The second half of the same mistake DefaultPortFor fixes. DB_SSL_MODE reads
// like a PostgreSQL setting and the comment beside it used to say so, but GoFr
// appends a tls= parameter for MySQL as well - so a MySQL deployment asking for
// TLS was proven over a plaintext connection here and then opened over TLS by
// GoFr. A check that connects differently from the thing it is checking is not a
// check.
//
// verify-ca and verify-full are the one case this cannot mirror exactly: GoFr
// registers a TLS config built from DB_TLS_CA_CERT under its own name, and
// reproducing that here would mean loading and parsing the operator's CA a
// second time, in a probe, to answer a question GoFr will answer properly a
// moment later. The probe uses skip-verify for those, which proves the server is
// reachable, speaks TLS and accepts the credentials - everything except the
// certificate's provenance, which is left to the start-up that actually enforces
// it.
func mysqlTLSParam(sslMode string) string {
	switch strings.ToLower(strings.TrimSpace(sslMode)) {
	case "preferred":
		return "tls=preferred"
	case "require", "true", "skip-verify", "verify-ca", "verify-full":
		return "tls=skip-verify"
	default:
		// "disable", "false", empty, and anything GoFr does not recognise - all
		// of which leave GoFr's DSN without a tls parameter too.
		return ""
	}
}

// DefaultPortFor fills in the port a dialect is served on, when none was given.
//
// It exists because GoFr and this package disagreed, silently and in the worst
// possible direction. GoFr defaults DB_PORT to 3306 for *every* dialect - the
// 5432 it knows about is applied only to the "supabase" dialect - while the
// pre-flight probe here defaulted PostgreSQL to 5432 and its own comment claimed
// to mirror GoFr. So a PostgreSQL deployment that set everything but the port
// passed the probe on 5432 and GoFr then dialled 3306, which is exactly the
// opaque mid-migration failure the probe was written to prevent: the check that
// exists to explain the problem was the one thing that said it was fine.
//
// One answer for both, resolved here and exported to GoFr by ApplyDatasource, so
// the port that was proven is the port that gets used.
func DefaultPortFor(dialect, port string) string {
	if strings.TrimSpace(port) != "" {
		return port
	}

	switch strings.ToLower(dialect) {
	case "postgres":
		return "5432"
	case "mysql":
		return "3306"
	default:
		// SQLite has no port, and an unsupported dialect is refused by Validate
		// long before anything dials anywhere.
		return ""
	}
}

// ApplyDatasource exports the connection as the environment variables GoFr
// reads when it builds its own configuration.
//
// It must run *before* gofr.New(). GoFr lets real environment variables win
// over the values in its .env files, which is what makes this override work
// without touching GoFr's API.
func ApplyDatasource(ds Datasource) error {
	values := map[string]string{
		"DB_DIALECT": strings.ToLower(ds.Dialect),
		"DB_NAME":    ds.Name,
	}

	if ds.Host != "" {
		values["DB_HOST"] = ds.Host
	}

	// Filled in rather than passed through: an empty port here means GoFr falls
	// back to 3306 whatever the dialect, so leaving it out is how a PostgreSQL
	// deployment ends up dialling MySQL's port. See DefaultPortFor.
	if port := DefaultPortFor(ds.Dialect, ds.Port); port != "" {
		values["DB_PORT"] = port
	}

	if ds.User != "" {
		values["DB_USER"] = ds.User
	}

	if ds.Password != "" {
		values["DB_PASSWORD"] = ds.Password
	}

	if ds.SSLMode != "" {
		values["DB_SSL_MODE"] = ds.SSLMode
	}

	for key, value := range values {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}

	return nil
}
