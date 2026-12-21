package service

import (
	"context"
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// fieldChange is one dynamic field a change gives a record new values of: the
// field, and what the record held and holds.
type fieldChange struct {
	field         *model.DynamicField
	before, after []string
}

// fieldsOf are the dynamic fields kept on one kind of record, by name; none
// where fields is nil.
func fieldsOf(
	ctx context.Context,
	fields repository.DynamicFieldRepository,
	object model.FieldObject,
) (map[string]*model.DynamicField, error) {
	byName := map[string]*model.DynamicField{}
	if fields == nil {
		return byName, nil
	}

	all, err := fields.GetAll(ctx)
	if err != nil {
		return nil, err
	}

	for _, field := range all {
		if field.Object == object {
			byName[field.Name] = field
		}
	}

	return byName, nil
}

// changedFields checks the values a change gives the dynamic fields of one
// kind of record it names, by name, against what the record holds, and
// answers those that change, in the order of their names. Each is checked
// against its field and put as the field keeps it. A field not kept on that
// kind, or not there, is refused as fields.<name>, the path the request names
// it by, so that a screen can tell it from a field of the record's own and
// show its label; so is one no longer offered that the record does not hold
// already - it may still be cleared, or kept.
func changedFields(
	ctx context.Context,
	fields repository.DynamicFieldRepository,
	object model.FieldObject,
	held map[uint][]string,
	sent map[string][]string,
) ([]fieldChange, error) {
	if len(sent) == 0 {
		return nil, nil
	}

	byName, err := fieldsOf(ctx, fields, object)
	if err != nil {
		return nil, err
	}

	var (
		invalid []string
		changed []fieldChange
	)

	for _, name := range sortedNames(sent) {
		field, known := byName[name]
		if !known {
			invalid = append(invalid, "fields."+name)

			continue
		}

		current := held[field.ID]

		if !field.Valid && len(current) == 0 && len(sent[name]) > 0 {
			invalid = append(invalid, "fields."+name)

			continue
		}

		values, ok := field.Normalized(sent[name], current)
		if !ok {
			invalid = append(invalid, "fields."+name)

			continue
		}

		if slices.Equal(values, current) || (len(values) == 0 && len(current) == 0) {
			continue
		}

		changed = append(changed, fieldChange{field: field, before: current, after: values})
	}

	if len(invalid) > 0 {
		return nil, apperror.InvalidFields(invalid...)
	}

	return changed, nil
}

// changesOf are the changes as a record carries them to be written, by field
// id; none where nothing changes.
func changesOf(changed []fieldChange) map[uint][]string {
	if len(changed) == 0 {
		return nil
	}

	changes := make(map[uint][]string, len(changed))
	for _, one := range changed {
		changes[one.field.ID] = one.after
	}

	return changes
}

// namedFields are the values a record holds by field name, as the API hands
// them out: a field it holds no value of is not among them.
func namedFields(
	ctx context.Context,
	fields repository.DynamicFieldRepository,
	object model.FieldObject,
	held map[uint][]string,
) (map[string][]string, error) {
	named := map[string][]string{}
	if len(held) == 0 {
		return named, nil
	}

	byName, err := fieldsOf(ctx, fields, object)
	if err != nil {
		return nil, err
	}

	for name, field := range byName {
		if values := held[field.ID]; len(values) > 0 {
			named[name] = slices.Clone(values)
		}
	}

	return named, nil
}
