package rest

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/restart"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// RestartHandler reports what is waiting for a restart, and performs one.
//
// Several settings here are read only while the application starts: the database
// connection, the log level, the metrics port and the trace exporter. Storing
// them from a screen and then asking somebody to find a shell is most of the way
// to not having administered them at all.
//
// What is pending is worked out here rather than in the interface, because it is
// the same comparison the interface would have to make and there is no second
// place it can be right in.
type RestartHandler struct {
	settings *service.SettingsService
	authz    *Authorizer

	// active is what this process actually started with. Stored settings that
	// differ from it are what "pending" means.
	active appconfig.Config

	// running is the connection this process opened, which is not the same thing
	// as the file that is on disk now - the file is what the settings screen
	// writes, and the point of the comparison is the difference between them.
	//
	// Kept as its own field rather than read from active, which carries only the
	// dialect: everything else about the connection is exported into GoFr's
	// environment and never comes back.
	running appconfig.Datasource

	// chain is what this binary's migrations say about a database; see
	// WithMigrationChain.
	chain appconfig.Chain

	// liveLogLevel says whether a saved log level is already in force, which it
	// is wherever the process output is captured. Kept as a flag rather than
	// inferred, because "the sink exists" is main's knowledge and this card's job
	// is only to report what somebody still has to do.
	liveLogLevel bool

	// fromFile is what the configuration file says, read before anything stored
	// was applied over it. It is what "follow the configuration file" resolves
	// to, and therefore what the next start would use for a setting nobody has
	// stored - the half of the comparison that used to be missing.
	fromFile appconfig.Telemetry

	// fileSchedule is the directory schedule the configuration file gives, which
	// is what an empty stored schedule resolves to at the next start.
	fileSchedule string

	// startedAt identifies this process to the screen that asked it to restart.
	//
	// Waiting for the application to stop answering and then answer again does
	// not work: replacing the process image takes milliseconds, and a poll that
	// misses that gap reports success without anything having happened. A value
	// that is different afterwards is the only honest signal.
	startedAt time.Time

	// directory is the directory synchronisation; see WithDirectorySync.
	directory runHolder

	// replace replaces the process: restart.Now, or in a test a stand-in, where
	// replacing the process would replace the test.
	replace func() error

	// pressing serialises what a press decides, so two presses at once cannot
	// both decide, and one refused cannot be heard by the other as a restart on
	// its way.
	pressing sync.Mutex

	// restarting is true from the press that holds the directory's runs off until
	// replacing the process fails, so a second press is answered as the first
	// was rather than asking the directory again and hearing of the restart's
	// own hold as a run under way.
	restarting bool
}

// runHolder is as much of the directory synchronisation as a restart asks of it.
type runHolder interface {
	HoldOff() (release func(), held bool)
}

// NewRestartHandler creates the handler.
func NewRestartHandler(
	settings *service.SettingsService,
	authz *Authorizer,
	active appconfig.Config,
	running appconfig.Datasource,
	liveLogLevel bool,
	fromFile appconfig.Telemetry,
) *RestartHandler {
	return &RestartHandler{
		settings:     settings,
		authz:        authz,
		active:       active,
		running:      running,
		liveLogLevel: liveLogLevel,
		fromFile:     fromFile,
		startedAt:    time.Now(),
		replace:      restart.Now,
	}
}

// WithDirectorySync attaches the directory synchronisation, whose runs a restart
// must not cut off.
func (h *RestartHandler) WithDirectorySync(runs runHolder) *RestartHandler {
	h.directory = runs

	return h
}

// holdTheDirectory holds the directory's runs off for a restart, or reports one
// under way. With no synchronisation attached there is nothing to hold.
func (h *RestartHandler) holdTheDirectory() (release func(), held bool) {
	if h.directory == nil {
		return func() {}, true
	}

	return h.directory.HoldOff()
}

