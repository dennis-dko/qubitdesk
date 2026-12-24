package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/lib/pq"
)

// Contents is what a database holds, said the way the next start's migrations
// would meet it.
type Contents string

// What a database can hold. Two can be switched to as they are, two become a new
// installation - which the settings card keeps only once somebody has said so,
// and the installer is there to make - and three not at all.
const (
	// ContentsCurrent is this version's own schema.
	ContentsCurrent Contents = "current"

	// ContentsOlder is an earlier version's schema, which the next start brings up
	// to this one - after which the earlier version can no longer use it.
	ContentsOlder Contents = "older"

	// ContentsNewer is a later version's schema. GoFr runs only the migrations
	// above the newest one applied, so the start runs nothing and this version
	// meets tables it was not written for, without a word in the log.
	ContentsNewer Contents = "newer"

	// ContentsEmpty holds no tables but GoFr's own bookkeeping: the next start
	// sets up a new installation there, with none of the accounts, tickets or
	// customers of the one in use.
	ContentsEmpty Contents = "empty"

	// ContentsMissing is a SQLite file that does not exist yet, which the next
	// start creates as a new, empty installation - and which a mistyped name
	// looks exactly like.
	ContentsMissing Contents = "missing"

	// ContentsForeign holds tables that are not QubitDesk's. The first migration
	// creates a table under a name already taken, GoFr rolls it back and ends the
	// process, and the installation does not come back to be put right.
	ContentsForeign Contents = "foreign"

	// ContentsElsewhere is empty, while the database the same connection reached
	// up to v0.4.63 holds a QubitDesk installation - which is where an
	// installation that ran on an empty PostgreSQL password, or one ending in a
	// backslash, keeps its data; see reachedBefore. The next start would set up a
	// new installation here and leave that one where it is, so the start refuses
	// it, the maintainer's choice of 2026-12-14, and so does everything that
	// chooses a connection.
	ContentsElsewhere Contents = "elsewhere"
)

// Refusal is why a connection to a database holding c is not kept, or nil where
// the start can use it: a later version's schema, which this version would run
// against blind, another application's tables, which end the start on its first
// migration, and an empty database while the one its connection reached up to
// v0.4.63 holds the installation, which the start refuses. The settings card and
// the installer refuse with it, on their test as on their save, so what it says
// has to be true of each.
func (c Contents) Refusal() error {
	switch c {
	case ContentsNewer:
		return apperror.Conflictf("the database holds a newer version of QubitDesk than this one, " +
			"which this version cannot use").WithCode("datasourceNewerSchema")
	case ContentsForeign:
		return apperror.Conflictf("the database holds tables that are not QubitDesk's, so QubitDesk " +
			"could not set itself up in it").WithCode("datasourceForeign")
	case ContentsElsewhere:
		return apperror.Conflictf("the database is empty, while the one this connection reached up to " +
			"v0.4.63 - usually the one named after the account - holds a QubitDesk installation; name " +
			"that database, or use an account of its own for this one").WithCode("datasourceElsewhere")
	default:
		return nil
	}
}

// Chain is what this binary's migration chain says about any database: the
// version every QubitDesk database records first, and the newest one it carries.
type Chain struct {
	first, newest int64
}

// NewChain reads both bounds out of the chain's versions, so that nobody hands
// the two over the wrong way round.
func NewChain(versions []int64) Chain {
	if len(versions) == 0 {
		return Chain{}
	}

	return Chain{first: slices.Min(versions), newest: slices.Max(versions)}
}

// Newest is the newest migration the chain carries, and zero for a chain nobody
// attached.
func (c Chain) Newest() int64 {
	return c.newest
}

// gofrsOwn are the tables GoFr's migrator keeps for itself. It creates both
// before the first migration runs, so a database holding nothing else has had
// nothing set up in it.
var gofrsOwn = []string{"gofr_migrations", "gofr_migration_locks"}

