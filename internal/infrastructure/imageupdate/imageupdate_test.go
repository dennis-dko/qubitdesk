package imageupdate_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/infrastructure/imageupdate"
	"github.com/dennis-dko/qubitdesk/test/tempdir"
)

// Nothing is available where nothing was configured, which is every deployment
// that has not added the overlay.
//
// The default matters more than it looks. This decides whether the version card
// offers to replace the image or to swap the binary, and a wrong "yes" is a
// button that writes a file nobody reads and then waits for a restart that
// never comes.
func TestAnUpdaterThatWasNeverDeployedIsNotAvailable(t *testing.T) {
	t.Parallel()

	if imageupdate.New("").Available() {
		t.Error("an installation that configured no updater reports one")
	}

	if imageupdate.New(filepath.Join(tempdir.New(t), "not-there")).Available() {
		t.Error("a directory that does not exist reports an updater behind it")
	}
}

// A file is not a directory, and neither is an updater.
func TestAFileWhereTheDirectoryShouldBeIsNotAnUpdater(t *testing.T) {
	t.Parallel()

	path := filepath.Join(tempdir.New(t), "requests")

	if err := os.WriteFile(path, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("cannot write the test file: %v", err)
	}

	if imageupdate.New(path).Available() {
		t.Error("a plain file is taken for the channel to an updater")
	}
}

// sayAlive writes what the updater writes on every round of its loop: the alive
// file, naming the seconds between rounds, last written at the given moment.
func sayAlive(t *testing.T, dir, round string, at time.Time) {
	t.Helper()

	path := filepath.Join(dir, "alive")

	if err := os.WriteFile(path, []byte(round+"\n"), 0o600); err != nil {
		t.Fatalf("cannot write the sign of life: %v", err)
	}

	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatalf("cannot date the sign of life: %v", err)
	}
}

// A directory the updater could write into is not an updater that is there.
//
// The volume outlives the container that watches it: an updater stopped, crashed
// or taken out of the deployment leaves the directory mounted and writable, and a
// button offered over it writes a request nobody reads. So the updater says that
// it is there, by rewriting a file on every round, and silence means absence.
func TestAnUpdaterThatHasNeverSaidItIsThereIsNotAvailable(t *testing.T) {
	t.Parallel()

	if imageupdate.New(tempdir.New(t)).Available() {
		t.Error("a directory nothing has said it watches is reported as an updater")
	}
}

// An updater whose last sign of life is old has stopped, and is not offered.
func TestAnUpdaterThatHasStoppedSayingItIsThereIsNotAvailable(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	sayAlive(t, dir, "3", time.Now().Add(-5*time.Minute))

	if imageupdate.New(dir).Available() {
		t.Error("an updater on a three-second round, last heard from five minutes ago, is reported as there")
	}
}

// An updater that has just said it is there is available.
func TestAnUpdaterThatSaysItIsThereIsAvailable(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	sayAlive(t, dir, "3", time.Now())

	if !imageupdate.New(dir).Available() {
		t.Error("an updater heard from just now is not reported as there")
	}
}

// How long a sign of life counts is the updater's own round, not a number here.
//
// QUBITDESK_UPDATE_POLL sets the round, and a fixed window would take an updater set to
// a minute for stopped between two of its rounds. The file names the round, so a
// slow updater can be told from a stopped one.
func TestAnUpdaterIsHeardForAsLongAsItsOwnRoundSays(t *testing.T) {
	t.Parallel()

	slow, quick := tempdir.New(t), tempdir.New(t)
	twoMinutesAgo := time.Now().Add(-2 * time.Minute)

	sayAlive(t, slow, "60", twoMinutesAgo)
	sayAlive(t, quick, "3", twoMinutesAgo)

	if !imageupdate.New(slow).Available() {
		t.Error("an updater on a one-minute round, heard from two minutes ago, is taken for stopped")
	}

	if imageupdate.New(quick).Available() {
		t.Error("an updater on a three-second round, silent for two minutes, is taken for there")
	}
}

// An update under way is a sign of life too.
//
// The updater rewrites its file between rounds, and a pull and a recreate are one
// long round: taking that for silence would turn the card to the manual command
// in the middle of the very update it is showing.
func TestAnUpdateUnderWayCountsAsTheUpdaterBeingThere(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	sayAlive(t, dir, "3", time.Now().Add(-10*time.Minute))

	if err := os.WriteFile(filepath.Join(dir, "running"), nil, 0o600); err != nil {
		t.Fatalf("cannot mark one as running: %v", err)
	}

	if !imageupdate.New(dir).Available() {
		t.Error("an updater in the middle of an update is reported as absent")
	}
}

