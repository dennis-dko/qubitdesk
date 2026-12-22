package sqldb

import (
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// filterData is how a filter is kept in a JSON column: its groups of
// conditions, each condition its field, its operator and its values.
type filterData struct {
	Groups []filterGroupData `json:"groups"`
}

// filterGroupData is one group of a kept filter.
type filterGroupData struct {
	Conditions []conditionData `json:"conditions"`
}

// conditionData is one condition of a kept filter.
type conditionData struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values,omitempty"`
}

// keptFilter is what a column holding a filter may hold: the filter, or the
// criteria a job or a notification was kept with before filters had groups -
// one list of ids for each of four fields and the lock - read as one group.
type keptFilter struct {
	Groups *[]filterGroupData `json:"groups"`
	jobCriteria
}

// filterDataOf is a filter as it is kept.
func filterDataOf(filter model.TicketFilter) filterData {
	kept := filterData{Groups: make([]filterGroupData, 0, len(filter.Groups))}

	for _, group := range filter.Groups {
		conditions := make([]conditionData, 0, len(group.Conditions))
		for _, condition := range group.Conditions {
			conditions = append(conditions, conditionData{
				Field: string(condition.Field), Operator: string(condition.Operator), Values: condition.Values,
			})
		}

		kept.Groups = append(kept.Groups, filterGroupData{Conditions: conditions})
	}

	return kept
}

// filter is a kept filter as the model has it, criteria kept before filters
// had groups read as one group.
func (k keptFilter) filter() model.TicketFilter {
	if k.Groups != nil {
		return filterData{Groups: *k.Groups}.filter()
	}

	conditions := make([]model.TicketCondition, 0)

	for _, named := range []struct {
		field model.TicketField
		ids   []uint
	}{
		{model.FieldQueue, k.QueueIDs}, {model.FieldState, k.StateIDs},
		{model.FieldPriority, k.PriorityIDs}, {model.FieldType, k.TypeIDs},
	} {
		if len(named.ids) == 0 {
			continue
		}

		values := make([]string, 0, len(named.ids))
		for _, id := range named.ids {
			values = append(values, strconv.FormatUint(uint64(id), 10))
		}

		conditions = append(conditions, model.TicketCondition{Field: named.field, Operator: model.OperatorIn, Values: values})
	}

	if k.Locked != nil {
		conditions = append(conditions, model.TicketCondition{
			Field: model.FieldLocked, Operator: model.OperatorIs, Values: []string{strconv.FormatBool(*k.Locked)},
		})
	}

	if len(conditions) == 0 {
		return model.TicketFilter{}
	}

	return model.TicketFilter{Groups: []model.TicketConditionGroup{{Conditions: conditions}}}
}

// filter is a kept filter as the model has it.
func (d filterData) filter() model.TicketFilter {
	filter := model.TicketFilter{Groups: make([]model.TicketConditionGroup, 0, len(d.Groups))}

	for _, group := range d.Groups {
		conditions := make([]model.TicketCondition, 0, len(group.Conditions))
		for _, condition := range group.Conditions {
			conditions = append(conditions, model.TicketCondition{
				Field: model.TicketField(condition.Field), Operator: model.ConditionOperator(condition.Operator),
				Values: condition.Values,
			})
		}

		filter.Groups = append(filter.Groups, model.TicketConditionGroup{Conditions: conditions})
	}

	return filter
}

// filterColumns are the ticket columns a condition may ask, by field - the
// only names a filter ever puts into a statement; its values go in as
// arguments.
var filterColumns = map[model.TicketField]string{
	model.FieldQueue: "queue_id", model.FieldState: "state_id", model.FieldPriority: "priority_id",
	model.FieldType: "type_id", model.FieldOwner: "owner_id", model.FieldResponsible: "responsible_id",
	model.FieldServiceLevel: "service_level_id", model.FieldChannel: "channel", model.FieldLocked: "locked",
	model.FieldTitle: "title",
}

// escalatedWhere is a ticket whose promise has run out unkept at the moment
// given three times: none of its parts is ever unknown, so it may be negated.
const escalatedWhere = "((first_response_due IS NOT NULL AND first_response_at IS NULL AND first_response_due < ?) OR " +
	"(update_due IS NOT NULL AND update_due < ?) OR (solution_due IS NOT NULL AND closed_at IS NULL AND solution_due < ?))"

// pendingOverWhere is a waiting ticket whose moment has come at the moment
// given, as the scheduler asks it; never unknown either, so it may be negated.
const pendingOverWhere = "(pending_until IS NOT NULL AND pending_until <= ?)"

// filterWhere is a resolved filter as a condition of a statement on tickets,
// with its arguments: the groups joined by OR, a group's conditions by AND,
// and a filter asking nothing true for every ticket. It holds what Matches
// holds, but a title is compared case aside by the database's own rules, which
// fold only the ASCII letters in SQLite.
func filterWhere(filter model.TicketFilter, now time.Time) (string, []any) {
	if filter.Empty() {
		return "1 = 1", nil
	}

	groups := make([]string, 0, len(filter.Groups))
	args := make([]any, 0)

	for _, group := range filter.Groups {
		if len(group.Conditions) == 0 {
			continue
		}

		parts := make([]string, 0, len(group.Conditions))

		for _, condition := range group.Conditions {
			part, more := conditionWhere(condition, now)
			parts = append(parts, part)
			args = append(args, more...)
		}

		groups = append(groups, "("+strings.Join(parts, " AND ")+")")
	}

	return "(" + strings.Join(groups, " OR ") + ")", args
}

