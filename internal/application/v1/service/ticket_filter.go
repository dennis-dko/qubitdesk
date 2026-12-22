package service

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// filterOf is the filter sent, checked as a job's or a notification's is kept:
// within its bounds, every group asking something, and every condition asking
// a field there is, as that field is compared, with values of its kind - ids of
// records that are there, names the code knows, yes or no, a text - each once.
// A retired record may be named, because something may well be about the
// tickets still carrying one. It answers false for a filter that is not so.
func filterOf(ctx context.Context, refs MacroReferences, sent command.TicketFilterCommand) (model.TicketFilter, bool, error) {
	if len(sent.Groups) > model.MaxFilterGroups {
		return model.TicketFilter{}, false, nil
	}

	filter := model.TicketFilter{Groups: make([]model.TicketConditionGroup, 0, len(sent.Groups))}

	for _, group := range sent.Groups {
		if len(group.Conditions) == 0 || len(group.Conditions) > model.MaxGroupConditions {
			return model.TicketFilter{}, false, nil
		}

		conditions := make([]model.TicketCondition, 0, len(group.Conditions))

		for _, condition := range group.Conditions {
			checked, ok, err := conditionOf(ctx, refs, condition)
			if err != nil || !ok {
				return model.TicketFilter{}, ok, err
			}

			conditions = append(conditions, checked)
		}

		filter.Groups = append(filter.Groups, model.TicketConditionGroup{Conditions: conditions})
	}

	return filter, true, nil
}

// conditionOf is one condition sent, checked as filterOf says.
func conditionOf(
	ctx context.Context,
	refs MacroReferences,
	sent command.TicketConditionCommand,
) (model.TicketCondition, bool, error) {
	field := model.TicketField(sent.Field)
	operator := model.ConditionOperator(sent.Operator)

	definition, known := model.TicketFieldOf(field)
	if name, dynamic := model.DynamicFieldName(field); dynamic {
		var err error
		if definition, known, err = dynamicCondition(ctx, refs.Fields, name); err != nil {
			return model.TicketCondition{}, false, err
		}
	}

	if !known || !slices.Contains(definition.Operators, operator) {
		return model.TicketCondition{}, false, nil
	}

	values := make([]string, 0, len(sent.Values))
	for _, value := range sent.Values {
		if value = strings.TrimSpace(value); !slices.Contains(values, value) {
			values = append(values, value)
		}
	}

	condition := model.TicketCondition{Field: field, Operator: operator, Values: values}

	switch operator {
	case model.OperatorEmpty, model.OperatorNotEmpty:
		return condition, len(values) == 0, nil
	case model.OperatorIs:
		return condition, len(values) == 1 && (values[0] == "true" || values[0] == "false"), nil
	case model.OperatorContains, model.OperatorNotContains:
		return condition, len(values) == 1 && values[0] != "" && !model.TooLong(values[0], model.MaxTicketTitleLength), nil
	}

	if len(values) == 0 || len(values) > model.MaxConditionValues {
		return model.TicketCondition{}, false, nil
	}

	if definition.Kind == model.KindEnum {
		return condition, !slices.ContainsFunc(values, func(value string) bool {
			return !slices.Contains(definition.Names, value)
		}), nil
	}

	for at, value := range values {
		id, err := strconv.ParseUint(value, 10, 0)
		if err != nil || id == 0 {
			return model.TicketCondition{}, false, nil
		}

		there, err := recordThere(ctx, refs, field, uint(id))
		if err != nil || !there {
			return model.TicketCondition{}, false, err
		}

		condition.Values[at] = strconv.FormatUint(id, 10)
	}

	return condition, true, nil
}

// dynamicCondition is how a condition asks the dynamic field of tickets named,
// and whether there is one - retired or not, because something may well be
// about the tickets still holding a value of it.
func dynamicCondition(
	ctx context.Context,
	fields repository.DynamicFieldRepository,
	name string,
) (model.TicketFieldDefinition, bool, error) {
	if fields == nil {
		return model.TicketFieldDefinition{}, false, nil
	}

	all, err := fields.GetAll(ctx)
	if err != nil {
		return model.TicketFieldDefinition{}, false, err
	}

	for _, field := range all {
		if field.Name == name {
			definition, ok := field.Condition()

			return definition, ok, nil
		}
	}

	return model.TicketFieldDefinition{}, false, nil
}

// recordThere says whether the record a reference field names by id is there.
func recordThere(ctx context.Context, refs MacroReferences, field model.TicketField, id uint) (bool, error) {
	var err error

	switch field {
	case model.FieldQueue:
		_, err = refs.Queues.GetByID(ctx, id)
	case model.FieldState:
		_, err = refs.Catalog.States.GetByID(ctx, id)
	case model.FieldPriority:
		_, err = refs.Catalog.Priorities.GetByID(ctx, id)
	case model.FieldType:
		_, err = refs.Catalog.Types.GetByID(ctx, id)
	case model.FieldOwner, model.FieldResponsible, model.FieldOwnerSubstitute, model.FieldResponsibleSubstitute:
		_, err = refs.Users.GetByID(ctx, id)
	case model.FieldServiceLevel:
		if refs.Levels == nil {
			return false, nil
		}

		_, err = refs.Levels.GetByID(ctx, id)
	default:
		return false, nil
	}

	if apperror.KindOf(err) == apperror.KindNotFound {
		return false, nil
	}

	return err == nil, err
}

// stateLister is where the states a filter is resolved against come from.
type stateLister interface {
	GetAll(ctx context.Context) ([]*model.TicketState, error)
}

// accountLister is where the accounts a filter's absences are read from.
type accountLister interface {
	GetAll(ctx context.Context) ([]*model.User, error)
}

// resolvedFilter is a filter as it is matched at now: every condition on a
// state's type asked as the states of that type there are now, every condition
// on a dynamic field given the field - none where fields is nil, so that such a
// condition takes no ticket - and every condition on an absence asked as the
// accounts away at now, each where it keeps its days, zone being the
// installation's. The accounts are read only for a filter that asks.
func resolvedFilter(
	ctx context.Context,
	states stateLister,
	fields repository.DynamicFieldRepository,
	accounts accountLister,
	zone string,
	now time.Time,
	filter model.TicketFilter,
) (model.TicketFilter, error) {
	all, err := states.GetAll(ctx)
	if err != nil {
		return model.TicketFilter{}, err
	}

	var known []*model.DynamicField
	if fields != nil {
		if known, err = fields.GetAll(ctx); err != nil {
			return model.TicketFilter{}, err
		}
	}

	resolved := filter.Resolved(all).WithFields(known)
	if !resolved.AsksAbsence() {
		return resolved, nil
	}

	users, err := accounts.GetAll(ctx)
	if err != nil {
		return model.TicketFilter{}, err
	}

	return resolved.WithAbsences(model.AbsencesAt(users, now, zone)), nil
}
