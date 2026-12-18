package installer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	appconfig "github.com/dennis-dko/qubitdesk/internal/infrastructure/config"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
	"github.com/dennis-dko/qubitdesk/internal/support/i18n"
	"github.com/dennis-dko/qubitdesk/internal/support/security"
)

//go:embed asset/install.html
var assets embed.FS

// TokenEnv supplies the token instead of one being generated.
//
// For an unattended install: a compose file or a provisioning script can set it,
// print nothing, and drive this screen without a human reading a log. An empty
// value means one is generated and logged.
const TokenEnv = "SETUP_TOKEN"

// Config is what Serve needs.
type Config struct {
	// Addr is where to listen, in the form ":8000".
	Addr string

	// Version is shown in the page footer, so it is possible to tell which
	// build somebody is looking at before it has an interface.
	Version string

	// Token is required in every request that changes anything. Generated and
	// logged when empty.
	Token string

	// DatasourceFile is where the accepted connection is written.
	DatasourceFile string

	// Prefill is what the environment already supplied, offered in the form so
	// an operator who configured half of it in a compose file does not retype
	// it. The password is never sent back.
	Prefill appconfig.Datasource

	// Chain is this binary's migration chain, which what a database holds is read
	// against before it is accepted - another application's tables or a later
	// version's schema are refused here, while there is a screen to say so,
	// because the start can only end on them. A backup from a schema newer than
	// the chain's newest is refused when it is uploaded, for the same reason. A
	// chain nobody attached reads every QubitDesk database as foreign and holds a
	// backup to no limit.
	Chain appconfig.Chain

	// Secrets is the sealer built from this process's SECRET_KEY, which the
	// installation it sets up will run with. A backup whose secrets it cannot open
	// is refused when it is uploaded, for the same reason as a newer schema: the
	// start after the restore would refuse it, and then only by ending the
	// process. Nil is no key.
	Secrets *security.Sealer

	// Favicon is the application's tab icon, served at /favicon.svg so the
	// installer's tab carries the mark the application's does. Empty serves none.
	Favicon []byte

	// Logf reports progress. Required: this screen is the only thing the
	// process is doing, and a silent one would look hung.
	Logf func(format string, args ...any)
}

// Result is what answering the installer settled.
type Result struct {
	// Datasource is the connection that was accepted. It has been probed with
	// the application's own drivers, so the caller can rely on it rather than
	// discovering a bad password during migrations.
	Datasource appconfig.Datasource

	// Token is the one this installer accepted, generated here unless the
	// environment supplied it.
	//
	// Returned because the application that starts next has one more thing to do
	// with it: whoever answered this screen is holding it in a browser, and it is
	// what lets that browser be handed a session instead of being asked for the
	// documented initial password. See the setup handler's claim, which is where
	// the conditions on that live.
	Token string

	// Demo asks for the new database to be filled with demo data once the
	// application has migrated it, written in Language - the language the page
	// was read in. Whether it is, and into whose name, is the application's to
	// decide: this screen only carries the question.
	Demo     bool
	Language string

	// Restore is a backup to put into the new database once it is migrated, and
	// RestorePassphrase the passphrase it opens with. The installer has opened it
	// once already, so a wrong passphrase was said on the screen rather than at
	// the start.
	Restore           []byte
	RestorePassphrase string

	// RestoreSecretKey is the SECRET_KEY the backup's installation had, given
	// where this process's key cannot open the backup's secrets, so the restore
	// seals them again under this one's. RestoreWithoutSecrets asks it to leave
	// them behind instead, for a backup whose key is lost. Neither is set where
	// the backup's secrets open under this process's key, or it has none.
	RestoreSecretKey      string
	RestoreWithoutSecrets bool
}

// answer is the body the page sends: the connection, and with a save, whether
// the new database is to be filled with demo data and in which language, or to
// take the backup uploaded before.
type answer struct {
	appconfig.Datasource

	Demo     bool   `json:"demo"`
	Language string `json:"language"`

	// Restore asks for the backup uploaded before to be put into the database.
	Restore bool `json:"restore"`
}

