package harness

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"testing"
	"time"
)

// setupToken finds the token the installer logs.
var setupToken = regexp.MustCompile(`setup token: ([0-9a-f]{32})`)

// SetupToken is the token the installer of an instance started without a
// database logged. Read from the log rather than set through SETUP_TOKEN,
// because reading it is what an operator does and the message being findable is
// part of what the installer's cases test.
func (a *App) SetupToken(t *testing.T) string {
	t.Helper()

	// The token is logged during start-up, and waitUntilReady already waited for
	// the port to answer - but the log is written by a different goroutine, so
	// give it a moment rather than assuming an ordering.
	deadline := time.Now().Add(20 * time.Second)

	for time.Now().Before(deadline) {
		if match := setupToken.FindStringSubmatch(a.Log()); match != nil {
			return match[1]
		}

		time.Sleep(100 * time.Millisecond)
	}

	t.Fatalf("the installer never logged a setup token:\n%s", a.Log())

	return ""
}

// AwaitTheApplication blocks until the process that was serving an installer is
// serving the application instead, once the installer has been answered.
func (a *App) AwaitTheApplication(t *testing.T) {
	t.Helper()

	deadline := time.Now().Add(StartupTimeout)

	for time.Now().Before(deadline) {
		if ApplicationAnswered(bodyAt(a.BaseURL() + "/api/v1/branding")) {
			return
		}

		time.Sleep(250 * time.Millisecond)
	}

	t.Fatalf("the application never took over the port:\n%s", a.Log())
}

// ApplicationAnswered reports whether that body came from the application
// rather than from the installer still standing on the port.
//
// It has to be told apart, and a substring could not do it. The installer mounts
// its page at "/" and therefore answers *every* path, including the one
// AwaitTheApplication polls - and its markup carries `data-i18n="title"`, which
// is the exact string the old check searched for. So the wait could be satisfied
// by the installer, return while the handover had not begun, and hand the caller
// a port that was about to close: the installer stops, and ProbeDatasource,
// ApplyDatasource, gofr.New and the migrations all run before anything binds it
// again. The next request in the test then met "connection refused".
//
// It is rare because the installer has usually stopped answering by the first
// poll, 250ms after the save. It is not rare enough: it took CI on main red
// once, which skipped the release, since Release triggers on CI completing.
//
// Decoded rather than searched. The application answers this route with JSON and
// the installer answers it with HTML, so parsing is the difference itself rather
// than a proxy for it, and a title that happens to appear in future markup cannot
// bring the confusion back.
func ApplicationAnswered(body string) bool {
	// Through GoFr's envelope, which is where the answer actually is. Decoding
	// the bare object instead parses this perfectly well and finds no title, so
	// the wait never returns at all - which is how the first attempt at this fix
	// turned one occasional flake into three reliable timeouts.
	var answer struct {
		Data struct {
			Title *string `json:"title"`
		} `json:"data"`
	}

	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		return false
	}

	return answer.Data.Title != nil
}

// bodyAt is what an address answers, or nothing where it does not answer.
func bodyAt(url string) string {
	res, err := (&http.Client{Timeout: 10 * time.Second}).Get(url)
	if err != nil {
		return ""
	}

	defer func() { _ = res.Body.Close() }()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return ""
	}

	return string(body)
}
