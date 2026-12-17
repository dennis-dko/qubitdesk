package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Release is what the newest published version looks like from here.
type Release struct {
	// Version is the tag, "v1.2.3".
	Version string

	// Notes is what the release says about itself, for the screen offering it.
	Notes string

	// URL is where a person can read the release rather than take our word.
	URL string

	// asset is the download for this platform, empty when the release has none -
	// a platform nobody published for cannot be updated to.
	asset string

	// sums is the SHA256SUMS published beside it.
	sums string

	// app is the Android app the release carries, empty when it carries none.
	app string

	// appContract is the contract with an installation that app speaks, as the
	// release says in its text; zero where it does not say, which every release
	// from before the contract was named is.
	appContract int
}

// HasBinary reports whether this release published something for this platform.
func (r Release) HasBinary() bool { return r.asset != "" && r.sums != "" }

// AppDownload is the Android app this release carries, empty when it carries none.
func (r Release) AppDownload() string { return r.app }

// AppContract is the contract with an installation that this release's Android
// app speaks, zero where the release does not say.
func (r Release) AppContract() int { return r.appContract }

// Source is where releases are looked up. Its own type so a test can answer
// without a network, and so an installation can point it at a mirror.
type Source struct {
	// API is the releases endpoint. GitHub's by default.
	API string

	// Client asks what the newest release is, and reads the checksum file. Given
	// a short whole-exchange timeout by New, because both are small documents on
	// a request somebody is waiting on: one that has not arrived by then is not
	// coming.
	Client *http.Client

	// Downloader fetches the binary, and is a second client for one reason.
	//
	// http.Client.Timeout covers the whole exchange, body included, so the
	// lookup's ten seconds were also the budget for the whole binary - 45 to 50 MB,
	// measured on v0.2.46's four published assets rather than estimated, so about
	// 40 Mbit/s sustained, with the redirect to the asset host and its handshake
	// paid out of the same ten. Below that every update failed, saying
	// "the download broke off", which reads as a connection that dropped rather
	// than a limit too small for the job. The handler that calls this had the
	// right number written above it: "The download and its checks take tens of
	// seconds."
	//
	// So this one is bounded by progress rather than by duration. A server that
	// accepts the connection and never answers is cut off by
	// ResponseHeaderTimeout; a body that stops arriving is cut off by a read
	// deadline every read renews, see stallingConn; and the size is bounded by
	// maxDownload regardless.
	//
	// The caller's context was once named as what ends a stalled body, and it
	// ends nothing while somebody waits: it is the request's, GoFr gives a request
	// no deadline unless REQUEST_TIMEOUT is set, and the browser never abandons a
	// write. A server that sent its headers and then stopped held the install -
	// and the banner announcing it to everybody - for as long as the tab stayed
	// open.
	//
	// Nil falls back to Client, so a test that supplies only the one still works.
	Downloader *http.Client

	// Token identifies this installation to the feed, where it has been given
	// one. Optional and empty by default: checking for a release needs no
	// credentials and asking for one would be asking every installation to create
	// an account somewhere to be told a version number.
	//
	// What it buys is headroom. Sixty checks an hour are counted per address, not
	// per installation, so a dozen instances behind one office connection share
	// sixty between them; with a token the count is per token and far larger.
	Token string

	// installing is held for the whole of an install, and taken rather than
	// waited on. See InstallOver.
	installing sync.Mutex

	// stall overrides stallAfter, so a test need not wait out the real one.
	stall time.Duration

	// limit overrides maxDownload, so a test need not serve a hundred megabytes
	// to meet it.
	limit int64
}

// ErrInstalling says an install is already under way.
//
// Its own error so the handler can answer it as a conflict rather than as
// something that went wrong - nothing went wrong, it is simply already
// happening.
var ErrInstalling = errors.New("an update is already being installed")