// handover is what a save hands the application: the connection as it was
// written, and what was asked of the new database.
type handover struct {
	datasource appconfig.Datasource
	demo       bool
	language   string
	restore    *pendingRestore
}

// Serve blocks until a working database connection has been saved, and returns
// it together with the token that was used to save it.
func Serve(ctx context.Context, cfg Config) (Result, error) {
	if cfg.Logf == nil {
		return Result{}, errors.New("installer: Logf is required")
	}

	if cfg.DatasourceFile == "" {
		cfg.DatasourceFile = appconfig.DatasourceFile
	}

	generated := cfg.Token == ""
	if generated {
		token, err := newToken()
		if err != nil {
			return Result{}, err
		}

		cfg.Token = token
	}

	s := &server{cfg: cfg, done: make(chan handover, 1)}

	// Bounded in every phase, because this answers anybody, before there is an
	// account to sign in with, for as long as nobody answers it. Without
	// IdleTimeout and ReadTimeout net/http waits for ever between two requests on
	// a kept-alive connection, and for ever on a small request body the handler
	// left unread, which it reads away before sending the answer - measured, a
	// save with a wrong token and a declared body that never came was not
	// answered in 150 seconds, and with these bounds it is refused after 30. One
	// request and then silence, or a body that never arrives, held a connection
	// until the process ended, as often as a visitor liked. Nothing legitimate
	// here is slow: the page is small and every body read is eight kilobytes but
	// one - a backup, which takes the time it takes and is given it, by its own
	// handler, only once the token has been checked.
	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return Result{}, err
	}

	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			cfg.Logf("installer stopped serving: %v", err)
		}
	}()

	s.announce(listener.Addr(), generated)

	var (
		accepted handover
		waitErr  error
	)

	select {
	case accepted = <-s.done:
	case <-ctx.Done():
		waitErr = ctx.Err()

		cfg.Logf("stopped before a database was chosen; the next start serves the installer again")
	}

	// The application is about to bind the same port, so the listener has to be
	// gone before Serve returns rather than shortly after.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Its listener is closed first whatever it answers; an error says only that a
	// connection outlived the five seconds, which the application need not wait for.
	_ = httpServer.Shutdown(shutdownCtx)

	result := Result{
		Datasource: accepted.datasource,
		Token:      cfg.Token,
		Demo:       accepted.demo,
		Language:   accepted.language,
	}

	if restore := accepted.restore; restore != nil {
		result.Restore, result.RestorePassphrase = restore.file, restore.passphrase
		result.RestoreSecretKey, result.RestoreWithoutSecrets = restore.secretKey, restore.withoutSecrets
	}

	return result, waitErr
}

type server struct {
	cfg  Config
	done chan handover

	// mu and saved decide the handover before the file is written, not after:
	// two browser tabs submitting at the same moment must not both be told they
	// succeeded, and must not write the file twice. Deciding it afterwards let
	// each write and each be told, so the process went on with one connection
	// while the file held the other and the next start opened a different
	// database. A write that fails leaves saved false, so the answer can be
	// corrected and sent again.
	mu    sync.Mutex
	saved bool

	// restore is the backup uploaded to start the new database from, held until
	// the answer that chooses the database asks for it. Guarded by mu.
	restore *pendingRestore
}

func (s *server) announce(addr net.Addr, generated bool) {
	where := "http://localhost" + portOf(addr)

	s.cfg.Logf("no database is configured, so %s is serving its installer instead", model.Brand)
	s.cfg.Logf("open %s to choose one - the application will not start until you do", where)

	if generated {
		s.cfg.Logf("setup token: %s", s.cfg.Token)
		s.cfg.Logf("or open %s/?token=%s to fill it in automatically", where, s.cfg.Token)
		s.cfg.Logf("set %s to choose the token yourself and skip this message", TokenEnv)
	}
}

// portOf renders the ":8000" part of a listening address. Taken from the
// listener rather than the configured address, because ":0" means the operating
// system picked one and only it knows which.
func portOf(addr net.Addr) string {
	if tcp, ok := addr.(*net.TCPAddr); ok {
		return ":" + strconv.Itoa(tcp.Port)
	}

	return ""
}