// conditionWhere is one condition as filterWhere puts it; a field it does not
// know takes no ticket, as Matches has it.
func conditionWhere(condition model.TicketCondition, now time.Time) (string, []any) {
	if _, dynamic := model.DynamicFieldName(condition.Field); dynamic {
		return dynamicConditionWhere(condition)
	}

	if condition.Field == model.FieldEscalated {
		if len(condition.Values) == 1 && condition.Values[0] == "false" {
			return "NOT " + escalatedWhere, []any{now, now, now}
		}

		return escalatedWhere, []any{now, now, now}
	}

	if condition.Field == model.FieldPendingOver {
		if len(condition.Values) == 1 && condition.Values[0] == "false" {
			return "NOT " + pendingOverWhere, []any{now}
		}

		return pendingOverWhere, []any{now}
	}

	column, known := filterColumns[condition.Field]
	if !known {
		return "1 = 0", nil
	}

	switch condition.Operator {
	case model.OperatorIn, model.OperatorNotIn:
		if len(condition.Values) == 0 {
			if condition.Operator == model.OperatorIn {
				return "1 = 0", nil
			}

			return "1 = 1", nil
		}

		args := make([]any, 0, len(condition.Values))
		for _, value := range condition.Values {
			args = append(args, filterArgument(condition.Field, value))
		}

		if condition.Operator == model.OperatorIn {
			return column + " IN " + marks(len(args)), args
		}

		// None of them: a column naming nothing is none of them too.
		return "(" + column + " IS NULL OR " + column + " NOT IN " + marks(len(args)) + ")", args
	case model.OperatorEmpty:
		return column + " IS NULL", nil
	case model.OperatorNotEmpty:
		return column + " IS NOT NULL", nil
	case model.OperatorIs:
		return column + " = ?", []any{len(condition.Values) == 1 && condition.Values[0] == "true"}
	case model.OperatorContains, model.OperatorNotContains:
		if len(condition.Values) != 1 {
			return "1 = 0", nil
		}

		pattern := "%" + likeEscaped(strings.ToLower(condition.Values[0])) + "%"
		if condition.Operator == model.OperatorContains {
			return "LOWER(" + column + ") LIKE ? ESCAPE '!'", []any{pattern}
		}

		return "LOWER(" + column + ") NOT LIKE ? ESCAPE '!'", []any{pattern}
	default:
		return "1 = 0", nil
	}
}

// heldWhere is a ticket holding a value of the dynamic field given as its
// argument: dynamic_field_values keeps a ticket's values by its id, beside the
// field's. A clause follows it inside the parentheses, or they are closed.
const heldWhere = "EXISTS (SELECT 1 FROM dynamic_field_values dfv WHERE dfv.object_id = tickets.id AND dfv.field_id = ?"

// dynamicConditionWhere is a condition on a dynamic field as conditionWhere puts
// it, holding what compareValues holds: whether the ticket holds a value of the
// field - one of the values, any at all, a tick, a text found in one - or does
// not, which a ticket holding none of the field's values is too. One on a field
// that is not there takes no ticket.
func dynamicConditionWhere(condition model.TicketCondition) (string, []any) {
	if condition.Dynamic == nil {
		return "1 = 0", nil
	}

	args := []any{condition.Dynamic.ID}
	negated := func(where string, negate bool) string {
		if negate {
			return "NOT " + where
		}

		return where
	}

	switch condition.Operator {
	case model.OperatorIn, model.OperatorNotIn:
		if len(condition.Values) == 0 {
			if condition.Operator == model.OperatorIn {
				return "1 = 0", nil
			}

			return "1 = 1", nil
		}

		for _, value := range condition.Values {
			args = append(args, value)
		}

		return negated(heldWhere+" AND dfv.value IN "+marks(len(condition.Values))+")",
			condition.Operator == model.OperatorNotIn), args
	case model.OperatorEmpty, model.OperatorNotEmpty:
		return negated(heldWhere+")", condition.Operator == model.OperatorEmpty), args
	case model.OperatorIs:
		return negated(heldWhere+")", len(condition.Values) != 1 || condition.Values[0] != "true"), args
	case model.OperatorContains, model.OperatorNotContains:
		if len(condition.Values) != 1 {
			return "1 = 0", nil
		}

		args = append(args, "%"+likeEscaped(strings.ToLower(condition.Values[0]))+"%")

		return negated(heldWhere+" AND LOWER(dfv.value) LIKE ? ESCAPE '!')",
			condition.Operator == model.OperatorNotContains), args
	default:
		return "1 = 0", nil
	}
}

// filterArgument is a value as its column takes it: an id as a number, which
// PostgreSQL insists on, and a name as it is.
func filterArgument(field model.TicketField, value string) any {
	if definition, known := model.TicketFieldOf(field); known && definition.Kind == model.KindReference {
		if id, err := strconv.ParseUint(value, 10, 0); err == nil {
			return id
		}

		return uint64(0)
	}

	return value
}

// likeEscaped is a text as a LIKE pattern finds it literally, the escape being
// '!' because a backslash means something different in each dialect's literals.
func likeEscaped(text string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(text)
}
