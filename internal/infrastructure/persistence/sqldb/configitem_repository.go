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

// ConfigItemRepository keeps the configuration items in config_items and their
// versions in config_item_versions, a version's values as JSON.
type ConfigItemRepository struct{ base }

// NewConfigItemRepository creates the repository for the given dialect.
func NewConfigItemRepository(db DB, dialect string) *ConfigItemRepository {
	return &ConfigItemRepository{base{db: db, dialect: dialect}}
}

var _ repository.ConfigItemRepository = (*ConfigItemRepository)(nil)

const configItemColumns = "id, number, class_id, name, deployment_state_id, incident_state_id, version_id, " +
	"version_count, created_at, changed_at, created_by, changed_by"

const configItemVersionColumns = "id, item_id, definition_id, name, deployment_state_id, incident_state_id, data, " +
	"created_at, created_by"

// scanConfigItem reads an item, and into beside what was selected behind its columns.
func scanConfigItem(row scanner, beside ...any) (*model.ConfigItem, error) {
	var (
		item   model.ConfigItem
		number sql.NullString
	)

	if err := row.Scan(append([]any{&item.ID, &number, &item.ClassID, &item.Name, &item.DeploymentStateID,
		&item.IncidentStateID, &item.VersionID, &item.VersionCount, &item.CreatedAt, &item.ChangedAt,
		&item.CreatedBy, &item.ChangedBy}, beside...)...); err != nil {
		return nil, err
	}

	item.Number = number.String

	return &item, nil
}

func scanConfigItemVersion(row scanner) (*model.ConfigItemVersion, error) {
	var (
		version model.ConfigItemVersion
		data    string
	)

	if err := row.Scan(&version.ID, &version.ItemID, &version.DefinitionID, &version.Name,
		&version.DeploymentStateID, &version.IncidentStateID, &data, &version.CreatedAt,
		&version.CreatedBy); err != nil {
		return nil, err
	}

	if err := json.Unmarshal([]byte(data), &version.Data); err != nil {
		return nil, err
	}

	return &version, nil
}

func (r *ConfigItemRepository) GetByID(ctx context.Context, id uint) (*model.ConfigItem, error) {
	return r.item(ctx, r.base, id)
}

// item reads one item through the connection or the transaction given.
func (r *ConfigItemRepository) item(ctx context.Context, through base, id uint) (*model.ConfigItem, error) {
	row := through.db.QueryRowContext(ctx, through.rebind("SELECT "+configItemColumns+" FROM config_items WHERE id = ?"), id)

	item, err := scanConfigItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("configitem", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return item, nil
}

func (r *ConfigItemRepository) Versions(ctx context.Context, itemID uint) ([]*model.ConfigItemVersion, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind("SELECT "+configItemVersionColumns+
		" FROM config_item_versions WHERE item_id = ? ORDER BY id DESC"), itemID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	versions := make([]*model.ConfigItemVersion, 0)

	for rows.Next() {
		version, scanErr := scanConfigItemVersion(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		versions = append(versions, version)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return versions, nil
}

func (r *ConfigItemRepository) Version(ctx context.Context, id uint) (*model.ConfigItemVersion, error) {
	row := r.db.QueryRowContext(ctx, r.rebind("SELECT "+configItemVersionColumns+
		" FROM config_item_versions WHERE id = ?"), id)

	version, err := scanConfigItemVersion(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("configitemversion", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return version, nil
}

func (r *ConfigItemRepository) Create(
	ctx context.Context,
	item *model.ConfigItem,
	first *model.ConfigItemVersion,
	numberOf func(id uint) string,
) (*model.ConfigItem, error) {
	var stored *model.ConfigItem

	err := r.withTx(ctx, func(tx base) error {
		id, err := tx.insert(ctx, "INSERT INTO config_items (class_id, name, deployment_state_id, incident_state_id, "+
			"version_id, version_count, created_at, changed_at, created_by, changed_by) "+
			"VALUES (?, ?, ?, ?, 0, 0, ?, ?, ?, ?)",
			item.ClassID, first.Name, first.DeploymentStateID, first.IncidentStateID, item.CreatedAt, item.CreatedAt,
			item.CreatedBy, item.CreatedBy)
		if err != nil {
			return apperror.Internal(err)
		}

		if _, err := tx.exec(ctx, "UPDATE config_items SET number = ? WHERE id = ?", numberOf(id), id); err != nil {
			return apperror.Internal(err)
		}

		first.ItemID = id

		if err := addConfigItemVersion(ctx, tx, first, 0); err != nil {
			return err
		}

		stored, err = r.item(ctx, tx, id)

		return err
	})
	if err != nil {
		return nil, err
	}

	return stored, nil
}

// errOvertaken takes back a version whose item stands at another by now than the
// one it is based on.
var errOvertaken = errors.New("the item stands at another version")

func (r *ConfigItemRepository) AddVersion(
	ctx context.Context,
	version *model.ConfigItemVersion,
	basedOn uint,
) (bool, error) {
	err := r.withTx(ctx, func(tx base) error {
		if _, err := r.item(ctx, tx, version.ItemID); err != nil {
			return err
		}

		return addConfigItemVersion(ctx, tx, version, basedOn)
	})
	if errors.Is(err, errOvertaken) {
		return false, nil
	}

	return err == nil, err
}

// addConfigItemVersion writes a version and carries what it says onto its item.
// Which one the item stands at is asked by the statement that moves it on: of
// two written at once, the second waits there for the first and finds the item
// moved on.
func addConfigItemVersion(ctx context.Context, tx base, version *model.ConfigItemVersion, basedOn uint) error {
	data, err := json.Marshal(version.Data)
	if err != nil {
		return apperror.Internal(err)
	}

	id, err := tx.insert(ctx, "INSERT INTO config_item_versions (item_id, definition_id, name, deployment_state_id, "+
		"incident_state_id, data, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		version.ItemID, version.DefinitionID, version.Name, version.DeploymentStateID, version.IncidentStateID,
		string(data), version.CreatedAt, version.CreatedBy)
	if err != nil {
		return apperror.Internal(err)
	}

	query := "UPDATE config_items SET name = ?, deployment_state_id = ?, incident_state_id = ?, " +
		"version_id = ?, version_count = version_count + 1, changed_at = ?, changed_by = ? WHERE id = ?"
	args := []any{version.Name, version.DeploymentStateID, version.IncidentStateID, id, version.CreatedAt,
		version.CreatedBy, version.ItemID}

	if basedOn != 0 {
		query, args = query+" AND version_id = ?", append(args, basedOn)
	}

	moved, err := tx.exec(ctx, query, args...)
	if err != nil {
		return apperror.Internal(err)
	}

	if moved == 0 {
		return errOvertaken
	}

	return nil
}

func (r *ConfigItemRepository) Delete(ctx context.Context, id uint) error {
	return r.withTx(ctx, func(tx base) error {
		if _, err := r.item(ctx, tx, id); err != nil {
			return err
		}

		if err := deleteLinksOf(ctx, tx, model.LinkConfigItem, id); err != nil {
			return err
		}

		if _, err := tx.exec(ctx, "DELETE FROM config_item_versions WHERE item_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if _, err := tx.exec(ctx, "DELETE FROM config_items WHERE id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		return nil
	})
}
