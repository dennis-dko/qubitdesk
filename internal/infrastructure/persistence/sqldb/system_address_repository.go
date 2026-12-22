package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// SystemAddressRepository keeps the installation's own addresses in
// system_addresses.
type SystemAddressRepository struct{ base }

// NewSystemAddressRepository creates the repository for the given dialect.
func NewSystemAddressRepository(db DB, dialect string) *SystemAddressRepository {
	return &SystemAddressRepository{base{db: db, dialect: dialect}}
}

var _ repository.SystemAddressRepository = (*SystemAddressRepository)(nil)

const systemAddressColumns = "id, address, display_name, queue_id, comment, valid, invalid_for_now"

func scanSystemAddress(row interface{ Scan(dest ...any) error }) (*model.SystemAddress, error) {
	var (
		address model.SystemAddress
		queueID sql.NullInt64
	)

	if err := row.Scan(&address.ID, &address.Address, &address.DisplayName, &queueID, &address.Comment,
		&address.Valid, &address.InvalidForNow); err != nil {
		return nil, err
	}

	if queueID.Valid {
		id := uint(queueID.Int64)
		address.QueueID = &id
	}

	return &address, nil
}

func (r *SystemAddressRepository) GetAll(ctx context.Context) ([]*model.SystemAddress, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+systemAddressColumns+" FROM system_addresses ORDER BY address")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	addresses := make([]*model.SystemAddress, 0)

	for rows.Next() {
		address, scanErr := scanSystemAddress(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		addresses = append(addresses, address)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return addresses, nil
}

func (r *SystemAddressRepository) GetByID(ctx context.Context, id uint) (*model.SystemAddress, error) {
	address, err := scanSystemAddress(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+systemAddressColumns+" FROM system_addresses WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("systemaddress", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return address, nil
}

func (r *SystemAddressRepository) Save(ctx context.Context, address *model.SystemAddress) (*model.SystemAddress, error) {
	id, err := r.insert(ctx,
		"INSERT INTO system_addresses (address, display_name, queue_id, comment, valid, invalid_for_now) VALUES (?, ?, ?, ?, ?, ?)",
		address.Address, address.DisplayName, address.QueueID, address.Comment, address.Valid, address.InvalidForNow)
	if err != nil {
		return nil, translateSystemAddressErr(err, address.Address)
	}

	return r.GetByID(ctx, id)
}

func (r *SystemAddressRepository) Update(ctx context.Context, address *model.SystemAddress) (*model.SystemAddress, error) {
	found, err := r.update(ctx, "system_addresses",
		"UPDATE system_addresses SET address = ?, display_name = ?, queue_id = ?, comment = ?, valid = ?, invalid_for_now = ? WHERE id = ?",
		address.ID, address.Address, address.DisplayName, address.QueueID, address.Comment, address.Valid, address.InvalidForNow, address.ID)
	if err != nil {
		return nil, translateSystemAddressErr(err, address.Address)
	}

	if !found {
		return nil, apperror.NotFound("systemaddress", strconv.FormatUint(uint64(address.ID), 10))
	}

	return r.GetByID(ctx, address.ID)
}

func (r *SystemAddressRepository) Delete(ctx context.Context, id uint) error {
	affected, err := r.exec(ctx, "DELETE FROM system_addresses WHERE id = ?", id)
	if err != nil {
		return apperror.Internal(err)
	}

	if affected == 0 {
		return apperror.NotFound("systemaddress", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func (r *SystemAddressRepository) CountForQueue(ctx context.Context, queueID uint) (int, error) {
	var count int

	if err := r.db.QueryRowContext(ctx, r.rebind("SELECT COUNT(*) FROM system_addresses WHERE queue_id = ?"),
		queueID).Scan(&count); err != nil {
		return 0, apperror.Internal(err)
	}

	return count, nil
}

func translateSystemAddressErr(err error, address string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("the system address %q exists already", address).
			WithCode("systemAddressTaken", address)
	}

	return apperror.Internal(err)
}