// WithMigrationChain attaches what this binary's migrations say about a
// database, which the restart asks of the next start's before replacing the
// process; see theNextStartWouldStart.
func (h *RestartHandler) WithMigrationChain(chain appconfig.Chain) *RestartHandler {
	h.chain = chain

	return h
}

// WithFileSchedule attaches the directory schedule the configuration file gives.
//
// A method rather than a parameter, because the constructor already takes the
// running configuration and a second string beside it is a transposition the
// compiler accepts.
func (h *RestartHandler) WithFileSchedule(schedule string) *RestartHandler {
	h.fileSchedule = schedule

	return h
}

// PendingChange is one setting whose stored value is not the one in force.
type PendingChange struct {
	// Setting is a key the interface translates, not a sentence.
	Setting string `json:"setting"`

	// Running and Stored are shown as they are, so the administrator can see
	// what the restart will actually change.
	Running string `json:"running"`
	Stored  string `json:"stored"`
}

// RestartResponse describes whether a restart is possible and what it would do.
type RestartResponse struct {
	// Mode says what pressing the button does here, which is not one thing.
	// Outside a container this process replaces itself and the installation is
	// never not running; inside one it stops, and the restart policy starts the
	// container again - which this process cannot see, so the screen says which
	// kind of restart is being offered rather than letting somebody find out
	// afterwards.
	Mode string `json:"mode"`

	// Supported is false where the process cannot restart itself at all, in which
	// case Reason says so in a sentence and ReasonCode names which refusal it is.
	//
	// Both, because they are for different readers. Reason is English prose written
	// where the limitation is decided, which is what a log wants and what a client
	// with no translation for the code falls back to. ReasonCode is what lets the
	// interface say the same thing in the reader's own language - and there is more
	// than one refusal, so a single sentence for all of them would tell somebody on
	// Linux that they are on Windows.
	Supported  bool   `json:"supported"`
	Reason     string `json:"reason,omitempty"`
	ReasonCode string `json:"reasonCode,omitempty"`

	// Pending is empty when the running process already matches what is stored.
	Pending []PendingChange `json:"pending"`

	// StartedAt changes when the process does, which is how the screen knows the
	// restart it asked for actually happened.
	StartedAt time.Time `json:"startedAt"`
}