// handler answers every request the installer is sent.
func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/install/state", s.state)
	mux.HandleFunc("/install/test", s.test)
	mux.HandleFunc("/install/save", s.save)
	mux.HandleFunc("/install/backup", s.backup)
	mux.HandleFunc("/favicon.svg", s.favicon)
	// Everything else is the page, so a bookmarked deep link into the
	// application still lands somewhere that explains itself.
	mux.HandleFunc("/", s.page)

	// Missing, the page answers 500 and the policy allows nothing inline.
	page, _ := assets.ReadFile("asset/install.html")
	csp := policy(page)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()

		header.Set("Content-Security-Policy", csp)
		// The frame refusal again, for a browser that predates frame-ancestors.
		header.Set("X-Frame-Options", "DENY")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")

		mux.ServeHTTP(w, r)
	})
}

// policy is the Content-Security-Policy every answer of the installer carries.
//
// The application's, in rest.SecurityHeaders, refuses inline code altogether,
// and this page is one self-contained file on purpose - served before there is
// a database, by a process with nothing else to hand out - so what it carries
// inline is allowed by its hash instead. The hashes are worked out from the page
// the binary carries rather than written down, where the next edit to the page
// would leave one stale and the installer blank.
func policy(page []byte) string {
	sources := map[string][]string{}

	for _, m := range inlineCode.FindAllSubmatch(page, -1) {
		kind, attributes, body := string(m[1]), m[2], m[3]

		// A script with a type of its own is a data block, which is never run.
		if kind == "script" && scriptType.Match(attributes) {
			continue
		}

		sum := sha256.Sum256(body)
		sources[kind] = append(sources[kind], "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}

	allowed := func(kind string) string {
		if len(sources[kind]) == 0 {
			return "'none'"
		}

		return strings.Join(sources[kind], " ")
	}

	return strings.Join([]string{
		"default-src 'none'",
		"script-src " + allowed("script"),
		"style-src " + allowed("style"),
		"img-src 'self'",
		"connect-src 'self'",
		"form-action 'self'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
	}, "; ")
}

var (
	inlineCode = regexp.MustCompile(`(?s)<(script|style)(\s[^>]*)?>(.*?)</(?:script|style)>`)
	scriptType = regexp.MustCompile(`\btype\s*=`)
)

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	page, err := assets.ReadFile("asset/install.html")
	if err != nil {
		http.Error(w, "the installer page is missing from this build", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Nothing here should be cached: the next request to this URL is meant to
	// be answered by the application, not by a stale installer page.
	w.Header().Set("Cache-Control", "no-store")

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}

	_, _ = w.Write(bytes.Replace(page, []byte(dictionariesMarkup), []byte(pageDictionaries()), 1))
}

// favicon serves the application's tab icon at the path the application serves
// it from, so a browser keeps the one icon across the handover. Not stored: the
// application answers the same path once it runs, with caching of its own.
func (s *server) favicon(w http.ResponseWriter, r *http.Request) {
	if len(s.cfg.Favicon) == 0 {
		http.NotFound(w, r)

		return
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(s.cfg.Favicon)
}

// dictionariesMarkup is the empty block in the page that pageDictionaries fills.
const dictionariesMarkup = `<script type="application/json" id="dictionaries">{}</script>`

// pageDictionaries is the page's own sentences in every language but English,
// as the block the page reads them from: the installer.* entries of each of the
// dictionaries the application reads, under the keys the page looks up.
//
// Written into the page rather than fetched by it, so the page stays one
// self-contained file. Marshalled with HTML escaped, so no sentence can close
// the element it is written into.
func pageDictionaries() string {
	all := map[string]map[string]string{}

	for _, language := range i18n.Languages()[1:] {
		words := map[string]string{}

		for key, sentence := range i18n.Dictionary(language) {
			if own, ok := strings.CutPrefix(key, "installer."); ok {
				words[own] = sentence
			}
		}

		all[language] = words
	}

	body, err := json.Marshal(all)
	if err != nil {
		return dictionariesMarkup
	}

	return `<script type="application/json" id="dictionaries">` + string(body) + `</script>`
}

// stateResponse labels the page and pre-fills what is already known.
type stateResponse struct {
	AppName    string         `json:"appName"`
	Version    string         `json:"version"`
	Datasource *prefillFields `json:"datasource,omitempty"`
}

// prefillFields is deliberately not appconfig.Datasource: that carries a
// password, and this travels to a browser that has not authenticated.
type prefillFields struct {
	Dialect string `json:"dialect,omitempty"`
	Name    string `json:"name,omitempty"`
	Host    string `json:"host,omitempty"`
	Port    string `json:"port,omitempty"`
	User    string `json:"user,omitempty"`
	SSLMode string `json:"sslMode,omitempty"`
}

// state answers GET /install/state.
//
// Without a token it says what labels the page: the application's name and
// version, which are on the sign-in screen too and which the page needs before
// a token has been typed. What the environment already supplied of the
// connection is for whoever holds the token and for nobody else.
//
// It used to be one answer for everybody, described here as carrying nothing
// worth protecting - and it carried the database's host, its port, its name and
// the account that opens it, to anybody who could reach the port, for as long as
// nobody had answered the installer. None of that is the password, and all of it
// is what somebody needs to know to start trying one; this runs on the port the
// application will have, before there is an account to sign in with.
func (s *server) state(w http.ResponseWriter, r *http.Request) {
	response := stateResponse{
		AppName: model.Brand,
		Version: s.cfg.Version,
	}

	if p := s.cfg.Prefill; s.holdsTheToken(r) && (p.Dialect != "" || p.Name != "" || p.Host != "") {
		response.Datasource = &prefillFields{
			Dialect: p.Dialect,
			Name:    p.Name,
			Host:    p.Host,
			Port:    p.Port,
			User:    p.User,
			SSLMode: p.SSLMode,
		}
	}

	writeJSON(w, http.StatusOK, response)
}

// test answers POST /install/test: whether the connection works, and what the
// database behind it holds, so the page can say whether the start sets up a new
// installation or takes over the one already there.
func (s *server) test(w http.ResponseWriter, r *http.Request) {
	given, ok := s.accept(w, r)
	if !ok {
		return
	}

	contents, refused := s.usable(r, given.Datasource)
	if refused != nil {
		writeError(w, http.StatusBadRequest, refused)

		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "contents": contents})
}

// usable reads what the database a connection reaches holds, and refuses one the
// start could not use: a connection that does not work, one the driver would read
// otherwise than it was typed, another application's tables, a later version's
// schema, and an empty database while the one its connection reached up to
// v0.4.63 holds an installation.
//
// Asked on this screen because the start can only end on any of them, and the
// connection it ends on is the one written down - so no start serves this screen
// again to put it right, until somebody removes the file by hand. Otherwise an
// empty database or a file that is not there yet is not asked about: a new
// installation is what this screen is for. It reads without making anything, so
// a file somebody only tried is not left behind.
func (s *server) usable(r *http.Request, ds appconfig.Datasource) (appconfig.Contents, error) {
	contents, err := appconfig.ChooseDatasource(r.Context(), ds, s.cfg.Chain)
	if err != nil {
		return "", probeFailure(err)
	}

	return contents, contents.Refusal()
}

// probeFailure is a connection that could not be opened, named so the page can
// say that much in the reader's language, with what the driver said kept as the
// thing the sentence carries.
//
// What a probe answers with is prose nobody can anticipate - "connection
// refused", "password authentication failed" - and it is the commonest thing to
// go wrong on this screen. Passed on bare, it was the one refusal a German
// reader met in English from its first word. A refusal this application made
// itself is left as it is: it already names its rule or its fields.
func probeFailure(err error) error {
	if detail, ours := apperror.Detail(err); ours && (detail.Code != "" || len(detail.Fields) > 0) {
		return err
	}

	return apperror.Invalidf("%s", err.Error()).WithCode("probeFailed", err.Error())
}

func (s *server) save(w http.ResponseWriter, r *http.Request) {
	given, ok := s.accept(w, r)
	if !ok {
		return
	}

	// As it will be written, from here on: the application goes on with what is
	// handed over, the next start with the file, and the two must be one value.
	ds := given.AsStored()

	// Read before it is written, not after. A saved connection the start cannot
	// use would leave the process unable to start and unable to serve the screen
	// that could fix it - the one state this design must not reach.
	if _, refused := s.usable(r, ds); refused != nil {
		writeError(w, http.StatusBadRequest, refused)

		return
	}

	restore, refused := s.restoreAsked(r, given, ds)
	if refused != nil {
		writeError(w, http.StatusBadRequest, refused)

		return
	}

	s.mu.Lock()

	if s.saved {
		s.mu.Unlock()
		writeError(w, http.StatusConflict,
			apperror.Conflictf("a database has already been chosen and the "+
				"application is starting with it").WithCode("alreadyConfigured"))

		return
	}

	err := appconfig.SaveDatasource(s.cfg.DatasourceFile, ds)
	s.saved = err == nil
	s.mu.Unlock()

	if err != nil {
		// Named for the page as well: a configuration directory this process may
		// not write to is how a first start in a container goes wrong, and the
		// operating system's words for it are all the detail there is.
		writeError(w, http.StatusInternalServerError,
			apperror.Internal(fmt.Errorf("cannot save the connection: %w", err)).
				WithCode("cannotSaveConnection", err.Error()))

		return
	}

	s.cfg.Logf("database configured: %s, saved to %s", ds.Dialect, s.cfg.DatasourceFile)

	// Answer before handing over, so the browser learns it succeeded rather
	// than seeing the connection drop as the port changes hands.
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})

	if flusher, canFlush := w.(http.Flusher); canFlush {
		flusher.Flush()
	}

	// Cannot block: saved lets exactly one request this far, and done holds one.
	s.done <- handover{datasource: ds, demo: given.Demo, language: given.Language, restore: restore}
}

