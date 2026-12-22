package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// OrganisationRepository stores the companies tickets come from.
type OrganisationRepository struct {
	base
}

// NewOrganisationRepository creates an organisation repository for the given
// dialect.
func NewOrganisationRepository(db DB, dialect string) *OrganisationRepository {
	return &OrganisationRepository{base{db: db, dialect: dialect}}
}

var _ repository.OrganisationRepository = (*OrganisationRepository)(nil)

const organisationColumns = "id, name, number, street, postal_code, city, country, url, note, valid, invalid_for_now, created_at"

func (r *OrganisationRepository) List(
	ctx context.Context,
	filter repository.CustomerFilter,
) ([]*model.Organisation, uint, error) {
	where, args := customerConditions(filter, "(LOWER(name) LIKE ? ESCAPE '!' OR LOWER(number) LIKE ? ESCAPE '!')")

	var total uint

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM organisations WHERE "+where), args...).Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	args = append(args, filter.Limit, (max(filter.Page, 1)-1)*filter.Limit)

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+organisationColumns+" FROM organisations WHERE "+where+" ORDER BY name, id LIMIT ? OFFSET ?"), args...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	organisations := make([]*model.Organisation, 0)

	for rows.Next() {
		organisation, scanErr := scanOrganisation(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		organisations = append(organisations, organisation)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	if err := r.readDomains(ctx, organisations...); err != nil {
		return nil, 0, err
	}

	return organisations, total, nil
}

func (r *OrganisationRepository) GetByID(ctx context.Context, id uint) (*model.Organisation, error) {
	organisation, err := scanOrganisation(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+organisationColumns+" FROM organisations WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("organisation", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if err := r.readDomains(ctx, organisation); err != nil {
		return nil, err
	}

	if organisation.Fields, err = fieldValues(ctx, r.base, model.FieldOnOrganisation, id); err != nil {
		return nil, err
	}

	return organisation, nil
}

// Save stores a new organisation with its domains, in one transaction: an
// organisation whose domain was refused is not half kept without it.
func (r *OrganisationRepository) Save(ctx context.Context, organisation *model.Organisation) (*model.Organisation, error) {
	var id uint

	err := r.withTx(ctx, func(tx base) error {
		var insertErr error

		id, insertErr = tx.insert(ctx,
			"INSERT INTO organisations (name, number, street, postal_code, city, country, url, note, valid, invalid_for_now, created_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			organisation.Name, nullableText(organisation.Number),
			organisation.Street, organisation.PostalCode, organisation.City, organisation.Country, organisation.URL,
			organisation.Note, organisation.Valid, organisation.InvalidForNow, organisation.CreatedAt)
		if insertErr != nil {
			return translateOrganisationErr(insertErr, organisation.Number)
		}

		if err := writeDomains(ctx, tx, id, organisation.Domains); err != nil {
			return err
		}

		return writeFieldChanges(ctx, tx, id, organisation.FieldChanges)
	})
	if err != nil {
		return nil, r.namedOwner(ctx, err)
	}

	return r.GetByID(ctx, id)
}

// Update stores an organisation and its domains as they are now, in one
// transaction for the reason Save is one.
func (r *OrganisationRepository) Update(ctx context.Context, organisation *model.Organisation) (*model.Organisation, error) {
	err := r.withTx(ctx, func(tx base) error {
		found, updateErr := tx.update(ctx, "organisations",
			"UPDATE organisations SET name = ?, number = ?, street = ?, postal_code = ?, city = ?, country = ?, "+
				"url = ?, note = ?, valid = ?, invalid_for_now = ? WHERE id = ?",
			organisation.ID,
			organisation.Name, nullableText(organisation.Number),
			organisation.Street, organisation.PostalCode, organisation.City, organisation.Country, organisation.URL,
			organisation.Note, organisation.Valid, organisation.InvalidForNow, organisation.ID)
		if updateErr != nil {
			return translateOrganisationErr(updateErr, organisation.Number)
		}

		if !found {
			return apperror.NotFound("organisation", strconv.FormatUint(uint64(organisation.ID), 10))
		}

		if err := writeDomains(ctx, tx, organisation.ID, organisation.Domains); err != nil {
			return err
		}

		return writeFieldChanges(ctx, tx, organisation.ID, organisation.FieldChanges)
	})
	if err != nil {
		return nil, r.namedOwner(ctx, err)
	}

	return r.GetByID(ctx, organisation.ID)
}

// Delete removes an organisation with its domains and the values of its
// dynamic fields, which nothing else names.
func (r *OrganisationRepository) Delete(ctx context.Context, id uint) error {
	return r.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "DELETE FROM organisation_domains WHERE organisation_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if err := deleteFieldValues(ctx, tx, model.FieldOnOrganisation, id); err != nil {
			return err
		}

		affected, err := tx.exec(ctx, "DELETE FROM organisations WHERE id = ?", id)
		if err != nil {
			return apperror.Internal(err)
		}

		if affected == 0 {
			return apperror.NotFound("organisation", strconv.FormatUint(uint64(id), 10))
		}

		return nil
	})
}