// ErrAlreadyInstalled says the release is already in place and waits for the
// restart that makes it the running version.
//
// Its own error for the same reason as ErrInstalling: nothing went wrong, and
// the answer is a conflict rather than a failure.
var ErrAlreadyInstalled = errors.New("this version is already in place and waits for a restart")

// DefaultAPI is where the releases of this project live.
const DefaultAPI = "https://api.github.com/repos/dennis-dko/qubitdesk/releases/latest"

// New creates a source with sensible limits.
func New(api, token string) *Source {
	if strings.TrimSpace(api) == "" {
		api = DefaultAPI
	}

	s := &Source{
		API:   api,
		Token: strings.TrimSpace(token),

		// Short, and no keep-alive worth speaking of: this is a courtesy lookup
		// on an administration screen, not something the application needs.
		Client: &http.Client{Timeout: lookupTimeout},
	}

	// No whole-exchange timeout. See the field.
	s.Downloader = &http.Client{
		Transport: &http.Transport{
			// As http.DefaultTransport has them, because a deployment behind a
			// proxy has to reach the asset host the same way it reaches the feed.
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			DialContext:           s.dialStalling,
			TLSHandshakeTimeout:   lookupTimeout,
			ResponseHeaderTimeout: lookupTimeout,
		},
	}

	return s
}

// assetName is what this platform's binary is called in a release.
//
// The same shape the release workflow builds, and windows is the one that
// differs - it carries the extension the operating system needs to run it at
// all. Versions up to v0.4.11 ask for the binary under a name from before the
// project was called QubitDesk, which releases no longer carry, so those are
// replaced by hand once and update themselves again from then on.
func assetName(version string) string {
	name := fmt.Sprintf("qubitdesk-web_%s_%s_%s", version, runtime.GOOS, runtime.GOARCH)

	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	return name
}

// Latest asks what the newest release is.
func (s *Source) Latest(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.API, nil)
	if err != nil {
		return Release{}, err
	}

	req.Header.Set("Accept", "application/vnd.github+json")

	// GitHub asks every caller to identify itself and refuses some that do not.
	// Go sends "Go-http-client/1.1" by default, which is a caller nobody can tell
	// apart from any other Go program on the same address.
	req.Header.Set("User-Agent", "qubitdesk")

	// A token where the installation has one. Unauthenticated callers get sixty
	// requests an hour *per address*, which is generous for one instance and not
	// generous at all for a dozen behind one office address - and the answer when
	// it runs out is a 403 that looks like a permission problem.
	if s.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.Token)
	}

	res, err := s.Client.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("cannot reach the release feed: %w", err)
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return Release{}, feedRefusal(res)
	}

	var body struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}

	// Bounded, because this is a body from somewhere else and a release note has
	// no business being megabytes.
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return Release{}, fmt.Errorf("the release feed is not readable: %w", err)
	}

	release := Release{Version: body.TagName, Notes: body.Body, URL: body.HTMLURL, appContract: appContractIn(body.Body)}
	wanted := assetName(body.TagName)
	app := androidAssetName(body.TagName)

	for _, asset := range body.Assets {
		switch asset.Name {
		case wanted:
			release.asset = asset.URL
		case app:
			release.app = asset.URL
		case "SHA256SUMS":
			release.sums = asset.URL
		}
	}

	return release, nil
}

// Newer reports whether want is a later version than have.
//
// Compared field by field as numbers rather than as text, because "v0.1.10" sorts
// before "v0.1.9" as a string and an installation would be told it is up to date
// for the next ninety releases. Anything unparseable is treated as not newer: an
// update offered on the strength of a version nobody can read is worse than one
// not offered.
func Newer(have, want string) bool {
	mine, ok := parseVersion(have)
	if !ok {
		return false
	}

	theirs, ok := parseVersion(want)
	if !ok {
		return false
	}

	for i := range theirs {
		if theirs[i] != mine[i] {
			return theirs[i] > mine[i]
		}
	}

	return false
}

