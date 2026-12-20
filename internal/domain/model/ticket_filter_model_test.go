package model

import (
	"testing"
	"time"
)

// A filter takes a ticket where any of its groups does, and a group where each
// of its conditions does; a filter asking nothing takes every ticket. A record
// the ticket names nothing for is none of the ids and is empty, a yes or no is
// compared as one, and a text is looked for case aside.
func TestATicketFilterTakesWhatAnyOfItsGroupsTakes(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	owner := uint(7)

	printer := &Ticket{Title: "Printer jams", QueueID: 1, StateID: 2, PriorityID: 3, TypeID: 4, OwnerID: &owner,
		Locked: true, Channel: ChannelEmail, FirstResponseDue: &past}
	scanner := &Ticket{Title: "Scanner", QueueID: 1, StateID: 5, PriorityID: 3, TypeID: 4, Channel: ChannelWeb}

	asked := func(field TicketField, operator ConditionOperator, values ...string) TicketCondition {
		return TicketCondition{Field: field, Operator: operator, Values: values}
	}

	for _, tc := range []struct {
		name             string
		filter           TicketFilter
		printer, scanner bool
	}{
		{"nothing asked", TicketFilter{}, true, true},
		{"one of the queues", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldQueue, OperatorIn, "1", "9")}}}}, true, true},
		{"none of the owners, nobody's being none", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldOwner, OperatorNotIn, "7")}}}}, false, true},
		{"nobody owns it", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldOwner, OperatorEmpty)}}}}, false, true},
		{"somebody owns it", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldOwner, OperatorNotEmpty)}}}}, true, false},
		{"both conditions of a group", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldQueue, OperatorIn, "1"), asked(FieldLocked, OperatorIs, "false")}}}}, false, true},
		{"either group", TicketFilter{Groups: []TicketConditionGroup{
			{Conditions: []TicketCondition{asked(FieldChannel, OperatorIn, "email")}},
			{Conditions: []TicketCondition{asked(FieldState, OperatorIn, "5")}},
		}}, true, true},
		{"escalated", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldEscalated, OperatorIs, "true")}}}}, true, false},
		{"the title, case aside", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldTitle, OperatorContains, "JAM")}}}}, true, false},
		{"not in the title", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldTitle, OperatorNotContains, "jam")}}}}, false, true},
		{"a state type left unresolved", TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			asked(FieldStateType, OperatorIn, "open")}}}}, false, false},
	} {
		if got := tc.filter.Matches(printer, now); got != tc.printer {
			t.Errorf("%s: the printer was taken %t, want %t", tc.name, got, tc.printer)
		}

		if got := tc.filter.Matches(scanner, now); got != tc.scanner {
			t.Errorf("%s: the scanner was taken %t, want %t", tc.name, got, tc.scanner)
		}
	}
}

// A condition on a state's type is asked as the states of that type; a type no
// state has is one of nothing, which takes no ticket, and none of nothing,
// which takes every one.
func TestAStateTypeIsAskedAsItsStates(t *testing.T) {
	now := time.Now()
	states := []*TicketState{{ID: 2, Type: StateTypeOpen}, {ID: 5, Type: StateTypeClosed}, {ID: 6, Type: StateTypeOpen}}
	open := &Ticket{StateID: 6}

	of := func(operator ConditionOperator, kinds ...string) TicketFilter {
		return TicketFilter{Groups: []TicketConditionGroup{{Conditions: []TicketCondition{
			{Field: FieldStateType, Operator: operator, Values: kinds},
		}}}}.Resolved(states)
	}

	if resolved := of(OperatorIn, "open"); !resolved.Matches(open, now) ||
		resolved.Groups[0].Conditions[0].Field != FieldState {
		t.Errorf("open was resolved to %+v; want the open states", resolved)
	}

	if of(OperatorIn, "merged").Matches(open, now) {
		t.Error("a type no state has took a ticket")
	}

	if !of(OperatorNotIn, "merged").Matches(open, now) {
		t.Error("none of a type no state has left a ticket out")
	}
}
