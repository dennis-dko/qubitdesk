package sqldb

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// naming narrows the items a condition allows to those the filter's contact or
// organisation is named by, and answers their ids by name.
//
// What a version names stands among its values, which are JSON. The database picks
// the versions that hold the id somewhere behind the key of an attribute naming a
// contact or an organisation, and each of those is then read under the definition
// it was written with, because what holds the id there may be another attribute.
func (r *ConfigItemRepository) naming(
	ctx context.Context,
	filter repository.ConfigItemFilter,
	condition string,
	args []any,
) ([]uint, error) {
	definitions, err := r.definitions(ctx)
	if err != nil {
		return nil, err
	}

	var held []string

	for _, asked := range []struct {
		kind model.AttributeType
		id   uint
	}{{model.AttributeContact, filter.ContactID}, {model.AttributeOrganisation, filter.OrganisationID}} {
		if asked.id == 0 {
			continue
		}

		for _, key := range keysOf(definitions, asked.kind) {
			held = append(held, "version.data LIKE ? ESCAPE '!'")
			args = append(args, `%"`+likeLiteral(key)+`":[%"value":"`+strconv.FormatUint(uint64(asked.id), 10)+`"%`)
		}
	}

	if len(held) == 0 {
		return nil, nil
	}

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT item.id, version.definition_id, version.data FROM "+
		"(SELECT id, name, version_id FROM config_items WHERE "+condition+") AS item "+
		"JOIN config_item_versions AS version ON version.id = item.version_id "+
		"WHERE "+strings.Join(held, " OR ")+" ORDER BY item.name, item.id"), args...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	var named []uint

	for rows.Next() {
		var (
			item, definition uint
			values           string
			data             model.AttributeData
		)

		if err := rows.Scan(&item, &definition, &values); err != nil {
			return nil, apperror.Internal(err)
		}

		if err := json.Unmarshal([]byte(values), &data); err != nil {
			return nil, apperror.Internal(err)
		}

		if under := definitions[definition]; under.Names(data, model.AttributeContact, filter.ContactID) ||
			under.Names(data, model.AttributeOrganisation, filter.OrganisationID) {
			named = append(named, item)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return named, nil
}

// keysOf are the keys attributes of one type stand under in any of the
// definitions, in order.
func keysOf(definitions map[uint]*model.ClassDefinition, kind model.AttributeType) []string {
	keys := map[string]bool{}

	for _, definition := range definitions {
		for _, key := range definition.KeysOf(kind) {
			keys[key] = true
		}
	}

	return slices.Sorted(maps.Keys(keys))
}

// definitions are the definitions of every class in all their versions, by id.
func (r *ConfigItemRepository) definitions(ctx context.Context) (map[uint]*model.ClassDefinition, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+classDefinitionColumns+" FROM ci_class_definitions")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	definitions := map[uint]*model.ClassDefinition{}

	for rows.Next() {
		definition, scanErr := scanClassDefinition(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		definitions[definition.ID] = definition
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return definitions, nil
}
