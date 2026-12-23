package service

import (
	"context"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DynamicFieldApplicationService administers the dynamic fields an
// installation adds to its records. A field is checked whole as it is saved -
// a name that identifies it, a kind of record and a type there are, options
// for a selection and none for anything else - so that a field which saves is
// one a record can hold values of. Its name, its record and its type are kept
// as it was made, because the values it holds were kept under them; a field
// holding values is retired rather than deleted, and the refusal says how many
// records hold them.
type DynamicFieldApplicationService struct {
	fields repository.DynamicFieldRepository
}

// NewDynamicFieldApplicationService wires the dynamic fields.
func NewDynamicFieldApplicationService(fields repository.DynamicFieldRepository) *DynamicFieldApplicationService {
	return &DynamicFieldApplicationService{fields: fields}
}

// List reads every field, by the kind of record it is kept on, then in its
// order.
func (s *DynamicFieldApplicationService) List(ctx context.Context) ([]*model.DynamicField, error) {
	return s.fields.GetAll(ctx)
}

func (s *DynamicFieldApplicationService) Get(ctx context.Context, id uint) (*model.DynamicField, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.fields.GetByID(ctx, id)
}

func (s *DynamicFieldApplicationService) Create(
	ctx context.Context,
	cmd command.DynamicFieldCommand,
) (*model.DynamicField, error) {
	var missing []string

	for name, given := range map[string]bool{
		"name": cmd.Name != nil, "label": cmd.Label != nil, "object": cmd.Object != nil, "type": cmd.Type != nil,
	} {
		if !given {
			missing = append(missing, name)
		}
	}

	if len(missing) > 0 {
		slices.Sort(missing)

		return nil, apperror.InvalidFields(missing...)
	}

	field := &model.DynamicField{
		Name: strings.TrimSpace(*cmd.Name), Object: model.FieldObject(strings.TrimSpace(*cmd.Object)),
		Type: model.DynamicFieldType(strings.TrimSpace(*cmd.Type)), Valid: true,
	}

	var invalid []string

	if !model.ValidFieldName(field.Name) {
		invalid = append(invalid, "name")
	}

	if !slices.Contains(model.FieldObjects(), field.Object) {
		invalid = append(invalid, "object")
	}

	if !slices.Contains(model.DynamicFieldTypes(), field.Type) {
		invalid = append(invalid, "type")
	}

	invalid = append(invalid, applyField(field, cmd)...)

	if len(invalid) > 0 {
		return nil, apperror.InvalidFields(invalid...)
	}

	return s.fields.Save(ctx, field)
}

func (s *DynamicFieldApplicationService) Update(
	ctx context.Context,
	id uint,
	cmd command.DynamicFieldCommand,
) (*model.DynamicField, error) {
	field, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}

	var invalid []string

	for name, sent := range map[string]*string{"name": cmd.Name, "object": cmd.Object, "type": cmd.Type} {
		kept := map[string]string{"name": field.Name, "object": string(field.Object), "type": string(field.Type)}[name]
		if sent != nil && strings.TrimSpace(*sent) != kept {
			invalid = append(invalid, name)
		}
	}

	invalid = append(invalid, applyField(field, cmd)...)

	if len(invalid) > 0 {
		slices.Sort(invalid)

		return nil, apperror.InvalidFields(invalid...)
	}

	return s.fields.Update(ctx, field)
}

func (s *DynamicFieldApplicationService) Delete(ctx context.Context, id uint) error {
	field, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	if field.Internal {
		return apperror.Conflictf("the field %q is the installation's own and stays; make it invalid instead",
			field.Name).WithCode("fieldInternal", field.Name)
	}

	used, err := s.fields.CountValues(ctx, id)
	if err != nil {
		return err
	}

	if used > 0 {
		return apperror.Conflictf("%d record(s) hold a value of the field %q; make it invalid instead of deleting it",
			used, field.Name).WithCode("fieldInUse", field.Name, used)
	}

	return s.fields.Delete(ctx, id)
}

// applyField writes onto field what may change about it and answers the fields of
// cmd it refuses: a label, options a selection offers - each key once, and a
// key and words to every one - and none for any other type, a bound a text
// may take, and a place.
func applyField(field *model.DynamicField, cmd command.DynamicFieldCommand) []string {
	var invalid []string

	if cmd.Label != nil {
		field.Label = strings.TrimSpace(*cmd.Label)
	}

	if cmd.Options != nil {
		field.Options = make([]model.FieldOption, 0, len(*cmd.Options))
		for _, option := range *cmd.Options {
			field.Options = append(field.Options, model.FieldOption{
				Key: strings.TrimSpace(option.Key), Label: strings.TrimSpace(option.Label),
			})
		}
	}

	if cmd.MaxLength != nil {
		field.MaxLength = *cmd.MaxLength
	}

	if cmd.Customer != nil {
		field.Customer = *cmd.Customer
	}

	if cmd.Comment != nil {
		field.Comment = strings.TrimSpace(*cmd.Comment)
	}

	if !applyValidity(&field.Valid, &field.InvalidForNow, cmd.Valid, cmd.Validity) {
		invalid = append(invalid, "validity")
	}

	if cmd.Position != nil {
		field.Position = *cmd.Position
	}

	if field.Label == "" || model.TooLong(field.Label, model.MaxNameLength) {
		invalid = append(invalid, "label")
	}

	if model.TooLong(field.Comment, model.MaxDescriptionLength) {
		invalid = append(invalid, "comment")
	}

	selecting := field.Type == model.DynamicSelection || field.Type == model.DynamicMultiselect
	if selecting != (len(field.Options) > 0) || !optionsFit(field.Options) {
		invalid = append(invalid, "options")
	}

	text := field.Type == model.DynamicText || field.Type == model.DynamicTextarea
	if field.MaxLength < 0 || field.MaxLength > model.MaxFieldValueLength || (!text && field.MaxLength != 0) {
		invalid = append(invalid, "maxLength")
	}

	if field.Position < 0 || field.Position > model.MaxFieldPosition {
		invalid = append(invalid, "position")
	}

	return invalid
}

// optionsFit says whether options can be offered: no more than a field keeps,
// each with a key and words, and no key twice.
func optionsFit(options []model.FieldOption) bool {
	if len(options) > model.MaxFieldOptions {
		return false
	}

	for i, option := range options {
		if option.Key == "" || option.Label == "" || model.TooLong(option.Key, model.MaxNameLength) ||
			model.TooLong(option.Label, model.MaxNameLength) ||
			slices.ContainsFunc(options[:i], func(other model.FieldOption) bool { return other.Key == option.Key }) {
			return false
		}
	}

	return true
}
