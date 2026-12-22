package harness

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A port that is taken between choosing it and binding it is tried again.
//
// FreePort asks the operating system for one, closes the listener and hands the
// number over, so there is a window in which anything else on the machine can
// take it. Nothing here can close that window - a port cannot be reserved and
// passed to a child process - so the answer is to notice and try another.
//
// Left unnoticed it costs a whole start-up deadline and reports itself as a slow
// machine: the application says "address already in use" once, listens to
// nothing, and the test waits sixty seconds for an instance that was never going
// to answer. That is what took a run of the suite on main.
//
// This is the recognition, which is the part that can be tested without racing
// anything: the same sentences the application writes when it loses.
//
// Three places can find the port taken, and each says it in words of its own.
// The application asks whether anything answers on its ports before GoFr
// starts, and GoFr asks again before it binds them; either says so and exits,
// so the bind - and the sentence it fails with - is reached only by a port taken
// in the moment between GoFr's question and the bind. GoFr's sentence is copied
// from the CI run that lost a port to something else and went on to test it.
func TestLosingThePortIsRecognised(t *testing.T) {
	for _, line := range []string{
		"cannot start: port 34945, where the application is served, is already in use.\n" +
			"  Another process is listening there - perhaps a second copy of this\n" +
			"  application. Stop it, or choose another port.",
		"cannot start: port 41873, where the metrics are served, is already in use.",
		`{"level":"FATAL","time":"2026-12-08T15:58:49.88690129Z",` +
			`"message":"http port 34945 is blocked or unreachable","gofrVersion":"v1.63.1"}`,
		`{"level":"FATAL","message":"metrics port 41873 is blocked or unreachable"}`,
		`{"level":"ERROR","message":"error while listening to http server, ` +
			`err: listen tcp :45247: bind: address already in use"}`,
	} {
		app := &App{logs: logBuffer(line)}

		if !errors.Is(app.startupFailure(), errPortTaken) {
			t.Errorf("losing the port reads as %v, so the start is not tried again: %s",
				app.startupFailure(), line)
		}
	}
}

// Anything else in the log is not that, and must not be retried into a
// misleading failure three attempts later.
func TestOtherStartupTroubleIsNotMistakenForIt(t *testing.T) {
	app := &App{logs: logBuffer(
		`{"level":"ERROR","message":"cannot open the database: permission denied"}`)}

	if errors.Is(app.startupFailure(), errPortTaken) {
		t.Error("a database that cannot be opened is being retried as a busy port")
	}
}

// And the port this hands out is one somebody can actually listen on, which is
// the whole of what it promises.
func TestFreePortIsFree(t *testing.T) {
	port := FreePort(t)

	listener, err := net.ListenTCP("tcp", &net.TCPAddr{Port: port})
	if err != nil {
		t.Fatalf("the port handed out cannot be listened on: %v", err)
	}

	_ = listener.Close()
}

// An answer from the address is not proof it came from this instance.
//
// The port was free when it was asked for and is bound by a different process,
// so the address can belong to another test's instance that is still running -
// and that one answers 200 to anything. Accepting it means the test talks to
// somebody else's database, and the failure lands three steps later: an account
// it creates already exists, reported as a 409 nobody can explain.
//
// Our own process binds within moments of starting, so by the time anything
// answers it has either bound or said it could not - which is what makes looking
// again, after the answer, worth doing.
func TestAnAnswerIsCheckedAgainstWhatThisProcessSaid(t *testing.T) {
	lost := &App{logs: logBuffer(
		`{"level":"ERROR","message":"listen tcp :45247: bind: address already in use"}`)}

	if !errors.Is(lost.startupFailure(), errPortTaken) {
		t.Error("an instance that lost its port would be accepted as ready")
	}

	fine := &App{logs: logBuffer(
		`{"level":"WARN","message":"TLS_ENABLED is false"}`)}

	if fine.startupFailure() != nil {
		t.Errorf("an ordinary start is treated as a failure: %v", fine.startupFailure())
	}
}

