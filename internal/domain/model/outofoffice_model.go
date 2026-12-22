package model

import (
	"slices"
	"strconv"
	"time"
)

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

// Absences are the accounts away at a moment, each with the colleague covering
// for it - nil where nobody does.
type Absences map[uint]*uint

// AbsencesAt are the accounts among users away at now, each read where it
// keeps its days.
func AbsencesAt(users []*User, now time.Time, instanceTimezone string) Absences {
	away := Absences{}

	for _, user := range users {
		if user.AwayAt(now, instanceTimezone) {
			away[user.ID] = user.OutOfOffice.SubstituteID
		}
	}

	return away
}

// AsksAbsence reports whether a condition of the filter asks about an absence,
// which only the absences of the moment it is matched at can answer.
func (f TicketFilter) AsksAbsence() bool {
	return slices.ContainsFunc(f.Groups, func(group TicketConditionGroup) bool {
		return slices.ContainsFunc(group.Conditions, func(condition TicketCondition) bool {
			_, absence := absenceOf(condition.Field)

			return absence
		})
	})
}

// WithAbsences is the filter with every condition on an owner's or a
// responsible agent's absence asked as the accounts away: whether the owner is
// away is whether they are one of them, and who covers for the owner is which
// of them somebody covers for. Nobody covers for an owner who is not away, so
// asking that nobody covers is asking that the owner is none of the absent with
// a substitute - which a ticket nobody owns is not either.
func (f TicketFilter) WithAbsences(away Absences) TicketFilter {
	resolved := TicketFilter{Groups: make([]TicketConditionGroup, 0, len(f.Groups))}

	for _, group := range f.Groups {
		conditions := make([]TicketCondition, 0, len(group.Conditions))

		for _, condition := range group.Conditions {
			conditions = append(conditions, away.resolve(condition))
		}

		resolved.Groups = append(resolved.Groups, TicketConditionGroup{Conditions: conditions})
	}

	return resolved
}

// absenceOf is the person a field asks the absence of, and whether it asks one.
func absenceOf(field TicketField) (TicketField, bool) {
	switch field {
	case FieldOwnerOutOfOffice, FieldOwnerSubstitute:
		return FieldOwner, true
	case FieldResponsibleOutOfOffice, FieldResponsibleSubstitute:
		return FieldResponsible, true
	default:
		return "", false
	}
}

// resolve is one condition on an absence asked as the accounts away, and any
// other as it is.
func (away Absences) resolve(condition TicketCondition) TicketCondition {
	person, absence := absenceOf(condition.Field)
	if !absence {
		return condition
	}

	anyone := func(*uint) bool { return true }
	covered := func(substitute *uint) bool { return substitute != nil }
	coveredBy := func(substitute *uint) bool {
		return substitute != nil && slices.Contains(condition.Values, strconv.FormatUint(uint64(*substitute), 10))
	}

	if condition.Field == FieldOwnerOutOfOffice || condition.Field == FieldResponsibleOutOfOffice {
		return away.asked(person, len(condition.Values) == 1 && condition.Values[0] == "true", anyone)
	}

	switch condition.Operator {
	case OperatorIn:
		return away.asked(person, true, coveredBy)
	case OperatorNotIn:
		return away.asked(person, false, coveredBy)
	case OperatorEmpty:
		return away.asked(person, false, covered)
	case OperatorNotEmpty:
		return away.asked(person, true, covered)
	default:
		return TicketCondition{Field: person, Operator: OperatorIn}
	}
}

// asked is a condition on person: one of the absent accounts whose substitute
// takes, or none of them. Where there is none the list is empty, which both a
// ticket and the database answer as one of none taking nothing and none of none
// taking everything.
func (away Absences) asked(person TicketField, oneOf bool, takes func(substitute *uint) bool) TicketCondition {
	ids := make([]string, 0, len(away))

	for id, substitute := range away {
		if takes(substitute) {
			ids = append(ids, strconv.FormatUint(uint64(id), 10))
		}
	}

	slices.Sort(ids)

	operator := OperatorNotIn
	if oneOf {
		operator = OperatorIn
	}

	return TicketCondition{Field: person, Operator: operator, Values: ids}
}