// holdsTheToken reports whether a request carries the setup token.
//
// Constant time, so a wrong token cannot be narrowed down by how long the
// rejection took. One function for the two places that ask: what may be changed
// and what may be read are the same question here.
func (s *server) holdsTheToken(r *http.Request) bool {
	given := strings.TrimSpace(r.Header.Get("X-Setup-Token"))

	return subtle.ConstantTimeCompare([]byte(given), []byte(s.cfg.Token)) == 1
}

// accept checks the method and the token and decodes the body.
func (s *server) accept(w http.ResponseWriter, r *http.Request) (answer, bool) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))

		return answer{}, false
	}

	if !s.holdsTheToken(r) {
		// Coded, because it is the refusal somebody meets most: the token is a
		// hex string copied out of a log, and copying it wrongly is easy.
		writeError(w, http.StatusUnauthorized,
			apperror.Invalidf("the setup token is wrong - it is printed in this "+
				"process's log").WithCode("wrongSetupToken"))

		return answer{}, false
	}

	var given answer

	// Bounded: this endpoint is unauthenticated until the token is checked, and
	// the check has already happened, but a connection description is a few
	// hundred bytes and there is no reason to read more.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8*1024)).Decode(&given); err != nil {
		writeError(w, http.StatusBadRequest,
			errors.New("the request is not a connection description"))

		return answer{}, false
	}

	if err := given.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)

		return answer{}, false
	}

	return given, true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(body)
}

// writeError answers a refusal, with whatever of it the page can translate.
//
// The message is English prose written where the rule is enforced, which is
// right for a log and wrong for the only screen this server has - and that
// screen had no choice but to print it. So "invalid field(s): name" was shown to
// somebody whose installer was otherwise entirely German, naming a field by the
// key the payload uses rather than by the label above it.
//
// The same arrangement the application makes: a field list, or a code and the
// values its sentence interpolated, beside the English. This page has its own
// small dictionary and renders whichever of the three it can.
func writeError(w http.ResponseWriter, status int, err error) {
	body := map[string]any{"error": err.Error()}

	if detail, ok := errors.AsType[*apperror.Error](err); ok {
		if len(detail.Fields) > 0 {
			body["param"] = detail.Fields
		}

		if detail.Code != "" {
			body["code"] = detail.Code

			if len(detail.Values) > 0 {
				body["values"] = detail.Values
			}
		}
	}

	writeJSON(w, status, body)
}

// newToken returns a token short enough to retype and long enough that guessing
// it is not a strategy.
func newToken() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}