// Comparable reports whether a version can be ranked at all.
//
// A build not made from a tag calls itself "dev", and "dev" is neither newer nor
// older than anything. The screen needs that as its own answer: told only that
// nothing newer exists, it would say "dev is the newest version", which is not
// true and not useful.
func Comparable(version string) bool {
	_, ok := parseVersion(version)

	return ok
}

// parseVersion reads "v1.2.3" into its three numbers.
func parseVersion(raw string) ([3]int, bool) {
	var out [3]int

	trimmed := strings.TrimPrefix(strings.TrimSpace(raw), "v")

	// A build that was not made from a tag calls itself "dev", and there is
	// nothing to compare that against.
	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 {
		return out, false
	}

	for i, part := range parts {
		// Anything after a dash is a pre-release marker, which this does not rank.
		number, _, _ := strings.Cut(part, "-")

		value, err := strconv.Atoi(number)
		if err != nil || value < 0 {
			return out, false
		}

		out[i] = value
	}

	return out, true
}

// Install downloads the release and puts it where this process's binary is.
//
// It does not restart. Replacing the file and replacing the process are separate
// acts with separate failure modes, and on Windows the second one is not
// available at all - so the caller decides what to do once the bytes are in
// place, and the screen says which of the two it is.
func (s *Source) Install(ctx context.Context, release Release) error {
	self, err := ownPath()
	if err != nil {
		return fmt.Errorf("cannot find this program's own file: %w", err)
	}

	return s.InstallOver(ctx, release, self)
}

// ownPath is the file this program runs from, with symlinks resolved.
//
// Resolved, so replacing a symlinked binary replaces the binary rather than the
// link to it - and asked here and nowhere else, because everything that follows
// an install has to agree on which file that was. Installed once asked for
// itself and did not resolve: the note the install writes beside the binary was
// looked for beside the link, and whether os.Executable answers with the link at
// all depends on the platform.
func ownPath() (string, error) {
	return executable, executableErr
}

// executable is ownPath's answer, settled once, as the program starts.
//
// Once, because the answer changes. os.Executable reads /proc/self/exe on Linux,
// and the kernel reports a renamed file under its new name - and an install
// renames the running binary aside, to .old. Asked again in the same process,
// before a restart that failed or was never pressed, "which file is this" named
// the one just moved out of the way: the waiting note was looked for beside it,
// the card offered the same update again, and installing it put the download at
// .old and the running version at .old.old, out of a rollback's reach. The
// restart package settles its own path at start-up for the same reason.
var executable, executableErr = resolveExecutable()

// resolveExecutable is the one place os.Executable is asked.
func resolveExecutable() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}

	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}

	return self, nil
}

