package model

import "time"

// Access is whether an account may be used: in use, deactivated until somebody
// activates it again, or locked until a moment, after which it is in use again.
//
// Taking an account out of use is what keeps somebody out without erasing them:
// deleting one releases its tickets and leaves what it wrote named by a number
// alone, so without this, keeping a leaver's name on their work would mean
// leaving them a way in. Decided by the maintainer on 2026-12-06, for the time
// recording this was cloned from.
type Access string

// The three ways an account can stand.
const (
	AccessActive      Access = "active"
	AccessDeactivated Access = "deactivated"
	AccessLocked      Access = "locked"
)

// AccessAt is how the account stands at now. A lock whose end has passed is an
// account in use again, so nothing has to run for a lock to end.
func (u *User) AccessAt(now time.Time) Access {
	switch {
	case u.DeactivatedAt == nil:
		return AccessActive
	case u.LockedUntil == nil:
		return AccessDeactivated
	case now.Before(*u.LockedUntil):
		return AccessLocked
	default:
		return AccessActive
	}
}

// LockEnd is when a lock whose last day is lastDay ends: the start of the day
// after it, where the account keeps its days. A lock is set by the day, as
// "locked until the 20th", and that means the whole of the 20th where its owner
// works rather than in UTC, which would end it hours early west of Greenwich.
func LockEnd(lastDay time.Time, location *time.Location) time.Time {
	day := CalendarDay(lastDay)

	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, location)
}

// LastLockedDay is the last day of the lock that ends at end, read where the
// account keeps its days: the day a person is told they are locked until.
func LastLockedDay(end time.Time, location *time.Location) time.Time {
	return CalendarDay(end.In(location).Add(-time.Nanosecond))
}