// State handles GET /api/v1/settings/restart.
func (h *RestartHandler) State(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireInstallationAdmin(c); err != nil {
		return nil, err
	}

	pending, err := h.pending(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return RestartResponse{
		Supported:  restart.Supported(),
		Reason:     restart.Why(),
		ReasonCode: restart.Code(),
		Mode:       restart.Mode(),
		Pending:    pending,
		StartedAt:  h.startedAt,
	}, nil
}

// pending compares what is stored against what this process is running with.
func (h *RestartHandler) pending(c *gofr.Context) ([]PendingChange, error) {
	telemetry, err := h.settings.Telemetry(c)
	if err != nil {
		return nil, err
	}

	pending := make([]PendingChange, 0)
	running := h.active.Telemetry

	// The log level is deliberately absent. It used to be here, and it was the
	// most common reason this card appeared at all - somebody turns on DEBUG to
	// look at something, and is told to restart the application they are in the
	// middle of diagnosing. It is applied while the process runs now, by the log
	// sink rather than by the framework's logger, so by the time anything could
	// read this it is already in force. See SettingsHandler.WithLiveLogLevel.
	//
	// Where the output is not captured there is no sink to apply it, and the
	// framework runs at the level it was started with - main widens it to DEBUG
	// only for a sink to filter. So there a saved level does wait for a restart,
	// and telemetryPending lists it, which is what liveLogLevel is for.

	pending = append(pending, telemetryPending(telemetry, h.fromFile, running, h.liveLogLevel)...)

	// The directory schedule, which is stored with the rest of the LDAP settings
	// but is the one of them that cannot be applied at once: a cron job is
	// registered while the application starts.
	directory, err := h.settings.LDAP(c)
	if err != nil {
		return nil, err
	}

	pending = append(pending, schedulePending(directory.SyncSchedule, h.fileSchedule,
		h.active.LDAPSyncSchedule)...)

	// The database connection lives in a file rather than the settings table, and
	// is compared whole.
	//
	// Only the dialect used to be compared, on the grounds that a changed host or
	// password is a change to the same connection. That is a fair description of
	// what the card says and a wrong answer to what it is for: the connection is
	// opened once, while the application starts, so moving the database to another
	// host is exactly as pending as moving it to another dialect. And the save on
	// that screen now promises a restart only when this list is not empty, so a
	// comparison that misses a change is the interface telling somebody there is
	// nothing left to do.
	stored, ok := appconfig.LoadDatasource(appconfig.DatasourceFile)
	if !ok || stored.Dialect == "" {
		return pending, nil
	}

	return append(pending, databasePending(h.running, stored)...), nil
}

// schedulePending is whether a restart would change the directory schedule.
//
// telemetryPending's rule, for the one setting of the directory that waits for a
// restart: what the next start runs is the stored schedule where there is one
// and the configuration file's where there is not, because that is how main
// resolves it. Comparing the stored value alone reported an installation whose
// schedule comes from its environment as waiting for a restart for good, since
// nothing stored reads as an empty schedule.
func schedulePending(stored, fromFile, running string) []PendingChange {
	next := stored
	if next == "" {
		next = fromFile
	}

	if next != running {
		return []PendingChange{{Setting: "directorySchedule", Running: running, Stored: next}}
	}

	return nil
}

// databasePending is which parts of the database connection a restart would
// change: stored is what is on disk, running what this process opened.
//
// A function for the reason telemetryPending is one. The database settings give
// two answers of their own about a restart - what the saved connection reports,
// and what a save answers - and both held an opinion older than this rule: the
// save said a restart was required every time, also for the running connection
// saved unchanged, and the settings carried a field nothing set, false while a
// changed connection sat waiting. They ask this now.
func databasePending(running, stored appconfig.Datasource) []PendingChange {
	var pending []PendingChange

	if is, next := connectionSummary(running), connectionSummary(stored); is != next {
		pending = append(pending, PendingChange{Setting: "database", Running: is, Stored: next})
	}

	// The password is compared and never shown, on either side. What is pending is
	// that it changed; printing the old one next to the new one on a screen would
	// be a worse answer than the empty one the interface renders for this.
	if stored.Password != running.Password {
		pending = append(pending, PendingChange{Setting: "databasePassword"})
	}

	return pending
}

// telemetryPending is which telemetry settings a restart would change.
//
// A function of its inputs rather than a method, so the rule can be asked
// directly. What it decides is not obvious enough to be left only reachable
// through a running instance: the interesting cases are about a setting nobody
// has stored, and arranging those end-to-end means starting a process, storing a
// value, restarting into it and clearing it again.
//
// The rule is one sentence. A restart changes a setting when what the next start
// would use differs from what this process is using - and what the next start
// would use is the stored value where there is one, and the configuration file's
// where there is not.
func telemetryPending(
	stored model.Telemetry,
	fromFile, running appconfig.Telemetry,
	liveLogLevel bool,
) []PendingChange {
	pending := make([]PendingChange, 0)

	if !liveLogLevel {
		if next := stringOr(stored.LogLevel, fromFile.LogLevel); next != running.LogLevel {
			pending = append(pending, PendingChange{
				Setting: "logLevel", Running: running.LogLevel, Stored: next,
			})
		}
	}

	// Both directions, because both are administrable: the form sends metricsOff
	// when the box is ticked and leaves it out when it is not, so clearing it is
	// how the endpoint is switched back on. Only the off direction was compared,
	// so switching them on again said nothing and the port stayed unbound.
	//
	// The file has the last word when nothing is stored, and that is not
	// decoration. MetricsOff is a bool, so "nobody stored anything" and "stored
	// as on" are the same value - and reading it as "on" would tell an
	// installation whose configuration file switches metrics off that a restart
	// is about to switch them on.
	if wanted := !stored.MetricsOff && fromFile.MetricsServed(); wanted != running.MetricsServed() {
		pending = append(pending, PendingChange{
			Setting: "metrics",
			Running: onOrOff(running.MetricsServed()), Stored: onOrOff(wanted),
		})
	}

	exporter := stringOr(stored.TraceExporter, fromFile.TraceExporter)

	if exporter != running.TraceExporter {
		pending = append(pending, PendingChange{
			Setting: "traceExporter",
			Running: running.TraceExporter, Stored: exporter,
		})
	}

	// The collector and the share describe where spans go and how many of them.
	// With no exporter at either end there are no spans, so neither describes
	// anything and a restart would change nothing anybody could observe.
	//
	// Left out of the comparison rather than compared and ignored, because what
	// this list is for is deciding whether to restart an installation. An entry
	// that cannot change the behaviour of the application is an entry that asks
	// for a restart in exchange for nothing.
	//
	// Reported from an installation with tracing switched off, standing
	// permanently at "recorded share of traces: 0 -> 1". The 0 was real - the
	// process had been started with a stored share of zero - and the 1 was real
	// as well, being what the configuration file would give the next start. Both
	// numbers describe a sampler for an exporter that does not exist, and the
	// banner could not be cleared by any means the screen offers: putting the
	// settings back is what produced it.
	if exporter == model.TracingOff && running.TraceExporter == model.TracingOff {
		return pending
	}

	if next := stringOr(stored.TracerURL, fromFile.TracerURL); next != running.TracerURL {
		pending = append(pending, PendingChange{
			Setting: "tracerUrl", Running: running.TracerURL, Stored: next,
		})
	}

	// The recorded share, which was missing here and needs a restart exactly as
	// much as the two above it: all three go into the exporter, and the exporter
	// is built inside gofr.New().
	//
	// Its absence was not a decision. The log level a few lines up is absent
	// deliberately and says so at length; this one simply was not added, and the
	// gap was written into the manual as though it were settled - "change that on
	// its own and nothing on screen will mention the restart it still needs".
	//
	// The save's own answer already knew. TelemetryResponse.RestartRequired
	// compares the share and comes back true; nothing in the interface reads that
	// field, and what the screen shows is this list. So the application was right
	// twice and told nobody.
	if next := floatOr(stored.TracerRatio, fromFile.TracerRatio); next != running.TracerRatio {
		pending = append(pending, PendingChange{
			Setting: "tracerRatio",
			Running: formatRatio(running.TracerRatio),
			Stored:  formatRatio(next),
		})
	}

	return pending
}

// stringOr and floatOr answer what the next start would use for one setting:
// the stored value where there is one, and the configuration file's where there
// is not.
//
// This is the whole of the fix. The comparison used to read "a stored value that
// differs from the running one", which is silent about the change that matters
// most to somebody looking at this card: clearing a field back to "follow the
// configuration file". That is a change - the next start uses the file's value
// instead of the one in force - and an absent stored value was being read as
// nothing to say.
//
// Found by somebody switching the trace exporter to OTLP, being told to restart,
// switching it back, and being told nothing.
func stringOr(stored *string, fromFile string) string {
	if stored == nil {
		return fromFile
	}

	return *stored
}

func floatOr(stored *float64, fromFile float64) float64 {
	if stored == nil {
		return fromFile
	}

	return *stored
}

// onOrOff names a state the card can show, for a setting that is a switch
// rather than a value.
func onOrOff(on bool) string {
	if on {
		return "on"
	}

	return "off"
}

// formatRatio writes a sampling share the way the form takes it: a plain
// number, with no trailing zeroes to make 1 look like something it is not.
func formatRatio(ratio float64) string {
	return strconv.FormatFloat(ratio, 'g', -1, 64)
}

// connectionSummary describes a connection in one line, without its password.
//
// The card shows what a restart would change, so the description has to carry
// everything that is compared against it - a comparison that includes the port
// and a description that does not would put "postgres → postgres" on screen and
// call it an explanation.
//
// The port is defaulted through the same function that fills it in for GoFr, so
// a connection that leaves it empty and one that spells out the default it would
// have been given are the same connection here as well as in fact. So are an SSL
// mode left empty and "disable", which GoFr puts in its place, and a SQLite name
// with and without the .db the start opens it with.
func connectionSummary(ds appconfig.Datasource) string {
	dialect := strings.ToLower(ds.Dialect)

	if dialect == "sqlite" {
		return dialect + " " + ds.SQLiteFile()
	}

	// A file on disk: host, port and user say nothing about it, and the name is
	// the path.
	if dialect != "postgres" && dialect != "mysql" {
		return strings.TrimSpace(dialect + " " + ds.Name)
	}

	// user@host, as a connection URL writes it: the card is read in the reader's
	// language, and a word joining the values - it was "as" - is English on a
	// German screen. The notation needs no translating.
	user := ""
	if ds.User != "" {
		user = ds.User + "@"
	}

	summary := fmt.Sprintf("%s %s%s:%s/%s",
		dialect, user, ds.Host, appconfig.DefaultPortFor(ds.Dialect, ds.Port), ds.Name)

	if ds.SSLMode != "" && !strings.EqualFold(ds.SSLMode, "disable") {
		summary += " (" + ds.SSLMode + ")"
	}

	return summary
}

// restartGrace is how long the process waits before replacing itself.
//
// Long enough for the answer to reach the browser that asked - the connection is
// gone the instant execve lands - and short enough that the interface's own
// polling has not yet decided the application is unreachable for some other
// reason.
const restartGrace = 500 * time.Millisecond

// Restart handles POST /api/v1/settings/restart.
//
// It answers first and restarts afterwards, because the reply cannot be sent
// once the process image has been replaced. The interface takes the answer as
// "it is going down now" and starts waiting for it to come back.
func (h *RestartHandler) Restart(c *gofr.Context) (any, error) {
	if _, err := h.authz.RequireInstallationAdmin(c); err != nil {
		return nil, err
	}

	// Ahead of the platform's own refusal, so that a restart that could not go
	// ahead anyway does not depend on which of the two is asked first.
	contents, err := theNextStartWouldStart(c, h.running, h.chain)
	if err != nil {
		return nil, err
	}

	// A restart starts this binary again, which can only use a later version's
	// schema blind. An update is let past this, because what it installs may be
	// the version that schema came from.
	if contents == appconfig.ContentsNewer {
		return nil, toHTTPError(apperror.Conflictf("the database the next start would open holds a newer " +
			"version of QubitDesk than this one; nothing was restarted").WithCode("restartNewerDatabase"))
	}

	if !restart.Supported() {
		// One code rather than one per reason. Which reason it is belongs on the
		// card above the button, which already says it in the reader's language and
		// at length; what a refused press has to say is only that it was refused,
		// and it used to say that in English on an otherwise German screen.
		return nil, toHTTPError(apperror.Invalidf("%s", restart.Why()).
			WithCode("restartUnsupported"))
	}

	answer := map[string]any{
		"status":  "restarting",
		"message": "The application is restarting.",
	}

	h.pressing.Lock()
	defer h.pressing.Unlock()

	if h.restarting {
		return answer, nil
	}

	// Last, because only a restart that goes ahead may hold the directory's runs
	// off: from here until the process is gone none starts, and one under way
	// is not cut off - see HoldOff for what a run cut off leaves behind.
	release, held := h.holdTheDirectory()
	if !held {
		return nil, toHTTPError(apperror.Conflictf("a directory synchronisation is under way; nothing was " +
			"restarted - restart once it has finished").WithCode("restartDuringSync"))
	}

	h.restarting = true
	logger := c.Logger

	go func() {
		time.Sleep(restartGrace)

		// Said here and to the page that pressed, and to no other screen, unlike
		// an update's restart. The maintainer's choice of 2026-12-14: this is an
		// administrator's deliberate act, behind a confirmation saying that
		// whoever is working is affected, and it is gone for seconds.
		logger.Warn("restarting on request from the Settings screen")

		// Only returns if it failed, and then the process is still the one that
		// was running - so this is a message rather than an exit: the
		// installation is still up, and whoever pressed the button needs to know
		// their change has not been applied.
		if err := h.replace(); err != nil {
			h.pressing.Lock()
			h.restarting = false
			release()
			h.pressing.Unlock()

			logger.Errorf("the restart failed and the application is still running the "+
				"settings it started with: %v", err)
		}
	}()

	return answer, nil
}

// theNextStartWouldStart asks the connection the next start opens what main asks
// it first, for whatever is about to replace this process: the restart, and an
// update that recreates the container.
//
// main probes that connection before anything else and ends on one that does not
// answer. Saving a changed connection tries it, but only at that moment: a server
// that has gone away since, or a connection written by something other than the
// Settings screen, would be restarted into and not come back, with nothing left
// in a browser to put it right. A connection the driver would misread is let
// through, because main lets it through too. Which connection the next start
// opens is nextConnection's answer, and it does not see configs/.env edited by
// hand since this start.
//
// What the database holds is asked as well, and two answers are refused here for
// every caller. Another application's tables: whatever version starts, its first
// migration creates a table under a name already taken and the start ends there.
// And an empty database while the one its connection reached up to v0.4.63 holds
// an installation, which main refuses to start on, and every later version with
// it. What else was found is handed back for the caller to judge.
func theNextStartWouldStart(ctx context.Context, running appconfig.Datasource, chain appconfig.Chain) (appconfig.Contents, error) {
	contents, err := appconfig.InspectDatasource(ctx, nextConnection(running), chain)
	if err != nil {
		return "", refusedRestart(err)
	}

	if contents == appconfig.ContentsForeign {
		return "", toHTTPError(apperror.Conflictf("the database the next start would open holds tables " +
			"that are not QubitDesk's, so the start would end on its first migration; nothing was " +
			"restarted").WithCode("restartForeignDatabase"))
	}

	if contents == appconfig.ContentsElsewhere {
		return "", toHTTPError(apperror.Conflictf("the database the next start would open is empty, " +
			"while the one its connection reached up to v0.4.63 holds a QubitDesk installation, so the " +
			"start would refuse it; nothing was restarted").WithCode("restartInstallationElsewhere"))
	}

	return contents, nil
}

// refusedRestart answers a restart into a database that does not answer: the
// sentence for the reader's language, and what the driver said folded under it.
func refusedRestart(cause error) error {
	refusal := apperror.Conflictf("the database the next start would open does not answer, so the " +
		"application would not come back; nothing was restarted").WithCode("restartWouldNotStart")

	return causedRefusal{reason: reasonOf(refusal), detail: cause.Error()}
}

// causedRefusal is a refusal carrying the words that made it necessary, as an
// internal error carries its original ones: a restart, an update or a saved
// connection that the database did not answer.
type causedRefusal struct {
	reason

	detail string
}

func (e causedRefusal) Error() string { return e.message + ": " + e.detail }

// StatusCode is what GoFr's responder reads to pick the HTTP status.
func (causedRefusal) StatusCode() int { return http.StatusConflict }

// Response is GoFr's ResponseMarshaller.
func (e causedRefusal) Response() map[string]any {
	out := e.response()
	out["detail"] = e.detail

	return out
}