// InspectDatasource tries a connection and says what the database behind it
// holds, measured against chain.
//
// It creates nothing. The probe opens a SQLite file the way the driver does, and
// the driver creates one that is not there - so a mistyped name passed every
// check, and the next start set up a new, empty installation in a file nobody
// meant to name. A file that is not there is reported as missing instead, once
// the folder it would be made in is known to exist: a start that cannot make the
// file ends on it.
//
// Misreading is not asked here, because the restart does not ask it - main does
// not either, and refuses nothing it would let through. A connection somebody is
// choosing goes through ChooseDatasource.
func InspectDatasource(ctx context.Context, ds Datasource, chain Chain) (Contents, error) {
	if err := ds.Validate(); err != nil {
		return "", err
	}

	if strings.EqualFold(ds.Dialect, sqldb.DialectSQLite) {
		file := ds.SQLiteFile()

		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			folder := filepath.Dir(file)

			if info, err := os.Stat(folder); err != nil || !info.IsDir() {
				return "", fmt.Errorf("cannot reach the database: the folder %s it would be made in does not exist", folder)
			}

			return ContentsMissing, nil
		}
	}

	db, err := openAndProbe(ctx, ds)
	if err != nil {
		return "", err
	}

	defer func() { _ = db.Close() }()

	readCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	contents, err := contentsOf(readCtx, db, strings.ToLower(ds.Dialect), chain)
	if err != nil || contents != ContentsEmpty {
		return contents, err
	}

	if before, ok := reachedBefore(ds); ok && holdsAnInstallation(ctx, before, chain) {
		return ContentsElsewhere, nil
	}

	return contents, nil
}

// LeftBehind names the database an installation is kept in when ds is the
// connection it ran on up to v0.4.63 and the database ds names is empty, and
// answers "" for every other connection. One it cannot apply to is answered
// without opening anything, so a start pays for the question only where it might
// end on it. The error is a database ds names that answers and cannot be read.
func LeftBehind(ctx context.Context, ds Datasource, chain Chain) (string, error) {
	before, ok := reachedBefore(ds)
	if !ok {
		return "", nil
	}

	contents, err := InspectDatasource(ctx, ds, chain)
	if err != nil || contents != ContentsElsewhere {
		return "", err
	}

	return before.Name, nil
}

// reachedBefore is the database a connection reached up to v0.4.63 where that
// is not the one it names, and false where it is.
//
// GoFr wrote PostgreSQL's values unquoted until v1.65.0, in the string below, so
// a value could take the next one for itself: an empty password, or one ending
// in a backslash, read "dbname=..." as part of itself and the connection named
// no database. So what the driver - the same release as then - reads from that
// string is asked rather than reasoned about, PGDATABASE included, and where it
// names no database the server opened the one named after the account.
func reachedBefore(ds Datasource) (Datasource, bool) {
	if !strings.EqualFold(ds.Dialect, "postgres") {
		return Datasource{}, false
	}

	// GoFr reads an absent DB_SSL_MODE as disable.
	sslMode := ds.SSLMode
	if sslMode == "" {
		sslMode = string(pq.SSLModeDisable)
	}

	read, err := pq.NewConfig(fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		ds.Host, DefaultPortFor(ds.Dialect, ds.Port), ds.User, ds.Password, ds.Name, sslMode))
	if err != nil {
		// Unreadable then as now, so that connection reached no database at all.
		return Datasource{}, false
	}

	before := ds
	before.Name = read.Database

	if before.Name == "" {
		before.Name = read.User
	}

	return before, before.Name != "" && before.Name != ds.Name
}

// holdsAnInstallation reports whether the database ds reaches holds QubitDesk's
// tables, of this version or another.
//
// One that cannot be opened holds none, and that is an answer rather than a
// failure: the usual reason is that there is no such database, because nothing
// was ever left there. One that opens and cannot be read is answered the same, so
// a start goes on as it did before this was asked.
func holdsAnInstallation(ctx context.Context, ds Datasource, chain Chain) bool {
	db, err := openAndProbe(ctx, ds)
	if err != nil {
		return false
	}

	defer func() { _ = db.Close() }()

	readCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	contents, err := contentsOf(readCtx, db, strings.ToLower(ds.Dialect), chain)

	return err == nil && (contents == ContentsCurrent || contents == ContentsOlder || contents == ContentsNewer)
}

