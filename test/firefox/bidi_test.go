//go:build firefox

package firefox

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// callTimeout bounds one command. A cold browser start lands inside it.
const callTimeout = 60 * time.Second

// browser is a headless Firefox and the one page it has open.
type browser struct {
	t    *testing.T
	conn *websocket.Conn

	// context is the browsing context - BiDi's name for the tab.
	context string

	// profile is where this Firefox keeps everything it decided, including which
	// icon it adopted for a page. That is the only place the answer exists: what a
	// tab draws is not in the document.
	profile string

	// next numbers the commands. Every reply carries the id it answers, so
	// replies can be told apart from the events that arrive between them.
	next int
}

// firefoxPath is where Firefox is, or an empty string if this machine has none.
func firefoxPath() string {
	if set := os.Getenv("FIREFOX_PATH"); set != "" {
		return set
	}

	candidates := map[string][]string{
		"windows": {
			`C:\Program Files\Mozilla Firefox\firefox.exe`,
			`C:\Program Files (x86)\Mozilla Firefox\firefox.exe`,
		},
		"darwin": {"/Applications/Firefox.app/Contents/MacOS/firefox"},
		"linux":  {"/usr/bin/firefox", "/usr/local/bin/firefox", "/snap/bin/firefox"},
	}

	for _, path := range candidates[runtime.GOOS] {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	// Whatever is on PATH, which is how a CI runner usually has it.
	if path, err := exec.LookPath("firefox"); err == nil {
		return path
	}

	return ""
}

// openBrowser starts Firefox and connects to it.
func openBrowser(t *testing.T) *browser {
	t.Helper()

	exe := firefoxPath()
	if exe == "" {
		t.Skip("no Firefox on this machine; set FIREFOX_PATH to run this suite")
	}

	b := &browser{t: t}
	port := freePort(t)

	// Its own profile, thrown away with the test: a shared one carries cookies,
	// a remembered window size and a session store, and this suite is about what
	// a browser does with a fresh page.
	profile := filepath.Join(tempdir.New(t), "profile")
	if err := os.MkdirAll(profile, 0o750); err != nil {
		t.Fatal(err)
	}

	b.profile = profile

	cmd := exec.Command(exe, "--headless",
		"--remote-debugging-port", fmt.Sprint(port),
		"--profile", profile,
		// Pinned, for the same reason the Chrome suite pins it: a figure written
		// 1,11 by a German machine and 1.11 by an American one is otherwise a
		// test that passes depending on who runs it.
		"--lang", "en-US",
		"--window-size", "1280,900",
		"about:blank")

	if err := cmd.Start(); err != nil {
		t.Fatalf("starting Firefox: %v", err)
	}

	t.Cleanup(func() { b.end(cmd.Process) })

	// Firefox opens the port a moment after the process exists.
	deadline := time.Now().Add(45 * time.Second)
	for b.conn == nil {
		if time.Now().After(deadline) {
			t.Fatal("Firefox never opened its remote port")
		}

		conn, _, err := websocket.DefaultDialer.Dial(
			fmt.Sprintf("ws://127.0.0.1:%d/session", port), nil)
		if err == nil {
			b.conn = conn

			break
		}

		time.Sleep(250 * time.Millisecond)
	}

	b.call("session.new", map[string]any{"capabilities": map[string]any{}})
	b.context = b.firstContext()

	return b
}

// end closes Firefox and waits until it is gone.
//
// Asked to close rather than killed, because on Windows the process started above
// is Firefox's launcher, which ends with its browser where that is closed and ahead
// of it where it is killed itself. The browser then held its profile open for longer
// than the profile's removal waits, and every case of a run on a busy machine failed
// after it had passed. One that never opened its port cannot be asked, and one that
// does not answer is not waited for without end.
func (b *browser) end(started *os.Process) {
	gone := make(chan struct{})

	go func() {
		defer close(gone)

		_, _ = started.Wait()
	}()

	if b.conn != nil {
		defer func() { _ = b.conn.Close() }()

		b.next++

		if b.conn.WriteJSON(map[string]any{
			"id": b.next, "method": "browser.close", "params": map[string]any{},
		}) == nil {
			select {
			case <-gone:
				return
			case <-time.After(callTimeout):
			}
		}
	}

	_ = started.Kill()
	<-gone
}

// freePort asks the operating system for one nobody is using, so two packages
// running at once do not collide on a hard-coded number.
func freePort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	return listener.Addr().(*net.TCPAddr).Port
}

// call sends one command and returns the reply to it.
func (b *browser) call(method string, params map[string]any) map[string]any {
	b.t.Helper()

	b.next++
	id := b.next

	if err := b.conn.WriteJSON(map[string]any{
		"id": id, "method": method, "params": params,
	}); err != nil {
		b.t.Fatalf("%s: %v", method, err)
	}

	if err := b.conn.SetReadDeadline(time.Now().Add(callTimeout)); err != nil {
		b.t.Fatal(err)
	}

	// Events and replies share the socket, so anything that is not the answer to
	// this command is skipped rather than mistaken for it.
	for {
		var msg map[string]any

		if err := b.conn.ReadJSON(&msg); err != nil {
			b.t.Fatalf("%s: %v", method, err)
		}

		got, ok := msg["id"].(float64)
		if !ok || int(got) != id {
			continue
		}

		if msg["type"] == "error" {
			body, _ := json.Marshal(msg)
			b.t.Fatalf("%s: %.500s", method, body)
		}

		return msg
	}
}

