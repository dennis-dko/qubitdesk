package model_test

import (
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// An account stands as its two fields say, and a lock whose end has passed is an
// account in use again without anything having had to end it.
func TestAnAccountStandsAsItsAccessSays(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	before, after := now.Add(-time.Hour), now.Add(time.Hour)

	for _, c := range []struct {
		name          string
		deactivatedAt *time.Time
		lockedUntil   *time.Time
		want          model.Access
	}{
		{"in use", nil, nil, model.AccessActive},
		{"deactivated", &before, nil, model.AccessDeactivated},
		{"locked", &before, &after, model.AccessLocked},
		{"a lock that has ended", &before, &before, model.AccessActive},
		{"a lock ending this very moment", &before, &now, model.AccessActive},
	} {
		user := model.User{DeactivatedAt: c.deactivatedAt, LockedUntil: c.lockedUntil}

		if got := user.AccessAt(now); got != c.want {
			t.Errorf("%s: the account stands %q, want %q", c.name, got, c.want)
		}
	}
}

// A lock set by its last day lasts the whole of that day where the account keeps
// its days, and is shown by that day again - east of Greenwich, at it, and west
// of it, where an end read in UTC would have let somebody back in hours early.
func TestALockLastsItsWholeLastDayWhereTheAccountIs(t *testing.T) {
	lastDay := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

	for _, name := range []string{"Europe/Berlin", "UTC", "America/New_York", "Pacific/Auckland"} {
		zone, err := time.LoadLocation(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}

		end := model.LockEnd(lastDay, zone)

		if want := time.Date(2026, 12, 21, 0, 0, 0, 0, zone); !end.Equal(want) {
			t.Errorf("%s: a lock until the 20th ends %v, want the start of the 21st there, %v", name, end, want)
		}

		if got := model.LastLockedDay(end, zone); !got.Equal(lastDay) {
			t.Errorf("%s: the lock is shown as lasting until %v, want %v", name, got, lastDay)
		}
	}
}
