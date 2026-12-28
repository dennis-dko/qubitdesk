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

// naming are the items a filter allows that name its contact or its organisation,
// in the order it says.
//
// What a version names stands among its values, which are JSON. The database picks
// the versions that hold the id somewhere behind the key of an attribute naming a
// contact or an organisation, and each of those is then read under the definition
// it was written with, because what holds the id there may be another attribute.
func (r *ConfigItemRepository) naming(
	ctx context.Context,
	filter repository.ConfigItemFilter,
) ([]*model.ConfigItem, error) {
	definitions, err := r.definitions(ctx)
	if err != nil {
		return nil, err
	}

	condition, args := itemsAllowed(filter)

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

	// Of the version only what an item has no column of the same name for, so that
	// the condition and the order mean the item's.
	order, places := itemOrder(filter.Sort)

	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT "+configItemColumns+", version.definition_id, version.data "+
		"FROM config_items JOIN (SELECT id AS standing_id, definition_id, data FROM config_item_versions) AS version "+
		"ON version.standing_id = config_items.version_id "+
		"WHERE "+condition+" AND ("+strings.Join(held, " OR ")+") ORDER BY "+order), append(args, places...)...)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	var named []*model.ConfigItem

	for rows.Next() {
		var (
			definition uint
			values     string
			data       model.AttributeData
		)

		item, err := scanConfigItem(rows, &definition, &values)
		if err != nil {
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