// InstallOver is Install against a named file.
//
// Separate from Install so the download, the checksum and the swap can be driven
// by a test - the riskiest thing this application does is replace its own binary,
// and a test that had to replace the test binary to check it would be worse than
// no test. Install is then the one line that says which file that is.
func (s *Source) InstallOver(ctx context.Context, release Release, self string) error {
	// One at a time, and the second one is turned away rather than queued.
	//
	// This downloads to a fixed path beside the binary and then renames it over
	// the binary. Two of them at once write the same staged file and rename it
	// twice - which is the worst thing in this application to get wrong, because
	// what it corrupts is the program itself.
	//
	// Turned away, because queueing would leave somebody's request holding for a
	// whole download to be told that what they asked for had already been done by
	// the other one. Two administrators pressing the button, or one pressing it
	// twice, is the ordinary way in.
	if !s.installing.TryLock() {
		return ErrInstalling
	}

	defer s.installing.Unlock()

	if !release.HasBinary() {
		return fmt.Errorf("release %s published nothing for %s/%s",
			release.Version, runtime.GOOS, runtime.GOARCH)
	}

	want, err := s.checksum(ctx, release)
	if err != nil {
		return err
	}

	// Already in place: the file at this program's own path is the release, byte
	// for byte, put there by an earlier install and waiting for the restart.
	//
	// Installing it again is not harmless. The swap moves this file aside as the
	// way back and removes whatever was aside before - which is the version that
	// was actually running, the one known to work - so a rollback afterwards
	// would put back a version that had never been started. The screen stops
	// offering the button once a version is waiting, but a POST is not a button:
	// a second administrator with the card still open reaches this, and so does a
	// second press before the restart.
	//
	// Asked of the file rather than of the pending note, because the note is
	// written as best effort and the file is the fact.
	if have, err := sumOf(self); err == nil && have == want {
		return ErrAlreadyInstalled
	}

	// Beside the binary rather than in a temporary directory: the move at the end
	// has to be a rename, and a rename across filesystems is not one. /tmp on its
	// own mount is the ordinary case, not the exception.
	staged := self + ".new"

	// However this ends, a download that was not put in place does not stay beside
	// the binary. Once the swap has succeeded the name is gone and this removes
	// nothing; it runs before the lock is released, so it cannot take another
	// install's download with it.
	defer func() { _ = os.Remove(staged) }()

	if err := s.download(ctx, release.asset, staged, want); err != nil {
		return err
	}

	// Run before it is installed, not after it is restarted into.
	//
	// The checksum proves the bytes are the ones the release published. It says
	// nothing about whether they run here: a build for the wrong libc, an
	// architecture that looked right, a release that is simply broken. Any of
	// those replaced the binary and then took the application down on the
	// restart - and the screen that could have put the old one back went with it.
	//
	// So the downloaded file is asked what version it is, which is the smallest
	// thing that requires it to load, link and reach main - and the answer has to
	// be this release. A file that says it is some other version is not the
	// release, whatever its checksum says, and installing it would announce one
	// version and restart into another.
	if err := runnable(ctx, staged, release.Version); err != nil {
		return err
	}

	return swap(os.Rename, self, staged, release.Version)
}

// runnable reports whether the downloaded file can actually start here, and is
// the version it was downloaded as.
func runnable(ctx context.Context, path, version string) error {
	// Short: this loads a binary and prints one line. Anything slower than this
	// is not a program that is about to serve requests.
	probe, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	out, err := exec.CommandContext(probe, path, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("the downloaded version does not run on this machine "+
			"(%w: %.200s); the update was not installed", err, out)
	}

	answer := strings.TrimSpace(string(out))

	if answer == "" {
		return fmt.Errorf("the downloaded version answered nothing when asked what " +
			"it is; the update was not installed")
	}

	if answer != version {
		return fmt.Errorf("the downloaded file says it is %.40q rather than %s; "+
			"the update was not installed", answer, version)
	}

	return nil
}

// Rollback puts the previous binary back.
//
// The other half of keeping it. An update that installs and then will not serve
// is the failure the whole arrangement is shaped around, and on that path the
// application is not running to offer a button - so this is what a person reaches
// for from a shell, and what the operations manual points at.
func Rollback() error {
	self, err := ownPath()
	if err != nil {
		return err
	}

	return RollbackOver(self)
}

// RollbackOver is Rollback against a named file.
func RollbackOver(self string) error {
	return rollbackOver(os.Rename, self)
}

// rollbackOver is RollbackOver with the rename a test can make fail.
func rollbackOver(rename renamer, self string) error {
	old := self + ".old"

	if _, err := os.Stat(old); err != nil {
		return fmt.Errorf("there is no previous version beside %s to go back to", self)
	}

	// The one being replaced is kept rather than dropped: whoever is rolling back
	// may want to look at what they rolled back from, and it is one file.
	failed := self + ".failed"
	_ = os.Remove(failed)

	// Best effort: a binary that cannot be moved aside is either not there - a
	// swap that failed halfway - or is left where it is by the rename below, whose
	// error is the one worth reporting.
	movedAside := rename(self, failed) == nil

	if err := rename(old, self); err != nil {
		if !movedAside {
			return fmt.Errorf("cannot put the previous version back: %w", err)
		}

		if restore := rename(failed, self); restore != nil {
			return fmt.Errorf("cannot put the previous version back: %w; and the one it replaced could "+
				"not be moved back either (%w), so nothing is at %s now - the previous version is %s, "+
				"the one it replaced %s", err, restore, self, old, failed)
		}

		return fmt.Errorf("cannot put the previous version back: %w", err)
	}

	// Best effort: a note left behind is cleared by the next start.
	_ = os.Remove(self + ".pending")

	return nil
}

