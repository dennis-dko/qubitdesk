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

const organisationColumns = "id, name, number, address, url, note, valid, created_at"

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
			"INSERT INTO organisations (name, number, address, url, note, valid, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			organisation.Name, nullableText(organisation.Number), organisation.Address, organisation.URL,
			organisation.Note, organisation.Valid, organisation.CreatedAt)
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
			"UPDATE organisations SET name = ?, number = ?, address = ?, url = ?, note = ?, valid = ? WHERE id = ?",
			organisation.ID,
			organisation.Name, nullableText(organisation.Number), organisation.Address, organisation.URL,
			organisation.Note, organisation.Valid, organisation.ID)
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
		r.rebind("SELECT COUNT(*) FROM contacts WHERE organisation_id = ?"), id).Scan(&contacts); err != nil {
		return 0, 0, apperror.Internal(err)
	}

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM tickets WHERE organisation_id = ?"), id).Scan(&tickets); err != nil {
		return 0, 0, apperror.Internal(err)
	}

	return contacts, tickets, nil
}

// ContactRepository stores the people tickets come from.
type ContactRepository struct {
	base
}

// NewContactRepository creates a contact repository for the given dialect.
func NewContactRepository(db DB, dialect string) *ContactRepository {
	return &ContactRepository{base{db: db, dialect: dialect}}
}

var _ repository.ContactRepository = (*ContactRepository)(nil)

const contactColumns = "id, organisation_id, title, first_name, last_name, name, email, phone, mobile, fax, " +
	"street, postal_code, city, country, note, valid, user_id, sees_organisation, created_at"

