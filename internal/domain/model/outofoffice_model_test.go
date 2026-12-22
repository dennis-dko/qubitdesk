package model

import (
	"slices"
	"strconv"
	"testing"
	"time"
)

// A filter asks whether a ticket's owner or responsible agent is away and who
// covers for them, as the accounts away at the moment it is matched: Ann is
// away with Sam covering, Bob away with nobody, Cid here, and one ticket is
// nobody's. Nobody covers for somebody who is not away, and a ticket nobody
// owns has no owner who is away or covered.
func TestAFilterAsksWhetherTheOwnerIsAwayAndWhoCovers(t *testing.T) {
	ann, bob, cid, sam := uint(1), uint(2), uint(3), uint(4)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	today := CalendarDay(now)

	away := AbsencesAt([]*User{
		{ID: ann, OutOfOffice: &OutOfOffice{Start: today, End: today, SubstituteID: &sam}},
		{ID: bob, OutOfOffice: &OutOfOffice{Start: today.AddDate(0, 0, -1), End: today.AddDate(0, 0, 1)}},
		{ID: cid, OutOfOffice: &OutOfOffice{Start: today.AddDate(0, 0, 1), End: today.AddDate(0, 0, 2), SubstituteID: &sam}},
		{ID: sam},
	}, now, "UTC")

	tickets := map[string]*Ticket{
		"Ann's": {OwnerID: &ann, ResponsibleID: &cid},
		"Bob's": {OwnerID: &bob, ResponsibleID: &ann},
		"Cid's": {OwnerID: &cid},
		"none":  {},
	}

	sam4 := strconv.FormatUint(uint64(sam), 10)

	for _, c := range []struct {
		name      string
		condition TicketCondition
		want      []string
	}{
		{"owner away", TicketCondition{Field: FieldOwnerOutOfOffice, Operator: OperatorIs, Values: []string{"true"}},
			[]string{"Ann's", "Bob's"}},
		{"owner here", TicketCondition{Field: FieldOwnerOutOfOffice, Operator: OperatorIs, Values: []string{"false"}},
			[]string{"Cid's", "none"}},
		{"owner covered by nobody", TicketCondition{Field: FieldOwnerSubstitute, Operator: OperatorEmpty},
			[]string{"Bob's", "Cid's", "none"}},
		{"owner covered", TicketCondition{Field: FieldOwnerSubstitute, Operator: OperatorNotEmpty},
			[]string{"Ann's"}},
		{"owner covered by Sam", TicketCondition{Field: FieldOwnerSubstitute, Operator: OperatorIn, Values: []string{sam4}},
			[]string{"Ann's"}},
		{"owner not covered by Sam", TicketCondition{Field: FieldOwnerSubstitute, Operator: OperatorNotIn,
			Values: []string{sam4}}, []string{"Bob's", "Cid's", "none"}},
		{"responsible away", TicketCondition{Field: FieldResponsibleOutOfOffice, Operator: OperatorIs,
			Values: []string{"true"}}, []string{"Bob's"}},
		{"responsible covered by Sam", TicketCondition{Field: FieldResponsibleSubstitute, Operator: OperatorIn,
			Values: []string{sam4}}, []string{"Bob's"}},
	} {
		filter := TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{c.condition}}}}

		if !filter.AsksAbsence() {
			t.Errorf("%s is not seen to ask about an absence", c.name)
		}

		resolved := filter.WithAbsences(away)

		if resolved.AsksAbsence() {
			t.Errorf("%s still asks about an absence once resolved: %+v", c.name, resolved)
		}

		var got []string

		for name, ticket := range tickets {
			if resolved.Matches(ticket, now) {
				got = append(got, name)
			}
		}

		slices.Sort(got)

		if !slices.Equal(got, c.want) {
			t.Errorf("%s takes %v, want %v", c.name, got, c.want)
		}
	}
}

// Asked of nobody away, whether the owner is away takes no ticket and whether
// they are here takes every one, a ticket nobody owns included.
func TestAFilterAskingAnAbsenceOfNobodyAwayTakesNothingOrEverything(t *testing.T) {
	ann := uint(1)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

	for value, want := range map[string]bool{"true": false, "false": true} {
		filter := TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			{Field: FieldOwnerOutOfOffice, Operator: OperatorIs, Values: []string{value}},
		}}}}.WithAbsences(Absences{})

		for _, ticket := range []*Ticket{{OwnerID: &ann}, {}} {
			if got := filter.Matches(ticket, now); got != want {
				t.Errorf("owner away %s with nobody away takes %+v: %v, want %v", value, ticket, got, want)
			}
		}
	}
}