// Asking leaves the request where the updater looks, and nowhere else.
func TestAskingLeavesARequestTheUpdaterCanFind(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	sayAlive(t, dir, "3", time.Now())
	updater := imageupdate.New(dir)

	if !updater.Available() {
		t.Fatal("a writable directory with an updater heard from just now does not report one")
	}

	if err := updater.Ask(); err != nil {
		t.Fatalf("asking for an update: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "request")); err != nil {
		t.Errorf("the request is not where the updater looks for it: %v", err)
	}

	// And nothing half-written is left beside it. The request is moved into
	// place rather than created there, because the updater polls the directory
	// and would otherwise be able to find a file mid-write.
	if _, err := os.Stat(filepath.Join(dir, "request.tmp")); err == nil {
		t.Error("the staging file was left behind, so the updater can find a " +
			"request that is still being written")
	}
}

// Asking twice while one is running is refused, and refused as its own thing.
//
// Not a failure: the second press is somebody who did not see the first one
// take, and telling them it broke would send them looking for a fault. The
// screen needs to tell "already running" from "could not ask", so they are
// different errors.
func TestAskingWhileOneIsRunningIsRefusedAsBusy(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	updater := imageupdate.New(dir)

	// What the updater writes while it works.
	if err := os.WriteFile(filepath.Join(dir, "running"), nil, 0o600); err != nil {
		t.Fatalf("cannot mark one as running: %v", err)
	}

	if !updater.Running() {
		t.Fatal("an update that is running is not reported as running")
	}

	err := updater.Ask()

	if !errors.Is(err, imageupdate.ErrBusy) {
		t.Errorf("a second request during an update failed as %v rather than as busy", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "request")); err == nil {
		t.Error("the refused request was written anyway, so the updater will run twice")
	}
}

// Asking where there is no updater says so rather than pretending.
func TestAskingWithNoUpdaterSaysSo(t *testing.T) {
	t.Parallel()

	err := imageupdate.New(filepath.Join(tempdir.New(t), "absent")).Ask()

	if !errors.Is(err, imageupdate.ErrUnavailable) {
		t.Errorf("asking an updater that is not there failed as %v", err)
	}
}

// The outcome is readable, and stays readable.
//
// Cleared by the next request rather than by reading it: a screen that asks
// twice - and this one polls - would otherwise have the first answer taken by
// whichever poll got there first.
func TestTheOutcomeIsReadableMoreThanOnce(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	updater := imageupdate.New(dir)

	if _, ok := updater.Result(); ok {
		t.Error("an updater that has done nothing reports an outcome")
	}

	if err := os.WriteFile(filepath.Join(dir, "result"),
		[]byte(imageupdate.ResultDone+"\n"), 0o600); err != nil {
		t.Fatalf("cannot write the outcome: %v", err)
	}

	for i := range 2 {
		got, ok := updater.Result()

		if !ok {
			t.Fatalf("reading the outcome the %d time: nothing there", i+1)
		}

		if got != imageupdate.ResultDone {
			t.Errorf("the outcome reads %q", got)
		}
	}
}

// Asking clears what the last update came to.
//
// The outcome stays readable until the next request, and the next request is
// exactly when a reader starts waiting for a new one - so an outcome left over
// from last time would be taken for this request's answer before the updater
// had even looked. Clearing it was left to the updater, which takes a request
// up to three seconds after it is written.
func TestAskingClearsTheLastOutcome(t *testing.T) {
	t.Parallel()

	dir := tempdir.New(t)
	sayAlive(t, dir, "3", time.Now())
	updater := imageupdate.New(dir)

	if err := os.WriteFile(filepath.Join(dir, "result"),
		[]byte(imageupdate.ResultNothing), 0o600); err != nil {
		t.Fatalf("cannot write the last outcome: %v", err)
	}

	if err := updater.Ask(); err != nil {
		t.Fatalf("asking for an update: %v", err)
	}

	if got, ok := updater.Result(); ok {
		t.Errorf("the last update's outcome, %q, is still readable after a new request, "+
			"so it would be taken for this one's", got)
	}
}
