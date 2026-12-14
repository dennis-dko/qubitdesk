package rest

import (
	"strings"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/timepulse/internal/application/v1/common"
	appconfig "github.com/dennis-dko/timepulse/internal/infrastructure/config"
	"github.com/dennis-dko/timepulse/internal/support/apperror"
)

// DatasourceRequest is the administered database connection.
type DatasourceRequest struct {
	Dialect  string `json:"dialect"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	SSLMode  string `json:"sslMode"`
}

// datasource is the connection the card names, with an empty password standing
// for the one in force - for its own server and user only; see keptPassword. The
// test and the save both read it here, so a test cannot pass a connection the
// save would then write otherwise.
func (r DatasourceRequest) datasource(inForce appconfig.Datasource) appconfig.Datasource {
	ds := appconfig.Datasource{
		Dialect:  r.Dialect,
		Name:     r.Name,
		Host:     r.Host,
		Port:     r.Port,
		User:     r.User,
		Password: r.Password,
		SSLMode:  r.SSLMode,
	}

	if ds.Password == "" {
		ds.Password = keptPassword(ds, inForce)
	}

	return ds
}

// DatasourceSave is the connection the card saves, and whether whoever saves it
// has been asked about an empty database.
type DatasourceSave struct {
	DatasourceRequest

	// ConfirmEmpty says the sender was asked and agreed. An empty database, or a
	// SQLite file that is not there yet, becomes a new, empty installation at the
	// next start, and is kept only with this set - the maintainer chose on
	// 2026-12-03 for that to be confirmed rather than only said.
	ConfirmEmpty bool `json:"confirmEmpty"`

	// Version is what the card was filled with; see SettingsHandler.saving. It is
	// asked about before the database is: a save over somebody else's is refused
	// before anything is said about what the connection holds.
	Version string `json:"version"`
}

// DatasourceResponse reports the stored connection without its password.
type DatasourceResponse struct {
	DatasourceRequest

	HasPassword bool `json:"hasPassword"`

	// Active is what the running process is actually connected to, which
	// differs from the stored settings until the next restart.
	Active string `json:"active"`

	// Stored says whether the fields above came from anywhere. False on an
	// installation configured through the environment, where the screen has
	// nothing of its own to show and used to show nothing at all.
	Stored bool `json:"stored"`

	// Running is the connection this process opened, so a screen with nothing
	// stored can show what is in force instead of an empty form. No password:
	// the screen never receives one, and this is not the place to start.
	Running DatasourceRequest `json:"running"`

	// RunningHasPassword says the running connection has one, which HasPassword
	// says of the stored connection: enough for the card to show a filled box,
	// and never the password itself.
	RunningHasPassword bool `json:"runningHasPassword"`

	// RestartRequired is whether the connection on disk is another one than this
	// process opened, by the restart card's own rule - GoFr opens the database at
	// start-up, and swapping it under running requests is not safe, so a changed
	// one waits. See databasePending.
	RestartRequired bool `json:"restartRequired"`

	// Version is what the card sends back with a save: of the stored connection
	// as shown, the password only as whether there is one.
	Version string `json:"version"`
}

// Datasource handles GET /api/v1/settings/datasource.
func (h *SettingsHandler) Datasource(c *gofr.Context) (any, error) {
	if err := h.requireAdmin(c); err != nil {
		return nil, err
	}

	stored, ok := appconfig.LoadDatasource(appconfig.DatasourceFile)

	resp := DatasourceResponse{
		Active: h.activeDialect,
		Stored: ok,
		Running: DatasourceRequest{
			Dialect: h.running.Dialect,
			Name:    h.running.Name,
			Host:    h.running.Host,
			Port:    h.running.Port,
			User:    h.running.User,
			SSLMode: sslModeInForce(h.running.Dialect, h.running.SSLMode),
		},
		RunningHasPassword: h.running.Password != "",
	}

	resp.Version = datasourceVersion(stored, ok)

	if ok {
		resp.DatasourceRequest = DatasourceRequest{
			Dialect: stored.Dialect,
			Name:    stored.Name,
			Host:    stored.Host,
			Port:    stored.Port,
			User:    stored.User,
			SSLMode: sslModeInForce(stored.Dialect, stored.SSLMode),
		}
		resp.HasPassword = stored.Password != ""
		resp.RestartRequired = len(databasePending(h.running, stored)) > 0
	}

	return resp, nil
}

// SaveDatasource handles PUT /api/v1/settings/datasource.
//
// The connection is written to a file and takes effect on the next start; it
// is deliberately not swapped at run time.
func (h *SettingsHandler) SaveDatasource(c *gofr.Context) (any, error) {
	if err := h.requireAdmin(c); err != nil {
		return nil, err
	}

	var req DatasourceSave
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	h.saving.Lock()
	defer h.saving.Unlock()

	if err := common.RequireUnchanged(req.Version,
		datasourceVersion(appconfig.LoadDatasource(appconfig.DatasourceFile))); err != nil {
		return nil, toHTTPError(err)
	}

	ds := req.datasource(h.connectionInForce())

	if err := ds.Validate(); err != nil {
		// A refusal that names what is wrong - a dialect, an SSL mode - says so
		// here as it does when the connection is tested.
		if detail, ours := apperror.Detail(err); ours && detail.Code != "" {
			return nil, toHTTPError(err)
		}

		return nil, toHTTPError(apperror.Invalidf("%v", err).WithCode("datasourceInvalid"))
	}

	// Tried before it is kept, because a start that cannot reach it ends there.
	// The restart and the update ask the same before replacing the process, but a
	// start nobody pressed for - the host back after a power cut, the container
	// restarted by its runtime - asks nobody, and a typo saved here lay in the
	// file until then. The connection this process runs on needs no proof, so a
	// server down for a moment does not stop the card being saved unchanged.
	//
	// And what it holds is read, because a database that answers can still be one
	// that start cannot use; see refusedContents.
	var found appconfig.Contents

	if len(databasePending(h.running, ds)) > 0 {
		contents, err := appconfig.ChooseDatasource(c, ds, h.chain)
		if err != nil {
			if detail, ours := apperror.Detail(err); ours && detail.Code != "" {
				return nil, toHTTPError(err)
			}

			return nil, unreachableConnection(err)
		}

		if err := refusedContents(contents, req.ConfirmEmpty); err != nil {
			return nil, toHTTPError(err)
		}

		found = contents
	}

	if err := appconfig.SaveDatasource(appconfig.DatasourceFile, ds); err != nil {
		// A connection the driver would misread is refused by name. Only a file
		// that cannot be written is the server's fault.
		if detail, ours := apperror.Detail(err); ours && detail.Code != "" {
			return nil, toHTTPError(err)
		}

		return nil, toHTTPError(apperror.Internal(err))
	}

	// No message. There used to be one, written in English here, and the interface
	// showed it in preference to its own translated sentence - so the one screen
	// that is otherwise entirely German answered a successful save in English.
	// What to call this is the interface's business; what happened is this one's.
	//
	// Whether it waits for a restart is asked of what is now on disk, read back
	// the way the restart card reads it, so the two cannot answer differently.
	stored, _ := appconfig.LoadDatasource(appconfig.DatasourceFile)

	saved := map[string]any{
		"status":          "saved",
		"restartRequired": len(databasePending(h.running, stored)) > 0,
		"version":         datasourceVersion(stored, true),
	}

	// What the database holds, where it was read - so that an earlier version's
	// can be said to be brought up to this one at the next start.
	if found != "" {
		saved["contents"] = found
	}

	return saved, nil
}

// refusedContents answers a database the next start could not use as it is - a
// later version's schema, another application's tables, or an empty one while
// the installation is kept where its connection went up to v0.4.63, refused as
// the installer refuses them - and, unless whoever saves has confirmed it, an empty
// database or a SQLite file that is not there yet, where the next start sets up a
// new, empty installation instead of keeping the one in use. The installer asks
// nothing about those two: a new installation is what it is there for.
func refusedContents(contents appconfig.Contents, confirmed bool) error {
	if refusal := contents.Refusal(); refusal != nil {
		return refusal
	}

	switch contents {
	case appconfig.ContentsEmpty:
		if !confirmed {
			return apperror.Conflictf("the database is empty: the next start sets up a new, empty " +
				"installation in it; send confirmEmpty to keep it").WithCode("datasourceEmpty")
		}
	case appconfig.ContentsMissing:
		if !confirmed {
			return apperror.Conflictf("the file does not exist yet: the next start creates it as a new, " +
				"empty installation; send confirmEmpty to keep it").WithCode("datasourceFileMissing")
		}
	}

	return nil
}

// unreachableConnection answers a save of a connection the database did not
// answer: the sentence for the reader's language, and what the driver said folded
// under it.
func unreachableConnection(cause error) error {
	refusal := apperror.Conflictf("the database does not answer, so the connection was not saved; " +
		"a start would end on it").WithCode("datasourceUnreachable")

	return causedRefusal{reason: reasonOf(refusal), detail: cause.Error()}
}

// TestDatasource handles POST /api/v1/settings/datasource/test.
//
// It probes the connection without saving or switching to it, so the
// administrator can find a typo before restarting into a broken setting.
func (h *SettingsHandler) TestDatasource(c *gofr.Context) (any, error) {
	if err := h.requireAdmin(c); err != nil {
		return nil, err
	}

	var req DatasourceRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	ds := req.datasource(h.connectionInForce())

	contents, err := appconfig.ChooseDatasource(c, ds, h.chain)
	if err != nil {
		// A failed probe is information, not a server fault - so it comes back
		// as a 200 with the reason in it rather than as an error status.
		//
		// The reason travels the way a refusal does, because half of these are
		// refusals: a field left empty is a fixed complaint the interface can
		// name and translate, and only what the driver says back - "connection
		// refused", "password authentication failed" - is prose nobody can
		// anticipate. Both arrive here; the client shows whichever it can.
		return map[string]any{"ok": false, "error": probeFailure(err)}, nil
	}

	// What a save would refuse whatever it is told, the test reports as a
	// failure. An empty database is a success here: the test asks nothing, and
	// what it found is said beside it.
	if err := refusedContents(contents, true); err != nil {
		return map[string]any{"ok": false, "error": probeFailure(err)}, nil
	}

	// No message on the way out. What a success is called is the interface's
	// business and it has a translated sentence for it; this one was written
	// here in English and shown in preference to it, so a German screen
	// answered "connection established". A failure still carries its own text,
	// because what went wrong is not a fixed set of sentences code could
	// translate.
	return map[string]any{"ok": true, "contents": contents}, nil
}

// connectionInForce is the connection the card is filled from, and so the one an
// untouched password box stands for: the stored one, or, where nothing is stored
// - every installation configured through the environment - the one this process
// opened. Kept from the stored one alone, saving the card unchanged on a compose
// deployment wrote a connection with no password, which wins over the
// environment at the next start and could then not sign in to its own database.
func (h *SettingsHandler) connectionInForce() appconfig.Datasource {
	return nextConnection(h.running)
}

// nextConnection is the connection the next start opens, chosen as main chooses
// it: the stored one as it is on disk now, or the environment's where nothing is
// stored - taken as the one this process opened.
//
// That last holds where the environment is fixed when the process is made, as a
// container's is. A binary keeping its connection in configs/.env reads that file
// again at the next start, so a connection edited there by hand is not the one
// answered here: the start asks it first, and ends on one that does not work with
// the reason on the console of whoever edited the file. Left so on purpose, the
// maintainer's choice of 2026-12-14: reading the file here would be a second
// reading of GoFr's precedence, for a refusal on a screen that somebody already
// holding that console does not need.
func nextConnection(running appconfig.Datasource) appconfig.Datasource {
	if stored, ok := appconfig.LoadDatasource(appconfig.DatasourceFile); ok {
		return stored
	}

	return running
}

// sslModeInForce is the SSL mode a connection runs with, so the card can show it
// as a value: a PostgreSQL connection naming none runs with "disable", because
// that is what GoFr reads an absent DB_SSL_MODE as.
func sslModeInForce(dialect, mode string) string {
	if mode == "" && strings.EqualFold(dialect, "postgres") {
		return "disable"
	}

	return mode
}

// keptPassword is what an untouched password field stands for: the password of
// the connection the form was filled from, and only while the form still names
// that server and that user.
//
// The screen never receives a password, so leaving the field empty is how
// somebody keeps one. Kept for whatever the form named, it was also how somebody
// could collect it: change the host or the user, press "Test connection", and the
// stored password went to wherever the form now pointed - in clear text to a
// PostgreSQL server that asks for it that way, which lib/pq honours. A changed
// server or user is sent no password it was not given, and saving one stores
// none, so the next start does not carry it there either.
func keptPassword(ds, from appconfig.Datasource) string {
	if !sameAccount(ds, from) {
		return ""
	}

	return from.Password
}

// sameAccount reports whether two connections sign in as the same user on the
// same server, reading an empty port as the dialect's default the way the
// connection itself does. The database name is not part of it: a password
// belongs to a user on a server, whichever database they open there.
func sameAccount(a, b appconfig.Datasource) bool {
	return strings.EqualFold(a.Dialect, b.Dialect) &&
		strings.EqualFold(strings.TrimSpace(a.Host), strings.TrimSpace(b.Host)) &&
		appconfig.DefaultPortFor(a.Dialect, a.Port) == appconfig.DefaultPortFor(b.Dialect, b.Port) &&
		a.User == b.User
}

// datasourceVersion is the connection card's version: the stored connection as
// the card shows it, the password only as whether there is one, or that none is
// stored.
func datasourceVersion(stored appconfig.Datasource, ok bool) string {
	if !ok {
		return common.Version(false)
	}

	return common.Version(true, stored.Dialect, stored.Name, stored.Host, stored.Port, stored.User,
		sslModeInForce(stored.Dialect, stored.SSLMode), stored.Password != "")
}
