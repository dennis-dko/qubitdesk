package model_test

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A promise runs until its moment, warned of from the moment of its warning on;
// it is kept when it was met by its moment and broken when it was met after it or
// is still owed then, and stands still while it has none. How far off it is, is
// measured to the moment it was met and no longer to now.
func TestAPromiseStandsAsItsMomentsSay(t *testing.T) {
	due := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) *time.Time {
		moment := due.Add(time.Duration(minutes) * time.Minute)

		return &moment
	}

	// Half the time counts as service time, so that the two cannot be taken for
	// one another.
	half := func(from, to time.Time) time.Duration { return to.Sub(from) / 2 }

	for name, tc := range map[string]struct {
		promise model.Promise
		now     *time.Time
		state   model.PromiseState
		off     time.Duration
	}{
		"before its warning":      {model.Promise{Due: &due, WarnAt: at(-30)}, at(-31), model.PromiseRunning, -31 * time.Minute},
		"at its warning":          {model.Promise{Due: &due, WarnAt: at(-30)}, at(-30), model.PromiseWarned, -30 * time.Minute},
		"warned of nothing":       {model.Promise{Due: &due}, at(-1), model.PromiseRunning, -time.Minute},
		"at its moment":           {model.Promise{Due: &due}, at(0), model.PromiseRunning, 0},
		"past its moment":         {model.Promise{Due: &due, WarnAt: at(-30)}, at(1), model.PromiseBroken, time.Minute},
		"met in time, read later": {model.Promise{Due: &due, WarnAt: at(-30), KeptAt: at(-10)}, at(99), model.PromiseKept, -10 * time.Minute},
		"met at its moment":       {model.Promise{Due: &due, KeptAt: at(0)}, at(99), model.PromiseKept, 0},
		"met too late":            {model.Promise{Due: &due, KeptAt: at(7)}, at(99), model.PromiseBroken, 7 * time.Minute},
		"standing still":          {model.Promise{}, at(99), model.PromiseSuspended, 0},
	} {
		got := tc.promise.At(*tc.now, half)

		if got.State != tc.state || got.Off != tc.off || got.ServiceOff != tc.off/2 {
			t.Errorf("%s: the promise is %s, %v off and %v in service time; want %s, %v and %v",
				name, got.State, got.Off, got.ServiceOff, tc.state, tc.off, tc.off/2)
		}
	}
}
