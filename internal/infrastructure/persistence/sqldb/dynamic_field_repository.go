package sqldb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// DynamicFieldRepository keeps the dynamic fields in dynamic_fields; their
// values are written by each record's own repository, in its transaction,
// through writeFieldChanges.
type DynamicFieldRepository struct{ base }

// NewDynamicFieldRepository creates the repository over db.
func NewDynamicFieldRepository(db DB, dialect string) *DynamicFieldRepository {
	return &DynamicFieldRepository{base{db: db, dialect: dialect}}
}

var _ repository.DynamicFieldRepository = (*DynamicFieldRepository)(nil)

const dynamicFieldColumns = "id, name, label, object, field_type, options, max_length, customer, internal, valid, invalid_for_now, position, comment"

// fieldOption is an option as the options column keeps it.
type fieldOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func scanDynamicField(row interface{ Scan(dest ...any) error }) (*model.DynamicField, error) {
	var (
		field         model.DynamicField
		object, typed string
		options       string
	)

	if err := row.Scan(&field.ID, &field.Name, &field.Label, &object, &typed, &options, &field.MaxLength,
		&field.Customer, &field.Internal, &field.Valid, &field.InvalidForNow, &field.Position, &field.Comment); err != nil {
		return nil, err
	}

	field.Object, field.Type = model.FieldObject(object), model.DynamicFieldType(typed)

	var kept []fieldOption
	if options != "" {
		if err := json.Unmarshal([]byte(options), &kept); err != nil {
			return nil, err
		}
	}

	for _, option := range kept {
		field.Options = append(field.Options, model.FieldOption{Key: option.Key, Label: option.Label})
	}

	return &field, nil
}

// optionsText is a field's options as the options column keeps them.
func optionsText(options []model.FieldOption) (string, error) {
	kept := make([]fieldOption, 0, len(options))
	for _, option := range options {
		kept = append(kept, fieldOption{Key: option.Key, Label: option.Label})
	}

	text, err := json.Marshal(kept)

	return string(text), err
}

func (r *DynamicFieldRepository) GetAll(ctx context.Context) ([]*model.DynamicField, error) {
	rows, err := r.db.QueryContext(ctx,
		"SELECT "+dynamicFieldColumns+" FROM dynamic_fields ORDER BY object, position, name")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	fields := make([]*model.DynamicField, 0)

	for rows.Next() {
		field, scanErr := scanDynamicField(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		fields = append(fields, field)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return fields, nil
}

func (r *DynamicFieldRepository) GetByID(ctx context.Context, id uint) (*model.DynamicField, error) {
	field, err := scanDynamicField(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+dynamicFieldColumns+" FROM dynamic_fields WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("field", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return field, nil
}

func (r *DynamicFieldRepository) Save(ctx context.Context, field *model.DynamicField) (*model.DynamicField, error) {
	options, err := optionsText(field.Options)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	id, err := r.insert(ctx, "INSERT INTO dynamic_fields (name, label, object, field_type, options, max_length, "+
		"customer, internal, valid, invalid_for_now, position, comment) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		field.Name, field.Label, string(field.Object), string(field.Type), options, field.MaxLength, field.Customer,
		field.Internal, field.Valid, field.InvalidForNow, field.Position, field.Comment)
	if err != nil {
		return nil, translateDynamicFieldErr(err, field.Name)
	}

	return r.GetByID(ctx, id)
}

// Update writes what may change about a field: never its name, its object or
// its type, which what it holds already was kept under.
func (r *DynamicFieldRepository) Update(ctx context.Context, field *model.DynamicField) (*model.DynamicField, error) {
	options, err := optionsText(field.Options)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	found, err := r.update(ctx, "dynamic_fields", "UPDATE dynamic_fields SET label = ?, options = ?, max_length = ?, "+
		"customer = ?, valid = ?, invalid_for_now = ?, position = ?, comment = ? WHERE id = ?",
		field.ID, field.Label, options, field.MaxLength, field.Customer, field.Valid, field.InvalidForNow, field.Position,
		field.Comment, field.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	if !found {
		return nil, apperror.NotFound("field", strconv.FormatUint(uint64(field.ID), 10))
	}

	return r.GetByID(ctx, field.ID)
}

func (r *DynamicFieldRepository) Delete(ctx context.Context, id uint) error {
	removed, err := r.exec(ctx, "DELETE FROM dynamic_fields WHERE id = ?", id)
	if err != nil {
		return apperror.Internal(err)
	}

	if removed == 0 {
		return apperror.NotFound("field", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *DynamicFieldRepository) CountValues(ctx context.Context, id uint) (int, error) {
	var count int

	if err := r.db.QueryRowContext(ctx, r.rebind(
		"SELECT COUNT(DISTINCT object_id) FROM dynamic_field_values WHERE field_id = ?"), id).Scan(&count); err != nil {
		return 0, apperror.Internal(err)
	}

	return count, nil
}

func translateDynamicFieldErr(err error, name string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a field named %q exists already", name).WithCode("fieldNameTaken", name)
	}

	return apperror.Internal(err)
}

// fieldValues reads the values a record of a kind holds, by field, in the
// order they were given.
func fieldValues(ctx context.Context, q base, object model.FieldObject, objectID uint) (map[uint][]string, error) {
	rows, err := q.db.QueryContext(ctx, q.rebind("SELECT v.field_id, v.value FROM dynamic_field_values v "+
		"JOIN dynamic_fields f ON f.id = v.field_id WHERE f.object = ? AND v.object_id = ? "+
		"ORDER BY v.field_id, v.position, v.id"), string(object), objectID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	values := map[uint][]string{}

	for rows.Next() {
		var (
			field uint
			value string
		)

		if err := rows.Scan(&field, &value); err != nil {
			return nil, apperror.Internal(err)
		}

		values[field] = append(values[field], value)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return values, nil
}

// writeFieldChanges puts each changed field's values in place of the ones the
// record held, inside the transaction writing the record.
func writeFieldChanges(ctx context.Context, tx base, objectID uint, changes map[uint][]string) error {
	for field, values := range changes {
		if _, err := tx.exec(ctx, "DELETE FROM dynamic_field_values WHERE field_id = ? AND object_id = ?",
			field, objectID); err != nil {
			return apperror.Internal(err)
		}

		for at, value := range values {
			if _, err := tx.exec(ctx, "INSERT INTO dynamic_field_values (field_id, object_id, position, value) "+
				"VALUES (?, ?, ?, ?)", field, objectID, at, value); err != nil {
				return apperror.Internal(err)
			}
		}
	}

	return nil
}

// deleteFieldValues removes every value a record of a kind holds, inside the
// transaction deleting the record.
func deleteFieldValues(ctx context.Context, tx base, object model.FieldObject, objectID uint) error {
	if _, err := tx.exec(ctx, "DELETE FROM dynamic_field_values WHERE object_id = ? AND field_id IN "+
		"(SELECT id FROM dynamic_fields WHERE object = ?)", objectID, string(object)); err != nil {
		return apperror.Internal(err)
	}

	return nil
}