func (r *OrganisationRepository) DomainsOffered(ctx context.Context) (map[string]uint, error) {
	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT d.domain, d.organisation_id FROM organisation_domains d "+
			"JOIN organisations o ON o.id = d.organisation_id WHERE o.valid = ?"), true)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	owners := map[string]uint{}

	for rows.Next() {
		var (
			domain string
			id     uint
		)

		if err := rows.Scan(&domain, &id); err != nil {
			return nil, apperror.Internal(err)
		}

		owners[domain] = id
	}

	if err := rows.Err(); err != nil {
		return nil, apperror.Internal(err)
	}

	return owners, nil
}

// readDomains fills in the domains of the organisations, in one read for all
// of them.
func (r *OrganisationRepository) readDomains(ctx context.Context, organisations ...*model.Organisation) error {
	if len(organisations) == 0 {
		return nil
	}

	byID := make(map[uint]*model.Organisation, len(organisations))
	ids := make([]any, 0, len(organisations))

	for _, organisation := range organisations {
		organisation.Domains = []string{}
		byID[organisation.ID] = organisation
		ids = append(ids, organisation.ID)
	}

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT organisation_id, domain FROM organisation_domains WHERE organisation_id IN ("+
			placeholders(len(ids))+") ORDER BY domain"), ids...)
	if err != nil {
		return apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			id     uint
			domain string
		)

		if err := rows.Scan(&id, &domain); err != nil {
			return apperror.Internal(err)
		}

		byID[id].Domains = append(byID[id].Domains, domain)
	}

	if err := rows.Err(); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

// domainTaken is a domain another organisation already names, refused inside
// a transaction that can no longer say whose it is.
type domainTaken struct{ domain string }

func (d domainTaken) Error() string { return "the domain " + d.domain + " is taken" }

// writeDomains replaces an organisation's domains with these, in tx.
func writeDomains(ctx context.Context, tx base, id uint, domains []string) error {
	if _, err := tx.exec(ctx, "DELETE FROM organisation_domains WHERE organisation_id = ?", id); err != nil {
		return apperror.Internal(err)
	}

	for _, domain := range domains {
		if _, err := tx.exec(ctx,
			"INSERT INTO organisation_domains (organisation_id, domain) VALUES (?, ?)", id, domain); err != nil {
			if isUniqueViolation(err) {
				return domainTaken{domain: domain}
			}

			return apperror.Internal(err)
		}
	}

	return nil
}

// namedOwner turns a domain refused for being taken into a refusal naming the
// organisation that has it, read once the transaction is over: PostgreSQL
// answers nothing more inside one a statement failed in.
func (r *OrganisationRepository) namedOwner(ctx context.Context, err error) error {
	var taken domainTaken
	if !errors.As(err, &taken) {
		return err
	}

	var owner string

	if readErr := r.db.QueryRowContext(ctx, r.rebind(
		"SELECT o.name FROM organisation_domains d JOIN organisations o ON o.id = d.organisation_id "+
			"WHERE d.domain = ?"), taken.domain).Scan(&owner); readErr != nil && !errors.Is(readErr, sql.ErrNoRows) {
		return apperror.Internal(readErr)
	}

	return organisationDomainTaken(taken.domain, owner)
}

func (r *OrganisationRepository) CountUses(ctx context.Context, id uint) (int, int, error) {
	var contacts, tickets int

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM contact_organisations WHERE organisation_id = ?"), id).Scan(&contacts); err != nil {
		return 0, 0, apperror.Internal(err)
	}

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM tickets WHERE organisation_id = ?"), id).Scan(&tickets); err != nil {
		return 0, 0, apperror.Internal(err)
	}

	return contacts, tickets, nil
}

// customerConditions is what a customer filter asks of the rows, whichever table:
// the search clause the caller names, given the words twice, and validity.
func customerConditions(filter repository.CustomerFilter, search string) (string, []any) {
	where := []string{"1 = 1"}

	var args []any

	if words := strings.TrimSpace(filter.Search); words != "" {
		pattern := "%" + strings.ToLower(likeLiteral(words)) + "%"
		where = append(where, search)
		args = append(args, pattern, pattern)
	}

	if filter.ValidOnly {
		where = append(where, "valid = ?")
		args = append(args, true)
	}

	return strings.Join(where, " AND "), args
}

func scanOrganisation(row scanner) (*model.Organisation, error) {
	var (
		organisation model.Organisation
		number       sql.NullString
		created      dateTime
	)

	err := row.Scan(&organisation.ID, &organisation.Name, &number,
		&organisation.Street, &organisation.PostalCode, &organisation.City, &organisation.Country, &organisation.URL,
		&organisation.Note, &organisation.Valid, &organisation.InvalidForNow, &created)
	if err != nil {
		return nil, err
	}

	organisation.Number = number.String
	organisation.CreatedAt = created.Time

	return &organisation, nil
}

// nullableText stores an empty value as NULL. For the columns that are unique
// where they are given, every database counts two empty strings as the same
// value and two NULLs as different; for the markup of a text nobody formatted,
// it is what every row written before there was any holds, and what MySQL makes
// of a text column added to a table.
func nullableText(value string) any {
	if value == "" {
		return nil
	}

	return value
}

func translateOrganisationErr(err error, number string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("an organisation numbered %q already exists", number).
			WithCode("organisationNumberTaken", number)
	}

	return apperror.Internal(err)
}

// organisationDomainTaken refuses a domain another organisation names.
func organisationDomainTaken(domain, owner string) error {
	return apperror.Conflictf("the domain %q belongs to %q already", domain, owner).
		WithCode("organisationDomainTaken", domain, owner)
}