// A reply carrying somebody else's name is somebody else's instance - and a
// reply that never came is not a reply at all.
//
// Reading the log was the first attempt at this and it is a race of its own: it
// only works if our process has already written that it could not bind by the
// time the neighbour answers, and the neighbour is already running, so it
// usually answers first. That is what one failed run of the suite on main looked
// like - an account that already existed, three steps after the harness had
// accepted a stranger's 200.
//
// The third answer is the one that cost a second run. The identity request has a
// short deadline and the suite runs several cases at once, so under load it is
// the first thing to time out; treating that as "ours" accepts whatever is on
// the port, which is the mix-up this exists to prevent.
func TestAReplyFromAnotherInstanceIsRecognised(t *testing.T) {
	// What GoFr answers on its health address, and only there: the name it was
	// started under, which is APP_NAME. Every other address is somebody else's
	// question.
	answers := func(name string, status int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/.well-known/health" {
					http.NotFound(w, r)

					return
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = fmt.Fprintf(w, `{"data":{"name":%q,"status":"UP"}}`, name)
			}))
	}

	client := &http.Client{Timeout: 2 * time.Second}

	ours := answers("harness-1-7", http.StatusOK)
	defer ours.Close()

	mine := &App{baseURL: ours.URL, marker: "harness-1-7"}
	if got := mine.whoAnswered(client); got != answerIsOurs {
		t.Errorf("an instance does not recognise its own answer: %v", got)
	}

	theirs := answers("harness-1-8", http.StatusOK)
	defer theirs.Close()

	stranger := &App{baseURL: theirs.URL, marker: "harness-1-7"}
	if got := stranger.whoAnswered(client); got != answerIsAStranger {
		t.Errorf("a neighbour's answer is taken for this instance's (%v), which is "+
			"how a case comes to talk to somebody else's database", got)
	}

	// Nothing listening at all: not an answer, and not a reason to accept the
	// address either. This is what a loaded machine produces.
	silent := answers("harness-1-9", http.StatusOK)
	silent.Close()

	unanswered := &App{baseURL: silent.URL, marker: "harness-1-7"}
	if got := unanswered.whoAnswered(client); got != answerIsUnclear {
		t.Errorf("a request that never got an answer reads as %v", got)
	}

	// An instance with a database always says its name: GoFr answers the health
	// address with it whenever no readiness check is registered, and this
	// application registers none. So a reply that names nobody is not its reply.
	// Not a stranger's either, though - one that is not ready yet would answer
	// 503 if a readiness check were ever added, and reading that as a stranger
	// would leave it a port it could never bind. It is asked again.
	unasked := answers("", http.StatusServiceUnavailable)
	defer unasked.Close()

	starting := &App{baseURL: unasked.URL, marker: "harness-1-7", dbDriver: "sqlite"}
	if got := starting.whoAnswered(client); got != answerIsUnclear {
		t.Errorf("a reply naming nobody, to an instance with a database, reads as %v", got)
	}

	// What took a port on CI: something answering the address with a page and the
	// health address with a 404 - a browser's DevTools endpoint does exactly that.
	// Read as this instance's answer, the case went on to drive it.
	devtools := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)

			return
		}

		_, _ = fmt.Fprint(w, "<!doctype html><title>Inspectable pages</title>")
	}))
	defer devtools.Close()

	taken := &App{baseURL: devtools.URL, marker: "harness-1-7", dbDriver: "sqlite"}
	if got := taken.whoAnswered(client); got != answerIsUnclear {
		t.Errorf("a stranger naming nobody, on an instance with a database, reads as %v", got)
	}

	// The installer runs before there is a database and answers the health
	// address with its page, because a container's probe needs a 200 while it
	// waits. A page names nobody, so it cannot be asked either.
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<!doctype html><title>Set up QubitDesk</title>")
	}))
	defer page.Close()

	installer := &App{baseURL: page.URL, marker: "harness-1-7"}
	if got := installer.whoAnswered(client); got != answerIsOurs {
		t.Errorf("the installer's page reads as %v", got)
	}

	// And an instance the caller named itself carries no marker, so there is
	// nothing to compare and the old check is what it falls back to.
	named := &App{baseURL: theirs.URL}
	if got := named.whoAnswered(client); got != answerIsOurs {
		t.Errorf("an instance named by its test is judged against a name it never had")
	}
}

