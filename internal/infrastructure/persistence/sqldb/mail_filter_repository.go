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

// MailFilterRepository keeps the mail filters in mail_filters, what each tests
// and gives a message in its data column.
type MailFilterRepository struct{ base }

// NewMailFilterRepository creates the repository for the given dialect.
func NewMailFilterRepository(db DB, dialect string) *MailFilterRepository {
	return &MailFilterRepository{base{db: db, dialect: dialect}}
}

var _ repository.MailFilterRepository = (*MailFilterRepository)(nil)

const mailFilterColumns = "id, name, comment, valid, invalid_for_now, stop_after_match, data"

// mailFilterData is how a filter's conditions and set are kept in its data
// column. Records are named by id, as a macro's steps name them, because a
// rename leaves an id standing.
type mailFilterData struct {
	Conditions []mailConditionData `json:"conditions"`
	Set        mailFilterSetData   `json:"set"`
}

type mailConditionData struct {
	Header  string `json:"header"`
	Pattern string `json:"pattern"`
	Address bool   `json:"address,omitempty"`
	Negate  bool   `json:"negate,omitempty"`
}

type mailFilterSetData struct {
	Ignore         bool  `json:"ignore,omitempty"`
	QueueID        *uint `json:"queueId,omitempty"`
	StateID        *uint `json:"stateId,omitempty"`
	PendingMinutes int   `json:"pendingMinutes,omitempty"`
	PriorityID     *uint `json:"priorityId,omitempty"`
	TypeID         *uint `json:"typeId,omitempty"`
	OwnerID        *uint `json:"ownerId,omitempty"`
	ResponsibleID  *uint `json:"responsibleId,omitempty"`
	ContactID      *uint `json:"contactId,omitempty"`
	OrganisationID *uint `json:"organisationId,omitempty"`
	ServiceLevelID *uint `json:"serviceLevelId,omitempty"`
}

func (r *MailFilterRepository) List(ctx context.Context) ([]*model.MailFilter, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+mailFilterColumns+" FROM mail_filters ORDER BY id")
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	filters := make([]*model.MailFilter, 0)

	for rows.Next() {
		filter, scanErr := scanMailFilter(rows)
		if scanErr != nil {
			return nil, apperror.Internal(scanErr)
		}

		filters = append(filters, filter)
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return filters, nil
}

func (r *MailFilterRepository) GetByID(ctx context.Context, id uint) (*model.MailFilter, error) {
	filter, err := scanMailFilter(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+mailFilterColumns+" FROM mail_filters WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("mailfilter", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	return filter, nil
}

func (r *MailFilterRepository) Save(ctx context.Context, filter *model.MailFilter) (*model.MailFilter, error) {
	data, err := encodeMailFilterData(filter)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	id, err := r.insert(ctx,
		"INSERT INTO mail_filters (name, comment, valid, invalid_for_now, stop_after_match, data) VALUES (?, ?, ?, ?, ?, ?)",
		filter.Name, filter.Comment, filter.Valid, filter.InvalidForNow, filter.StopAfterMatch, data)
	if err != nil {
		return nil, translateMailFilterErr(err, filter.Name)
	}

	return r.GetByID(ctx, id)
}

func (r *MailFilterRepository) Update(ctx context.Context, filter *model.MailFilter) (*model.MailFilter, error) {
	data, err := encodeMailFilterData(filter)
	if err != nil {
		return nil, apperror.Internal(err)
	}

	found, err := r.update(ctx, "mail_filters",
		"UPDATE mail_filters SET name = ?, comment = ?, valid = ?, invalid_for_now = ?, stop_after_match = ?, data = ? WHERE id = ?",
		filter.ID,
		filter.Name, filter.Comment, filter.Valid, filter.InvalidForNow, filter.StopAfterMatch, data, filter.ID)
	if err != nil {
		return nil, translateMailFilterErr(err, filter.Name)
	}

	if !found {
		return nil, apperror.NotFound("mailfilter", strconv.FormatUint(uint64(filter.ID), 10))
	}

	return r.GetByID(ctx, filter.ID)
}

func (r *MailFilterRepository) Delete(ctx context.Context, id uint) error {
	affected, err := r.exec(ctx, "DELETE FROM mail_filters WHERE id = ?", id)
	if err != nil {
		return apperror.Internal(err)
	}

	if affected == 0 {
		return apperror.NotFound("mailfilter", strconv.FormatUint(uint64(id), 10))
	}

	return nil
}

func scanMailFilter(row interface{ Scan(dest ...any) error }) (*model.MailFilter, error) {
	var (
		filter model.MailFilter
		data   string
	)

	if err := row.Scan(&filter.ID, &filter.Name, &filter.Comment, &filter.Valid, &filter.InvalidForNow, &filter.StopAfterMatch,
		&data); err != nil {
		return nil, err
	}

	var kept mailFilterData
	if err := json.Unmarshal([]byte(data), &kept); err != nil {
		return nil, err
	}

	filter.Conditions = make([]model.MailCondition, 0, len(kept.Conditions))
	for _, c := range kept.Conditions {
		filter.Conditions = append(filter.Conditions, model.MailCondition{
			Header: c.Header, Pattern: c.Pattern, Address: c.Address, Negate: c.Negate,
		})
	}

	set := kept.Set
	filter.Set = model.MailFilterSet{
		Ignore: set.Ignore, QueueID: set.QueueID, StateID: set.StateID, PendingMinutes: set.PendingMinutes,
		PriorityID: set.PriorityID, TypeID: set.TypeID, OwnerID: set.OwnerID, ResponsibleID: set.ResponsibleID,
		ContactID: set.ContactID, OrganisationID: set.OrganisationID, ServiceLevelID: set.ServiceLevelID,
	}

	return &filter, nil
}

// encodeMailFilterData is a filter's conditions and set as they are kept.
func encodeMailFilterData(filter *model.MailFilter) (string, error) {
	kept := mailFilterData{Conditions: make([]mailConditionData, 0, len(filter.Conditions))}

	for _, c := range filter.Conditions {
		kept.Conditions = append(kept.Conditions, mailConditionData{
			Header: c.Header, Pattern: c.Pattern, Address: c.Address, Negate: c.Negate,
		})
	}

	set := filter.Set
	kept.Set = mailFilterSetData{
		Ignore: set.Ignore, QueueID: set.QueueID, StateID: set.StateID, PendingMinutes: set.PendingMinutes,
		PriorityID: set.PriorityID, TypeID: set.TypeID, OwnerID: set.OwnerID, ResponsibleID: set.ResponsibleID,
		ContactID: set.ContactID, OrganisationID: set.OrganisationID, ServiceLevelID: set.ServiceLevelID,
	}

	data, err := json.Marshal(kept)

	return string(data), err
}

func translateMailFilterErr(err error, name string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a mail filter named %q already exists", name).
			WithCode("mailFilterNameTaken", name)
	}

	return apperror.Internal(err)
}