// firstContext is the tab Firefox opened at start-up.
func (b *browser) firstContext() string {
	b.t.Helper()

	tree := b.call("browsingContext.getTree", map[string]any{})

	result, _ := tree["result"].(map[string]any)
	contexts, _ := result["contexts"].([]any)

	if len(contexts) == 0 {
		b.t.Fatal("Firefox has no tab open")
	}

	first, _ := contexts[0].(map[string]any)
	context, _ := first["context"].(string)

	return context
}

// goTo loads a page and waits for it to finish loading.
//
// The command's answer is not that: Firefox gives it as soon as the page being left
// writes its own address, as this application does when what it is loading arrives. So
// that page is marked, and the one without the mark is the one gone to.
func (b *browser) goTo(url string) {
	b.t.Helper()

	b.eval(`(() => { window.beingLeft = true; return true; })()`)
	b.call("browsingContext.navigate", map[string]any{
		"context": b.context, "url": url, "wait": "complete",
	})
	b.waitFor(`!window.beingLeft && document.readyState === 'complete'`, "the page at "+url+" never loaded")
}

// eval runs an expression in the page and returns what it produced.
//
// Promises are awaited, so an async expression can be written as one.
func (b *browser) eval(expression string) any {
	b.t.Helper()

	out := b.call("script.evaluate", map[string]any{
		"expression":      expression,
		"target":          map[string]any{"context": b.context},
		"awaitPromise":    true,
		"resultOwnership": "none",
	})

	result, _ := out["result"].(map[string]any)

	if result["type"] == "exception" {
		body, _ := json.Marshal(result["exceptionDetails"])
		b.t.Fatalf("the page threw: %.500s\n\nwhile evaluating:\n%s", body, expression)
	}

	value, _ := result["result"].(map[string]any)

	return value["value"]
}

// evalString is eval where a string is expected.
func (b *browser) evalString(expression string) string {
	b.t.Helper()

	got, _ := b.eval(expression).(string)

	return got
}

// evalJSON runs an expression that returns JSON and unpacks it.
//
// BiDi hands back structured values, and walking a map[string]any of them in Go
// is far less readable than the thing being asserted deserves. The page stringifies,
// this unpacks, and the test reads like a test.
func (b *browser) evalJSON(expression string, into any) {
	b.t.Helper()

	raw := b.evalString(expression)

	if err := json.Unmarshal([]byte(raw), into); err != nil {
		b.t.Fatalf("reading the page's answer: %v\n\n%.400s", err, raw)
	}
}

// settle waits for the interface to catch up with whatever was just asked of it.
//
// The interface answers requests to draw itself, so there is nothing to wait for
// that is true of every case. Kept as one call so the waiting is named rather
// than scattered as bare sleeps.
//
// Where there *is* something to wait for, waitFor is the one to use: a fixed
// sleep is a guess about somebody else's machine, and this suite failed on a
// loaded runner for exactly that reason - the sign-in had not finished inside the
// guess, and the case reported it as a sign-in that does not work.
func (b *browser) settle() {
	time.Sleep(1200 * time.Millisecond)
}

// waitFor blocks until an expression in the page is true.
//
// Sixty seconds, which is long next to anything this waits for and short next to
// a case that hangs. It was ten, then thirty, and both were guesses about the
// machine running it: every case here starts its own instance, so a sign-in on a
// loaded runner includes a first migration - and the case then reported a sign-in
// that had not finished as a sign-in that does not work.
//
// A deadline on a condition costs nothing when the condition is met, which is
// the argument for making it generous rather than tight.
func (b *browser) waitFor(expression, complaint string) {
	b.t.Helper()

	deadline := time.Now().Add(60 * time.Second)

	for {
		if got, _ := b.eval(expression).(bool); got {
			return
		}

		if time.Now().After(deadline) {
			b.t.Fatalf("%s (waiting for %s)\n\npage: %s",
				complaint, expression, b.state())
		}

		time.Sleep(150 * time.Millisecond)
	}
}

// state describes what the page looked like, for a wait that ran out of time.
//
// Sixty seconds is not a slow machine, it is something that did not happen, and
// the two ways it does not happen are fixed in different places: the press never
// reached the application, or it did and the answer was a refusal nobody read.
// A sign-in that sat on the screen for a full minute was reported here as a
// sign-in that does not work in Firefox, twice, with nothing to say which.
//
// So the complaint carries what the screen had to say for itself. Read defensively
// - this runs after something has already gone wrong, and a missing element must
// not turn the report into a second failure.
func (b *browser) state() string {
	b.t.Helper()

	out, _ := b.eval(`JSON.stringify({
		readyState: document.readyState,
		loaded: document.documentElement.dataset.loaded ?? null,
		signInUp: document.querySelector('#login-screen') !== null
			&& !document.querySelector('#login-screen').hidden,
		checking: document.querySelector('#login-screen')?.classList?.contains('checking') ?? null,
		signInSays: document.querySelector('#login-error')?.textContent?.trim()?.slice(0, 200) ?? '',
		notice: document.querySelector('#toast')?.textContent?.trim()?.slice(0, 200) ?? '',
		signedIn: typeof me === 'object' ? Boolean(me?.user) : null,
		url: location.href,
	})`).(string)

	return out
}