// An instance that finds its port answered is started again on another, rather
// than handing its case whatever answered.
//
// The run on CI that this reproduces: the port was free when it was chosen and
// answered by something else when the instance came to it. GoFr found it taken
// and exited, and the harness had already accepted the stranger's page as the
// instance's - it answered first, and named nobody - so the case drove a page
// that was never going to show the interface, for its whole deadline.
func TestAnInstanceThatFindsItsPortTakenIsStartedAgain(t *testing.T) {
	stranger := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)

			return
		}

		_, _ = fmt.Fprint(w, "<!doctype html><title>Inspectable pages</title>")
	}))
	defer stranger.Close()

	app := &App{
		t:        t,
		baseURL:  stranger.URL,
		marker:   "harness-1-7",
		dbDriver: "sqlite",
		logs:     &processLog{},
		exited:   make(chan struct{}),
	}

	// The instance itself, a moment behind the stranger: what GoFr v1.63.1 writes
	// when its question finds the port answered, and then its exit.
	go func() {
		time.Sleep(500 * time.Millisecond)

		_, _ = app.logs.Write([]byte(`{"level":"FATAL",` +
			`"message":"http port 34945 is blocked or unreachable","gofrVersion":"v1.63.1"}`))
		close(app.exited)
	}()

	if err := app.waitUntilReady(); !errors.Is(err, errPortTaken) {
		t.Fatalf("an instance whose port somebody else answered is reported as %v, "+
			"so it is not started again on another", err)
	}
}

// A port is never suggested twice in one run.
//
// The operating system hands the same number out again once the listener is
// closed, and it does: a suite that starts dozens of instances asks dozens of
// times. Two instances on one port is the failure all of this guards against, so
// the cheapest half of the guard is not to suggest one twice.
func TestAPortIsHandedOutOnce(t *testing.T) {
	seen := map[int]bool{}

	for range 40 {
		port := FreePort(t)

		if seen[port] {
			t.Fatalf("port %d was handed out twice in one run", port)
		}

		seen[port] = true
	}
}

// A walk into a block of this run's own numbers still finds a port.
//
// This is the failure the length of the search exists for, and it is worth
// saying exactly what produced it, because it looked like flakiness for a while.
//
// Windows walks its dynamic port range in order and wraps at the end, and every
// outbound socket on the machine moves the same cursor - a browser run makes
// thousands of them, so the cursor laps the range several times while the suite
// is running. The ports already handed out are therefore not scattered; they sit
// in long consecutive blocks. A lap that re-enters one is offered the whole
// block, one number at a time, and twenty attempts inside a hundred-long block
// gave up with sixteen thousand ports free. It failed in a different test each
// run, whichever asked at that moment.
//
// So: find where the next numbers are coming from, mark a block of them as
// already used, and ask. Walking out of it is the whole requirement.
//
// On a system that hands out ports some other way the block below is never
// walked into and this passes without having proved anything. That is the
// honest cost of a case that reproduces one allocator's behaviour; it is still
// worth having, because that allocator is the one this suite is developed on.
func TestAWalkIntoAlreadyUsedPortsStillFindsOne(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("cannot find a free port: %v", err)
	}

	// Where the next numbers will come from, on a system that counts upwards.
	cursor := listener.Addr().(*net.TCPAddr).Port

	if err := listener.Close(); err != nil {
		t.Fatalf("cannot release the port: %v", err)
	}

	// Longer than the search used to be, so crossing it is the thing being
	// asked for rather than something twenty attempts would manage anyway.
	const block = 60

	for port := cursor; port < cursor+block; port++ {
		handedOut.Store(port, struct{}{})
	}

	// Fails the case by itself if the search gives up: FreePort reports that
	// with t.Fatalf, which is exactly what the suite used to see.
	port := FreePort(t)

	if port >= cursor && port < cursor+block {
		t.Fatalf("port %d was handed out from the block marked as already used", port)
	}
}

// A server that takes the connection and never greets fails the case that asks
// it instead of holding the suite, whichever driver asks.
func TestAServerThatNeverAnswersIsGivenUp(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	for _, dialect := range []string{"postgres", "mysql"} {
		answered := make(chan error, 1)

		go func() {
			answered <- askServer(dialect, driverDSN(dialect, "qubitdesk", "secret", host, port, "any"), "SELECT 1", time.Second)
		}()

		select {
		case err := <-answered:
			if err == nil {
				t.Errorf("a %s server that never greeted answered", dialect)
			}
		case <-time.After(15 * time.Second):
			t.Errorf("a %s server that never greets is waited for past the time given", dialect)
		}
	}
}
