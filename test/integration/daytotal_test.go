//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// A day booked in several entries is one day on every database, totalled by the
// database itself: the running balance, the overtime screen and a week's days
// each read it as the sum of its entries. A day whose entries add up to its
// target exactly is a balance of exactly nothing, however the engine orders the
// doubles it adds.
func TestADayBookedInSeveralEntriesIsOneDayOnEveryDatabase(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	// A Monday exactly on target, a Tuesday an hour and a half over, a Wednesday
	// an hour under.
	for _, booking := range []struct {
		date  string
		hours float64
	}{
		{"2026-08-03", 0.1}, {"2026-08-03", 5.1}, {"2026-08-03", 2.8},
		{"2026-08-04", 0.56}, {"2026-08-04", 6.98}, {"2026-08-04", 0.46}, {"2026-08-04", 1.5},
		{"2026-08-05", 7},
	} {
		bookHours(t, worker, booking.date, booking.hours)
	}

	var running notices

	worker.must(worker.api(http.MethodGet, "/me/notices", nil), http.StatusOK).Data(t, &running)

	if b := running.Balance; b == nil || b.Hours != 0.5 || b.Since == nil || *b.Since != "2026-08-03" {
		t.Errorf("the running balance reads %+v, want +0.5 h since 3 August", b)
	}

	total, days := balanceOf(t, worker, "2026-08-01", "2026-08-31")
	if total != 0.5 || len(days) != 3 || days["2026-08-03"] != 0 || days["2026-08-04"] != 1.5 ||
		days["2026-08-05"] != -1 {
		t.Errorf("the overtime screen reads %v over %v, want +0.5 over 0, +1.5 and -1", total, days)
	}

	var week daysOnTheWire

	worker.must(worker.api(http.MethodGet, "/me/days?from=2026-08-03&to=2026-08-09", nil),
		http.StatusOK).Data(t, &week)

	if len(week.Days) != 7 || week.Days[0].Booked != 8 || week.Days[1].Booked != 9.5 ||
		week.Days[2].Booked != 7 || week.TotalBooked != 24.5 {
		t.Errorf("the week reads %+v, want 8, 9.5 and 7 hours on its first three days and 24.5 in all", week)
	}
}
