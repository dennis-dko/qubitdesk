package service_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// heldReads holds every read of the clock until a second read has come or a
// moment has passed, so two operations at once both read the clock before
// either changes it - the order in which they used to decide on a clock the
// other was about to change. An operation that waits for the other before it
// reads never meets a second read, and goes on after the moment.
type heldReads struct {
	repository.TimerRepository

	reads atomic.Int32
	first chan struct{}
	both  chan struct{}
}

func newHeldReads() *heldReads {
	return &heldReads{
		TimerRepository: memory.NewTimerRepository(),
		first:           make(chan struct{}),
		both:            make(chan struct{}),
	}
}

func (r *heldReads) Get(ctx context.Context, userID uint) (*model.RunningTimer, error) {
	timer, err := r.TimerRepository.Get(ctx, userID)

	switch r.reads.Add(1) {
	case 1:
		close(r.first)
	case 2:
		close(r.both)
	}

	select {
	case <-r.both:
	case <-time.After(300 * time.Millisecond):
	}

	return timer, err
}

// clockOf puts an hour's clock on the fixture's project behind the held reads.
func clockOf(t *testing.T, f *fixture) (*heldReads, *service.TimerService) {
	t.Helper()

	timers := newHeldReads()
	projectID := f.projectID

	if err := timers.Start(context.Background(), &model.RunningTimer{
		UserID: f.userID, ProjectID: &projectID,
		StartedAt: time.Now().Add(-time.Hour).UTC().Truncate(time.Second),
	}); err != nil {
		t.Fatalf("put a clock in place: %v", err)
	}

	return timers, service.NewTimerService(timers, f.timesheets)
}

func entriesOf(t *testing.T, f *fixture) int {
	t.Helper()

	entries, err := f.timesheetRepo.GetByFilter(context.Background(), repository.TimesheetFilter{UserID: f.userID})
	if err != nil {
		t.Fatalf("read the entries: %v", err)
	}

	return len(entries)
}

// Two stops of one clock at once book it once, and the second hears that no
// clock is running.
//
// A stop read the clock, booked it and only then cleared it, so a stop pressed
// on the telephone and in the browser at once both read the same clock and
// booked the same hour twice - counted twice in the balance, the report and
// whatever is billed from them.
func TestTwoStopsOfOneClockAtOnceBookItOnce(t *testing.T) {
	f := newFixture(t)
	_, clock := clockOf(t, f)

	var wg sync.WaitGroup

	refused := make(chan error, 2)

	for range 2 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := clock.Stop(context.Background(), f.userID, time.UTC, nil); err != nil {
				refused <- err
			}
		}()
	}

	wg.Wait()
	close(refused)

	if n := entriesOf(t, f); n != 1 {
		t.Errorf("two stops of one clock at once booked it %d times, want once", n)
	}

	for err := range refused {
		if !hasCode(err, "noTimerRunning") {
			t.Errorf("the stop that came second was answered %v, want that no clock is running", err)
		}
	}
}

// A clock started while another is being stopped keeps running.
//
// The stop cleared whatever clock the account had once it had booked the one it
// read, and a start in between had already replaced that one: the new clock
// was gone, and the time on it with it, though its start had been answered.
func TestAClockStartedDuringAStopKeepsRunning(t *testing.T) {
	f := newFixture(t)
	timers, clock := clockOf(t, f)

	stopped := make(chan error, 1)

	go func() {
		_, err := clock.Stop(context.Background(), f.userID, time.UTC, nil)
		stopped <- err
	}()

	<-timers.first

	description := "the next thing"

	if _, err := clock.Start(context.Background(), f.userID, nil, &description); err != nil {
		t.Fatalf("the start during a stop was refused: %v", err)
	}

	if err := <-stopped; err != nil {
		t.Fatalf("the stop failed: %v", err)
	}

	running, err := timers.TimerRepository.Get(context.Background(), f.userID)
	if err != nil {
		t.Fatal(err)
	}

	if running == nil || running.Description == nil || *running.Description != description {
		t.Errorf("the clock started during a stop is %+v, want the one just started", running)
	}

	if n := entriesOf(t, f); n != 1 {
		t.Errorf("the stop booked %d entries, want the one clock it stopped", n)
	}
}