// Installed reports the version of a staged update that is waiting for a
// restart, if there is one.
//
// This is what lets the screen say "downloaded, restart to use it" rather than
// offering the same update again to somebody who has already taken it.
func Installed() (string, bool) {
	self, err := ownPath()
	if err != nil {
		return "", false
	}

	raw, err := os.ReadFile(self + ".pending")
	if err != nil {
		return "", false
	}

	return strings.TrimSpace(string(raw)), true
}

// markPending records which version is now on disk but not yet running.
//
// So the screen can say "downloaded, restart to use it" rather than offering the
// same update again to somebody who has already taken it - which on Windows,
// where the restart is somebody walking over to the machine, may be a while.
//
// The version is an argument. It was a package-level variable, set before the
// swap so this half would not have to be told - which is one unguarded write
// shared by every install this process ever performs, and two at once would have
// written each other's version into the note.
func markPending(self, version string) error {
	// Best effort. The update itself has succeeded by this point, and failing it
	// over a note would be undoing something that worked for the sake of the
	// message about it.
	_ = os.WriteFile(self+".pending", []byte(version), 0o644)

	return nil
}

// Cleanup clears the note a previous update left behind, once this process is
// the version it was waiting for, and a download that was never finished.
// Called at start-up. The previous binary is not among what it removes - see
// removeLeftovers.
func Cleanup() {
	self, err := ownPath()
	if err != nil {
		return
	}

	removeLeftovers(self)
}

// feedRefusal explains what the release feed said, rather than only its number.
//
// A bare "the release feed answered 403" was the whole message, and it reads as a
// permission problem this installation could do something about. It almost never
// is. GitHub allows sixty unauthenticated requests an hour per address, and every
// instance behind one office connection draws from the same sixty - so the usual
// cause is arithmetic rather than authorisation, and the answer says so.
//
// GitHub puts the reason in the body and the counters in the headers. Both were
// being read and thrown away.
func feedRefusal(res *http.Response) error {
	// Bounded: this is somebody else's service answering, and the interesting part
	// is a sentence.
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))

	var said struct {
		Message string `json:"message"`
	}

	// Best effort: a body that is not JSON - a proxy's page, an answer cut off at
	// the bound - leaves the message empty, and the status still says something.
	_ = json.Unmarshal(body, &said)

	// The counters, which say plainly whether this was the limit.
	remaining := res.Header.Get("X-RateLimit-Remaining")
	limited := res.StatusCode == http.StatusForbidden && remaining == "0"

	if !limited && res.StatusCode == http.StatusTooManyRequests {
		limited = true
	}

	if limited {
		when := "shortly"

		if reset := res.Header.Get("X-RateLimit-Reset"); reset != "" {
			if seconds, err := strconv.ParseInt(reset, 10, 64); err == nil {
				when = "at " + time.Unix(seconds, 0).UTC().Format("15:04 MST")
			}
		}

		return fmt.Errorf("the release feed allows only so many checks per hour from "+
			"one address and this one has used them up; it will answer again %s "+
			"(%s)", when, strings.TrimSpace(said.Message))
	}

	if said.Message != "" {
		return fmt.Errorf("the release feed answered %d: %s",
			res.StatusCode, strings.TrimSpace(said.Message))
	}

	return fmt.Errorf("the release feed answered %d", res.StatusCode)
}
