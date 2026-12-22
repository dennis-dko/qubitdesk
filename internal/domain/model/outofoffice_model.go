package model

import "time"

// OutOfOffice is a stretch of days an agent is away, the first and the last
// both included, and who covers for them meanwhile - kept on the account, as the
// help desk QubitDesk follows keeps it.
//
// Its days are calendar days, midnight UTC as every stored date is, and they are
// read where the account keeps its days: somebody away until the 24th is away
// until that day ends where they are, not where the server is.
//
// Being away changes what reaches the account, never what it may do. It keeps
// every right and signs in as before; what changes is who is told about its
// tickets and what happens to a ticket it holds locked.
type OutOfOffice struct {
	Start time.Time
	End   time.Time

	// SubstituteID is the account covering meanwhile, nil for nobody.
	// SubstituteName is filled in when reading, for display, and never written.
	SubstituteID   *uint
	SubstituteName string
}

// Includes reports whether day, a calendar day, falls in the period. Nothing
// falls in no period.
func (o *OutOfOffice) Includes(day time.Time) bool {
	return o != nil && !day.Before(o.Start) && !day.After(o.End)
}

// Today is the calendar day now falls on where the account keeps its days.
func (u *User) Today(now time.Time, instanceTimezone string) time.Time {
	return CalendarDay(now.In(u.TimezoneOf(instanceTimezone)))
}

// AwayAt reports whether the account is away at now.
func (u *User) AwayAt(now time.Time, instanceTimezone string) bool {
	return u.OutOfOffice.Includes(u.Today(now, instanceTimezone))
}

// OutOfOfficeAt is the account's period while it has not ended at now - planned
// or under way - and nil once its last day is over, or where there is none.
//
// An ended period is not cleared from the account by anything: what it says is
// decided by the day it is read on, so nothing has to run at midnight in every
// zone an agent keeps their days in, and nothing that runs late leaves somebody
// away for a morning longer than they said. It is replaced by the next one.
func (u *User) OutOfOfficeAt(now time.Time, instanceTimezone string) *OutOfOffice {
	if u.OutOfOffice == nil || u.Today(now, instanceTimezone).After(u.OutOfOffice.End) {
		return nil
	}

	return u.OutOfOffice
}
