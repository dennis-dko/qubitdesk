package rest

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// A deviation travels as whole minutes with every begun one counted, on either
// side of the promise's moment, and as none at all while the promise stands
// still.
func TestAPromisesDeviationTravelsInWholeMinutes(t *testing.T) {
	due := time.Date(2026, time.November, 20, 12, 0, 0, 0, time.UTC)

	for name, tc := range map[string]struct {
		off, serviceOff         time.Duration
		minutes, serviceMinutes int
	}{
		"to the minute":         {5 * time.Minute, -3 * time.Minute, 5, -3},
		"off by seconds":        {time.Second, -time.Second, 1, -1},
		"some minutes and some": {90 * time.Second, -90 * time.Second, 2, -2},
		"not off at all":        {0, 0, 0, 0},
	} {
		sent := newPromiseResponse(model.Promise{Due: &due, Off: tc.off, ServiceOff: tc.serviceOff})

		if sent.DeviationMinutes == nil || *sent.DeviationMinutes != tc.minutes ||
			sent.ServiceDeviationMinutes == nil || *sent.ServiceDeviationMinutes != tc.serviceMinutes {
			t.Errorf("%s: %v and %v travel as %v and %v, want %d and %d", name, tc.off, tc.serviceOff,
				sent.DeviationMinutes, sent.ServiceDeviationMinutes, tc.minutes, tc.serviceMinutes)
		}
	}

	if still := newPromiseResponse(model.Promise{State: model.PromiseSuspended}); still.DeviationMinutes != nil ||
		still.ServiceDeviationMinutes != nil {
		t.Errorf("a promise standing still is off by %+v, want by nothing said", still)
	}
}
