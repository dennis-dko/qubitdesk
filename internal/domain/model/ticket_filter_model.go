package model

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// TicketFilter is the tickets something is about - a job's, a notification's:
// those any of its groups holds for, a group holding where every one of its
// conditions does. A filter of no group is every ticket, which a notification
// may be about and a job may not.
type TicketFilter struct {
	Groups []TicketConditionGroup
}

// TicketConditionGroup holds for a ticket where each of its conditions does.
type TicketConditionGroup struct {
	Conditions []TicketCondition
}

// TicketCondition is one thing a filter asks of a ticket: a field of it, how
// it is compared and the values it is compared with - ids for a field naming a
// record, names for one the code knows, "true" or "false", or a text.
type TicketCondition struct {
	Field    TicketField
	Operator ConditionOperator
	Values   []string

	// Dynamic is the dynamic field a condition on one asks, given it by
	// WithFields as the filter is resolved; a condition on a field that is not
	// there has none.
	Dynamic *DynamicField
}

// TicketField is what a condition asks of a ticket.
type TicketField string

// The fields a condition can ask. A state's type is asked as the states of
// that type, which the service resolves before a filter is matched.
const (
	FieldQueue        TicketField = "queue"
	FieldState        TicketField = "state"
	FieldStateType    TicketField = "stateType"
	FieldPriority     TicketField = "priority"
	FieldType         TicketField = "type"
	FieldOwner        TicketField = "owner"
	FieldResponsible  TicketField = "responsible"
	FieldServiceLevel TicketField = "serviceLevel"
	FieldChannel      TicketField = "channel"
	FieldLocked       TicketField = "locked"
	FieldTitle        TicketField = "title"
	FieldEscalated    TicketField = "escalated"

	// FieldPendingOver asks whether the moment a waiting ticket waits for has
	// come, as the scheduler judges it before it moves the ticket on.
	FieldPendingOver TicketField = "pendingOver"

	// Whether the owner or the responsible agent is away, and who covers for
	// them while they are: asked as the accounts away at the moment a filter is
	// matched, which the service resolves.
	FieldOwnerOutOfOffice       TicketField = "ownerOutOfOffice"
	FieldOwnerSubstitute        TicketField = "ownerSubstitute"
	FieldResponsibleOutOfOffice TicketField = "responsibleOutOfOffice"
	FieldResponsibleSubstitute  TicketField = "responsibleSubstitute"
)

// ConditionOperator is how a condition compares a field with its values.
type ConditionOperator string

// The operators: one of the values or none of them - a field naming nothing is
// none of them - nothing named or something, yes or no, and a text found in the
// field or not, case aside.
const (
	OperatorIn          ConditionOperator = "in"
	OperatorNotIn       ConditionOperator = "notIn"
	OperatorEmpty       ConditionOperator = "empty"
	OperatorNotEmpty    ConditionOperator = "notEmpty"
	OperatorIs          ConditionOperator = "is"
	OperatorContains    ConditionOperator = "contains"
	OperatorNotContains ConditionOperator = "notContains"
)

// FieldKind is what a field holds, which decides how it is compared and how a
// form asks for its values.
type FieldKind string

// The kinds of field: a record by id, a name the code knows, yes or no, and a
// text.
const (
	KindReference FieldKind = "reference"
	KindEnum      FieldKind = "enum"
	KindBool      FieldKind = "bool"
	KindText      FieldKind = "text"
)

// MaxFilterGroups, MaxGroupConditions and MaxConditionValues bound a filter, so
// that one written by hand in the expert mode is refused before it becomes a
// statement nobody meant.
const (
	MaxFilterGroups    = 20
	MaxGroupConditions = 20
	MaxConditionValues = 500
)

// TicketFieldDefinition is a field a condition can ask: its kind, the
// operators it is compared with, and for a field the code names, the names.
type TicketFieldDefinition struct {
	Field     TicketField
	Kind      FieldKind
	Operators []ConditionOperator
	Names     []string
}

// TicketFields are the fields a condition can ask, in the order a form offers
// them. A reference a ticket may name nothing for can be asked whether it is
// empty.
func TicketFields() []TicketFieldDefinition {
	required := []ConditionOperator{OperatorIn, OperatorNotIn}
	optional := []ConditionOperator{OperatorIn, OperatorNotIn, OperatorEmpty, OperatorNotEmpty}
	yesNo := []ConditionOperator{OperatorIs}

	types := make([]string, 0, len(StateTypes()))
	for _, kind := range StateTypes() {
		types = append(types, string(kind))
	}

	channels := make([]string, 0, len(Channels()))
	for _, channel := range Channels() {
		channels = append(channels, string(channel))
	}

	return []TicketFieldDefinition{
		{Field: FieldQueue, Kind: KindReference, Operators: required},
		{Field: FieldState, Kind: KindReference, Operators: required},
		{Field: FieldStateType, Kind: KindEnum, Operators: required, Names: types},
		{Field: FieldPriority, Kind: KindReference, Operators: required},
		{Field: FieldType, Kind: KindReference, Operators: required},
		{Field: FieldOwner, Kind: KindReference, Operators: optional},
		{Field: FieldResponsible, Kind: KindReference, Operators: optional},
		{Field: FieldOwnerOutOfOffice, Kind: KindBool, Operators: yesNo},
		{Field: FieldOwnerSubstitute, Kind: KindReference, Operators: optional},
		{Field: FieldResponsibleOutOfOffice, Kind: KindBool, Operators: yesNo},
		{Field: FieldResponsibleSubstitute, Kind: KindReference, Operators: optional},
		{Field: FieldServiceLevel, Kind: KindReference, Operators: optional},
		{Field: FieldChannel, Kind: KindEnum, Operators: required, Names: channels},
		{Field: FieldLocked, Kind: KindBool, Operators: yesNo},
		{Field: FieldTitle, Kind: KindText, Operators: []ConditionOperator{OperatorContains, OperatorNotContains}},
		{Field: FieldEscalated, Kind: KindBool, Operators: yesNo},
		{Field: FieldPendingOver, Kind: KindBool, Operators: yesNo},
	}
}

