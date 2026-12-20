package model

import (
	"slices"
	"strconv"
	"strings"
)

// dynamicPrefix stands before a dynamic field's name where a condition asks the
// field: the name, because it is what never changes about a field.
const dynamicPrefix = "dynamic."

// DynamicFieldCondition is the field a condition asks a dynamic field of
// tickets by.
func DynamicFieldCondition(name string) TicketField {
	return TicketField(dynamicPrefix + name)
}

// DynamicFieldName is the name of the dynamic field a condition's field asks,
// and whether it asks one.
func DynamicFieldName(field TicketField) (string, bool) {
	return strings.CutPrefix(string(field), dynamicPrefix)
}

// Condition is how a condition asks the field of a ticket: one of a list's
// options or none of them, a text found in it or not, a box ticked or not,
// and whether it holds anything at all - a day and a moment only that, for
// now. A field not kept on tickets cannot be asked of one.
func (f DynamicField) Condition() (TicketFieldDefinition, bool) {
	if f.Object != FieldOnTicket {
		return TicketFieldDefinition{}, false
	}

	definition := TicketFieldDefinition{Field: DynamicFieldCondition(f.Name)}
	held := []ConditionOperator{OperatorEmpty, OperatorNotEmpty}

	switch f.Type {
	case DynamicSelection, DynamicMultiselect:
		definition.Kind = KindEnum
		definition.Operators = append([]ConditionOperator{OperatorIn, OperatorNotIn}, held...)

		for _, option := range f.Options {
			definition.Names = append(definition.Names, option.Key)
		}
	case DynamicCheckbox:
		definition.Kind = KindBool
		definition.Operators = []ConditionOperator{OperatorIs}
	case DynamicText, DynamicTextarea:
		definition.Kind = KindText
		definition.Operators = append([]ConditionOperator{OperatorContains, OperatorNotContains}, held...)
	default:
		definition.Kind = KindText
		definition.Operators = held
	}

	return definition, true
}

// WithFields is the filter with each condition on a dynamic field given the
// field it asks, by its name among the fields of tickets; a condition on one
// that is not there keeps none, and takes no ticket.
func (f TicketFilter) WithFields(fields []*DynamicField) TicketFilter {
	known := TicketFilter{Groups: make([]TicketConditionGroup, 0, len(f.Groups))}

	for _, group := range f.Groups {
		conditions := slices.Clone(group.Conditions)

		for at, condition := range conditions {
			name, dynamic := DynamicFieldName(condition.Field)
			if !dynamic {
				continue
			}

			conditions[at].Dynamic = nil

			for _, field := range fields {
				if field.Name == name && field.Object == FieldOnTicket {
					conditions[at].Dynamic = field
				}
			}
		}

		known.Groups = append(known.Groups, TicketConditionGroup{Conditions: conditions})
	}

	return known
}

// compareValues compares the values a ticket holds of a dynamic field with the
// condition's: one of them or none - holding nothing is none of them - held at
// all or not, ticked or not, and a text found in any of them or in none, case
// aside.
func (c TicketCondition) compareValues(held []string) bool {
	chosen := slices.ContainsFunc(held, func(value string) bool { return slices.Contains(c.Values, value) })

	switch c.Operator {
	case OperatorIn:
		return chosen
	case OperatorNotIn:
		return !chosen
	case OperatorEmpty:
		return len(held) == 0
	case OperatorNotEmpty:
		return len(held) > 0
	case OperatorIs:
		return len(c.Values) == 1 && c.Values[0] == strconv.FormatBool(len(held) > 0)
	case OperatorContains, OperatorNotContains:
		if len(c.Values) != 1 {
			return false
		}

		found := slices.ContainsFunc(held, func(value string) bool {
			return strings.Contains(strings.ToLower(value), strings.ToLower(c.Values[0]))
		})

		return found == (c.Operator == OperatorContains)
	default:
		return false
	}
}