// ChooseDatasource is InspectDatasource for a connection somebody is choosing -
// on the settings card or in the installer - which first refuses one the driver
// would read otherwise than it was typed. No query can show that: the probe
// writes the connection the way GoFr does, so it reaches whatever GoFr would.
// Then one the start could use but for its account; see mayCreateTables.
func ChooseDatasource(ctx context.Context, ds Datasource, chain Chain) (Contents, error) {
	if err := ds.Validate(); err != nil {
		return "", err
	}

	if err := Misreading(ds); err != nil {
		return "", err
	}

	contents, err := InspectDatasource(ctx, ds, chain)
	if err != nil || contents.Refusal() != nil {
		return contents, err
	}

	return contents, mayCreateTables(ctx, ds)
}

// mayCreateTables refuses a PostgreSQL account that cannot make a table in its
// database. GoFr makes its own at every start if it is not there, and PostgreSQL
// refuses that even where it is, so the start ends on a connection that has
// answered everything else - and since version 15 only the owner of a database
// may, as it ships.
//
// Tried the way GoFr does it and taken back, rather than asked for as a right,
// because a server that only follows another refuses it as well. The other two are
// not asked: SQLite has no accounts, and MySQL would keep the table, because it
// commits every schema statement by itself.
func mayCreateTables(ctx context.Context, ds Datasource) error {
	if !strings.EqualFold(ds.Dialect, "postgres") {
		return nil
	}

	db, err := openAndProbe(ctx, ds)
	if err != nil {
		return err
	}

	defer func() { _ = db.Close() }()

	tryCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	tx, err := db.BeginTx(tryCtx, nil)
	if err != nil {
		return err
	}

	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(tryCtx, "CREATE TABLE IF NOT EXISTS gofr_migrations (version BIGINT)"); err != nil {
		return apperror.Conflictf("the account %q cannot create tables in the database, and every start "+
			"ends on that; make it the database's owner, or grant it CREATE on the schema: %s", ds.User, err).
			WithCode("datasourceMayNotCreate", ds.User, err.Error())
	}

	return nil
}

// contentsOf reads which of the kinds a database is.
//
// Tables without a migrations table of their own are foreign whatever the chain
// says, so that a chain nobody attached cannot pass another application's
// database as this version's: with no first migration to compare, every
// QubitDesk database reads as foreign too, which is loud rather than wrong.
func contentsOf(ctx context.Context, db sqldb.DB, dialect string, chain Chain) (Contents, error) {
	tables, err := sqldb.Tables(ctx, db, dialect)
	if err != nil {
		return "", fmt.Errorf("connected, but the tables could not be read: %w", err)
	}

	gofrs := func(name string) bool {
		return slices.ContainsFunc(gofrsOwn, func(own string) bool { return strings.EqualFold(own, name) })
	}

	recordsMigrations := slices.ContainsFunc(tables, func(name string) bool {
		return strings.EqualFold(name, "gofr_migrations")
	})
	holdsOthers := slices.ContainsFunc(tables, func(name string) bool { return !gofrs(name) })

	var first, newest int64

	if recordsMigrations {
		if first, err = sqldb.FirstMigration(ctx, db); err != nil {
			return "", err
		}

		if newest, err = sqldb.SchemaVersion(ctx, db); err != nil {
			return "", err
		}
	}

	switch {
	case !holdsOthers && newest == 0:
		return ContentsEmpty, nil
	case !holdsOthers, !recordsMigrations, first != chain.first:
		// Migrations recorded with none of their tables is a database nothing
		// could start on either.
		return ContentsForeign, nil
	case newest > chain.newest:
		return ContentsNewer, nil
	case newest < chain.newest:
		return ContentsOlder, nil
	default:
		return ContentsCurrent, nil
	}
}

// SQLiteFile is the file a SQLite connection names, as GoFr spells it: the name
// with one .db at its end, relative to the working directory - so a name with
// the .db and one without are the same file.
func (d Datasource) SQLiteFile() string {
	return strings.TrimSuffix(d.Name, ".db") + ".db"
}