// TicketFieldOf is the definition of field, and whether there is one.
func TicketFieldOf(field TicketField) (TicketFieldDefinition, bool) {
	at := slices.IndexFunc(TicketFields(), func(definition TicketFieldDefinition) bool {
		return definition.Field == field
	})
	if at < 0 {
		return TicketFieldDefinition{}, false
	}

	return TicketFields()[at], true
}

// Empty says whether the filter asks nothing, and so takes every ticket.
func (f TicketFilter) Empty() bool {
	return !slices.ContainsFunc(f.Groups, func(group TicketConditionGroup) bool {
		return len(group.Conditions) > 0
	})
}

// Resolved is the filter with every condition on a state's type asked as the
// states of that type instead, states being every state there is: what a
// ticket stores is its state, and a type is that state's.
func (f TicketFilter) Resolved(states []*TicketState) TicketFilter {
	resolved := TicketFilter{Groups: make([]TicketConditionGroup, 0, len(f.Groups))}

	for _, group := range f.Groups {
		conditions := make([]TicketCondition, 0, len(group.Conditions))

		for _, condition := range group.Conditions {
			if condition.Field != FieldStateType {
				conditions = append(conditions, condition)

				continue
			}

			ids := make([]string, 0)

			for _, state := range states {
				if slices.Contains(condition.Values, string(state.Type)) {
					ids = append(ids, strconv.FormatUint(uint64(state.ID), 10))
				}
			}

			// A type no state has is asked as the id no record is given, so that
			// one of none takes no ticket and none of none takes every one.
			if len(ids) == 0 {
				ids = append(ids, "0")
			}

			conditions = append(conditions, TicketCondition{Field: FieldState, Operator: condition.Operator, Values: ids})
		}

		resolved.Groups = append(resolved.Groups, TicketConditionGroup{Conditions: conditions})
	}

	return resolved
}

// Matches says whether a ticket is one the filter takes, a promise judged run
// out at now. A filter is resolved before it is matched; a condition on a
// state's type or on an absence left in it takes nothing.
func (f TicketFilter) Matches(ticket *Ticket, now time.Time) bool {
	if f.Empty() {
		return true
	}

	return slices.ContainsFunc(f.Groups, func(group TicketConditionGroup) bool {
		return len(group.Conditions) > 0 && !slices.ContainsFunc(group.Conditions, func(condition TicketCondition) bool {
			return !condition.Matches(ticket, now)
		})
	})
}

// Matches says whether the condition holds for a ticket.
func (c TicketCondition) Matches(ticket *Ticket, now time.Time) bool {
	if _, dynamic := DynamicFieldName(c.Field); dynamic {
		return c.Dynamic != nil && c.compareValues(ticket.Fields[c.Dynamic.ID])
	}

	switch c.Field {
	case FieldQueue:
		return c.compareID(&ticket.QueueID)
	case FieldState:
		return c.compareID(&ticket.StateID)
	case FieldPriority:
		return c.compareID(&ticket.PriorityID)
	case FieldType:
		return c.compareID(&ticket.TypeID)
	case FieldOwner:
		return c.compareID(ticket.OwnerID)
	case FieldResponsible:
		return c.compareID(ticket.ResponsibleID)
	case FieldServiceLevel:
		return c.compareID(ticket.ServiceLevelID)
	case FieldChannel:
		return c.compareName(string(ticket.Channel))
	case FieldLocked:
		return c.compareYes(ticket.Locked)
	case FieldEscalated:
		return c.compareYes(ticket.Escalated(now))
	case FieldPendingOver:
		return c.compareYes(ticket.PendingUntil != nil && !ticket.PendingUntil.After(now))
	case FieldTitle:
		return c.compareText(ticket.Title)
	default:
		return false
	}
}

// compareID compares a record the ticket names, nil for none, with the ids.
func (c TicketCondition) compareID(id *uint) bool {
	named := id != nil && slices.Contains(c.Values, strconv.FormatUint(uint64(*id), 10))

	switch c.Operator {
	case OperatorIn:
		return named
	case OperatorNotIn:
		return !named
	case OperatorEmpty:
		return id == nil
	case OperatorNotEmpty:
		return id != nil
	default:
		return false
	}
}

// compareName compares a name the code knows with the names.
func (c TicketCondition) compareName(name string) bool {
	switch c.Operator {
	case OperatorIn:
		return slices.Contains(c.Values, name)
	case OperatorNotIn:
		return !slices.Contains(c.Values, name)
	default:
		return false
	}
}

// compareYes compares yes or no with the one value, "true" or "false".
func (c TicketCondition) compareYes(yes bool) bool {
	return c.Operator == OperatorIs && len(c.Values) == 1 && c.Values[0] == strconv.FormatBool(yes)
}

// compareText looks for the one value in a text, case aside.
func (c TicketCondition) compareText(text string) bool {
	if len(c.Values) != 1 {
		return false
	}

	found := strings.Contains(strings.ToLower(text), strings.ToLower(c.Values[0]))

	switch c.Operator {
	case OperatorContains:
		return found
	case OperatorNotContains:
		return !found
	default:
		return false
	}
}