func (r *ContactRepository) List(ctx context.Context, filter repository.CustomerFilter) ([]*model.Contact, uint, error) {
	where, args := customerConditions(filter, "(LOWER(name) LIKE ? ESCAPE '!' OR "+
		"id IN (SELECT contact_id FROM contact_emails WHERE email LIKE ? ESCAPE '!'))")

	if filter.OrganisationID != nil {
		where += " AND organisation_id = ?"
		args = append(args, *filter.OrganisationID)
	}

	var total uint

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM contacts WHERE "+where), args...).Scan(&total); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	args = append(args, filter.Limit, (max(filter.Page, 1)-1)*filter.Limit)

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT "+contactColumns+" FROM contacts WHERE "+where+" ORDER BY name, id LIMIT ? OFFSET ?"), args...)
	if err != nil {
		return nil, 0, apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	contacts := make([]*model.Contact, 0)

	for rows.Next() {
		contact, scanErr := scanContact(rows)
		if scanErr != nil {
			return nil, 0, apperror.Internal(scanErr)
		}

		contacts = append(contacts, contact)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, apperror.Internal(err)
	}

	if err := r.readEmails(ctx, contacts...); err != nil {
		return nil, 0, err
	}

	return contacts, total, nil
}

func (r *ContactRepository) GetByID(ctx context.Context, id uint) (*model.Contact, error) {
	contact, err := scanContact(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+contactColumns+" FROM contacts WHERE id = ?"), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("contact", strconv.FormatUint(uint64(id), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if contact.Fields, err = fieldValues(ctx, r.base, model.FieldOnContact, id); err != nil {
		return nil, err
	}

	if err := r.readEmails(ctx, contact); err != nil {
		return nil, err
	}

	return contact, nil
}

func (r *ContactRepository) GetByUserID(ctx context.Context, userID uint) (*model.Contact, error) {
	contact, err := scanContact(r.db.QueryRowContext(ctx,
		r.rebind("SELECT "+contactColumns+" FROM contacts WHERE user_id = ?"), userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("contact", strconv.FormatUint(uint64(userID), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if err := r.readEmails(ctx, contact); err != nil {
		return nil, err
	}

	return contact, nil
}

func (r *ContactRepository) GetByEmail(ctx context.Context, email string) (*model.Contact, error) {
	contact, err := scanContact(r.db.QueryRowContext(ctx, r.rebind("SELECT "+contactColumns+" FROM contacts "+
		"WHERE id IN (SELECT contact_id FROM contact_emails WHERE email = LOWER(?)) ORDER BY id LIMIT 1"), email))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("contact", email)
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if err := r.readEmails(ctx, contact); err != nil {
		return nil, err
	}

	return contact, nil
}

// Save stores a new contact with the values of its dynamic fields, in one
// transaction.
func (r *ContactRepository) Save(ctx context.Context, contact *model.Contact) (*model.Contact, error) {
	var id uint

	err := r.withTx(ctx, func(tx base) error {
		var insertErr error

		id, insertErr = tx.insert(ctx,
			"INSERT INTO contacts (organisation_id, title, first_name, last_name, name, email, phone, mobile, fax, "+
				"street, postal_code, city, country, note, valid, sees_organisation, created_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			contact.OrganisationID, contact.Title, contact.FirstName, contact.LastName, contact.Name,
			nullableText(contact.Email), contact.Phone, contact.Mobile, contact.Fax,
			contact.Street, contact.PostalCode, contact.City, contact.Country, contact.Note,
			contact.Valid, contact.SeesOrganisation, contact.CreatedAt)
		if insertErr != nil {
			return translateContactErr(insertErr, contact.Email)
		}

		if err := writeEmails(ctx, tx, id, contact); err != nil {
			return err
		}

		return writeFieldChanges(ctx, tx, id, contact.FieldChanges)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, id)
}

// Update stores a contact and the values of its dynamic fields as they are
// now, in one transaction.
func (r *ContactRepository) Update(ctx context.Context, contact *model.Contact) (*model.Contact, error) {
	err := r.withTx(ctx, func(tx base) error {
		found, updateErr := tx.update(ctx, "contacts",
			"UPDATE contacts SET organisation_id = ?, title = ?, first_name = ?, last_name = ?, name = ?, "+
				"email = ?, phone = ?, mobile = ?, fax = ?, street = ?, postal_code = ?, city = ?, country = ?, "+
				"note = ?, valid = ?, sees_organisation = ? WHERE id = ?",
			contact.ID,
			contact.OrganisationID, contact.Title, contact.FirstName, contact.LastName, contact.Name,
			nullableText(contact.Email), contact.Phone, contact.Mobile, contact.Fax,
			contact.Street, contact.PostalCode, contact.City, contact.Country, contact.Note,
			contact.Valid, contact.SeesOrganisation, contact.ID)
		if updateErr != nil {
			return translateContactErr(updateErr, contact.Email)
		}

		if !found {
			return apperror.NotFound("contact", strconv.FormatUint(uint64(contact.ID), 10))
		}

		if err := writeEmails(ctx, tx, contact.ID, contact); err != nil {
			return err
		}

		return writeFieldChanges(ctx, tx, contact.ID, contact.FieldChanges)
	})
	if err != nil {
		return nil, err
	}

	return r.GetByID(ctx, contact.ID)
}

func (r *ContactRepository) LinkAccount(ctx context.Context, contactID, userID uint) (bool, error) {
	linked, err := r.exec(ctx, "UPDATE contacts SET user_id = ? WHERE id = ? AND user_id IS NULL", userID, contactID)
	if err != nil {
		return false, apperror.Internal(err)
	}

	return linked > 0, nil
}

func (r *ContactRepository) CountLinkedWithRole(ctx context.Context, roleID uint) (int, error) {
	var accounts int

	if err := r.db.QueryRowContext(ctx, r.rebind(
		"SELECT COUNT(DISTINCT c.id) FROM contacts c JOIN user_roles u ON u.user_id = c.user_id WHERE u.role_id = ?"),
		roleID).Scan(&accounts); err != nil {
		return 0, apperror.Internal(err)
	}

	return accounts, nil
}

func (r *ContactRepository) Delete(ctx context.Context, id uint) error {
	return r.withTx(ctx, func(tx base) error {
		if _, err := tx.exec(ctx, "UPDATE tickets SET contact_id = NULL WHERE contact_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		if err := deleteFieldValues(ctx, tx, model.FieldOnContact, id); err != nil {
			return err
		}

		if _, err := tx.exec(ctx, "DELETE FROM contact_emails WHERE contact_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		affected, err := tx.exec(ctx, "DELETE FROM contacts WHERE id = ?", id)
		if err != nil {
			return apperror.Internal(err)
		}

		if affected == 0 {
			return apperror.NotFound("contact", strconv.FormatUint(uint64(id), 10))
		}

		return nil
	})
}

func (r *ContactRepository) CountTickets(ctx context.Context, id uint) (int, error) {
	var tickets int

	if err := r.db.QueryRowContext(ctx,
		r.rebind("SELECT COUNT(*) FROM tickets WHERE contact_id = ?"), id).Scan(&tickets); err != nil {
		return 0, apperror.Internal(err)
	}

	return tickets, nil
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

// readEmails fills in the other addresses of the contacts, in one read for all
// of them; the contact's own, at position 0, is the one contacts.email holds.
func (r *ContactRepository) readEmails(ctx context.Context, contacts ...*model.Contact) error {
	if len(contacts) == 0 {
		return nil
	}

	byID := make(map[uint]*model.Contact, len(contacts))
	ids := make([]any, 0, len(contacts))

	for _, contact := range contacts {
		contact.OtherEmails = []string{}
		byID[contact.ID] = contact
		ids = append(ids, contact.ID)
	}

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT contact_id, email FROM contact_emails WHERE position > 0 AND contact_id IN ("+
			placeholders(len(ids))+") ORDER BY contact_id, position"), ids...)
	if err != nil {
		return apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			id    uint
			email string
		)

		if err := rows.Scan(&id, &email); err != nil {
			return apperror.Internal(err)
		}

		byID[id].OtherEmails = append(byID[id].OtherEmails, email)
	}

	if err := rows.Err(); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

// writeEmails replaces the addresses kept for a contact with every address it
// has now, its own first, in tx. The unique index across them refuses an
// address another contact has, which comes back as that contact's being taken.
func writeEmails(ctx context.Context, tx base, id uint, contact *model.Contact) error {
	if _, err := tx.exec(ctx, "DELETE FROM contact_emails WHERE contact_id = ?", id); err != nil {
		return apperror.Internal(err)
	}

	position := 0

	if contact.Email == "" {
		position = 1
	}

	for _, email := range contact.Addresses() {
		if _, err := tx.exec(ctx,
			"INSERT INTO contact_emails (contact_id, position, email) VALUES (?, ?, ?)", id, position, email); err != nil {
			return translateContactErr(err, email)
		}

		position++
	}

	return nil
}

func scanOrganisation(row scanner) (*model.Organisation, error) {
	var (
		organisation model.Organisation
		number       sql.NullString
		created      dateTime
	)

	err := row.Scan(&organisation.ID, &organisation.Name, &number, &organisation.Address, &organisation.URL,
		&organisation.Note, &organisation.Valid, &created)
	if err != nil {
		return nil, err
	}

	organisation.Number = number.String
	organisation.CreatedAt = created.Time

	return &organisation, nil
}

func scanContact(row scanner) (*model.Contact, error) {
	var (
		contact              model.Contact
		organisation, userID sql.NullInt64
		email                sql.NullString
		created              dateTime
	)

	err := row.Scan(&contact.ID, &organisation, &contact.Title, &contact.FirstName, &contact.LastName,
		&contact.Name, &email, &contact.Phone, &contact.Mobile, &contact.Fax,
		&contact.Street, &contact.PostalCode, &contact.City, &contact.Country, &contact.Note,
		&contact.Valid, &userID, &contact.SeesOrganisation, &created)
	if err != nil {
		return nil, err
	}

	contact.OrganisationID = optionalID(organisation)
	contact.Email = email.String
	contact.UserID = optionalID(userID)
	contact.CreatedAt = created.Time

	return &contact, nil
}

// nullableText stores an empty value as NULL, for the columns that are unique
// where they are given: every database counts two empty strings as the same
// value and two NULLs as different.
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

func translateContactErr(err error, email string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a contact with the address %q already exists", email).
			WithCode("contactEmailTaken", email)
	}

	return apperror.Internal(err)
}
