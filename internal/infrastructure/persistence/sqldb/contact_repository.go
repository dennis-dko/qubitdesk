package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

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
	"street, postal_code, city, country, note, valid, invalid_for_now, user_id, sees_organisation, created_at, " +
	"(SELECT MIN(u.id) FROM users u WHERE u.contact_id = contacts.id)"

func (r *ContactRepository) List(ctx context.Context, filter repository.CustomerFilter) ([]*model.Contact, uint, error) {
	where, args := customerConditions(filter, "(LOWER(name) LIKE ? ESCAPE '!' OR "+
		"id IN (SELECT contact_id FROM contact_emails WHERE email LIKE ? ESCAPE '!'))")

	if filter.OrganisationID != nil {
		where += " AND id IN (SELECT contact_id FROM contact_organisations WHERE organisation_id = ?)"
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

	if err := r.readOrganisations(ctx, contacts...); err != nil {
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

	if err := r.readOrganisations(ctx, contact); err != nil {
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

	if err := r.readOrganisations(ctx, contact); err != nil {
		return nil, err
	}

	return contact, nil
}

func (r *ContactRepository) GetByAccountID(ctx context.Context, accountID uint) (*model.Contact, error) {
	contact, err := scanContact(r.db.QueryRowContext(ctx, r.rebind("SELECT "+contactColumns+" FROM contacts "+
		"WHERE id = (SELECT contact_id FROM users WHERE id = ?)"), accountID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NotFound("contact", strconv.FormatUint(uint64(accountID), 10))
	}

	if err != nil {
		return nil, apperror.Internal(err)
	}

	if err := r.readEmails(ctx, contact); err != nil {
		return nil, err
	}

	if err := r.readOrganisations(ctx, contact); err != nil {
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

	if err := r.readOrganisations(ctx, contact); err != nil {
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
				"street, postal_code, city, country, note, valid, invalid_for_now, sees_organisation, created_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			contact.OrganisationID, contact.Title, contact.FirstName, contact.LastName, contact.Name,
			nullableText(contact.Email), contact.Phone, contact.Mobile, contact.Fax,
			contact.Street, contact.PostalCode, contact.City, contact.Country, contact.Note,
			contact.Valid, contact.InvalidForNow, contact.SeesOrganisation, contact.CreatedAt)
		if insertErr != nil {
			return translateContactErr(insertErr, contact.Email)
		}

		if err := writeEmails(ctx, tx, id, contact); err != nil {
			return err
		}

		if err := writeOrganisations(ctx, tx, id, contact); err != nil {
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
				"note = ?, valid = ?, invalid_for_now = ?, sees_organisation = ? WHERE id = ?",
			contact.ID,
			contact.OrganisationID, contact.Title, contact.FirstName, contact.LastName, contact.Name,
			nullableText(contact.Email), contact.Phone, contact.Mobile, contact.Fax,
			contact.Street, contact.PostalCode, contact.City, contact.Country, contact.Note,
			contact.Valid, contact.InvalidForNow, contact.SeesOrganisation, contact.ID)
		if updateErr != nil {
			return translateContactErr(updateErr, contact.Email)
		}

		if !found {
			return apperror.NotFound("contact", strconv.FormatUint(uint64(contact.ID), 10))
		}

		if err := writeEmails(ctx, tx, contact.ID, contact); err != nil {
			return err
		}

		if err := writeOrganisations(ctx, tx, contact.ID, contact); err != nil {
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

		if _, err := tx.exec(ctx, "DELETE FROM contact_organisations WHERE contact_id = ?", id); err != nil {
			return apperror.Internal(err)
		}

		// No key holds an account to the contact it hangs on, so the deletion
		// lets go of it here; the account is hung on another at its next change.
		if _, err := tx.exec(ctx, "UPDATE users SET contact_id = NULL WHERE contact_id = ?", id); err != nil {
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

// readOrganisations fills in every organisation the contacts belong to, in one
// read for all of them, each contact's primary first.
func (r *ContactRepository) readOrganisations(ctx context.Context, contacts ...*model.Contact) error {
	if len(contacts) == 0 {
		return nil
	}

	byID := make(map[uint]*model.Contact, len(contacts))
	ids := make([]any, 0, len(contacts))

	for _, contact := range contacts {
		contact.OrganisationIDs = []uint{}
		if contact.OrganisationID != nil {
			contact.OrganisationIDs = append(contact.OrganisationIDs, *contact.OrganisationID)
		}

		byID[contact.ID] = contact
		ids = append(ids, contact.ID)
	}

	rows, err := r.db.QueryContext(ctx, r.rebind(
		"SELECT contact_id, organisation_id FROM contact_organisations WHERE contact_id IN ("+
			placeholders(len(ids))+") ORDER BY contact_id, organisation_id"), ids...)
	if err != nil {
		return apperror.Internal(err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id, organisation uint

		if err := rows.Scan(&id, &organisation); err != nil {
			return apperror.Internal(err)
		}

		if contact := byID[id]; !slices.Contains(contact.OrganisationIDs, organisation) {
			contact.OrganisationIDs = append(contact.OrganisationIDs, organisation)
		}
	}

	if err := rows.Err(); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

// writeOrganisations replaces the organisations kept for a contact with every
// one it belongs to now, its primary among them, in tx.
func writeOrganisations(ctx context.Context, tx base, id uint, contact *model.Contact) error {
	if _, err := tx.exec(ctx, "DELETE FROM contact_organisations WHERE contact_id = ?", id); err != nil {
		return apperror.Internal(err)
	}

	organisations := slices.Clone(contact.OrganisationIDs)
	if contact.OrganisationID != nil && !slices.Contains(organisations, *contact.OrganisationID) {
		organisations = append(organisations, *contact.OrganisationID)
	}

	for _, organisation := range organisations {
		if _, err := tx.exec(ctx,
			"INSERT INTO contact_organisations (contact_id, organisation_id) VALUES (?, ?)", id, organisation); err != nil {
			return apperror.Internal(err)
		}
	}

	return nil
}

func scanContact(row scanner) (*model.Contact, error) {
	var (
		contact                       model.Contact
		organisation, userID, account sql.NullInt64
		email                         sql.NullString
		created                       dateTime
	)

	err := row.Scan(&contact.ID, &organisation, &contact.Title, &contact.FirstName, &contact.LastName,
		&contact.Name, &email, &contact.Phone, &contact.Mobile, &contact.Fax,
		&contact.Street, &contact.PostalCode, &contact.City, &contact.Country, &contact.Note,
		&contact.Valid, &contact.InvalidForNow, &userID, &contact.SeesOrganisation, &created, &account)
	if err != nil {
		return nil, err
	}

	contact.OrganisationID = optionalID(organisation)
	contact.Email = email.String
	contact.UserID = optionalID(userID)
	contact.AccountID = optionalID(account)
	contact.CreatedAt = created.Time

	return &contact, nil
}

func translateContactErr(err error, email string) error {
	if isUniqueViolation(err) {
		return apperror.Conflictf("a contact with the address %q already exists", email).
			WithCode("contactEmailTaken", email)
	}

	return apperror.Internal(err)
}

// hangOnAContact gives an account the contact it hangs on, in tx: the contact
// no account hangs on yet that has the account's address among its own - the
// same person, written down before they had an account - or else a new one
// under the account's name and address. Either way the contact follows the
// account. An address another contact has is left off a new one, as no two
// contacts share an address.
func hangOnAContact(ctx context.Context, tx base, account *model.User) error {
	email := strings.ToLower(strings.TrimSpace(account.Email))

	if email != "" {
		unclaimed, err := tx.ids(ctx, "SELECT contact_id FROM contact_emails WHERE email = ? "+
			"AND contact_id NOT IN (SELECT contact_id FROM users WHERE contact_id IS NOT NULL)", email)
		if err != nil {
			return err
		}

		if len(unclaimed) > 0 {
			if _, err := tx.exec(ctx, "UPDATE users SET contact_id = ? WHERE id = ?", unclaimed[0], account.ID); err != nil {
				return apperror.Internal(err)
			}

			return followTheAccount(ctx, tx, account)
		}

		claimed, err := tx.ids(ctx, "SELECT contact_id FROM contact_emails WHERE email = ?", email)
		if err != nil {
			return err
		}

		if len(claimed) > 0 {
			email = ""
		}
	}

	contact := &model.Contact{Email: email, Valid: true, CreatedAt: time.Now().UTC()}
	contact.Rename(account.Name)

	id, err := tx.insert(ctx,
		"INSERT INTO contacts (first_name, last_name, name, email, valid, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		contact.FirstName, contact.LastName, contact.Name, nullableText(contact.Email), true, contact.CreatedAt)
	if err != nil {
		return translateContactErr(err, contact.Email)
	}

	if err := writeEmails(ctx, tx, id, contact); err != nil {
		return err
	}

	if _, err := tx.exec(ctx, "UPDATE users SET contact_id = ? WHERE id = ?", id, account.ID); err != nil {
		return apperror.Internal(err)
	}

	return nil
}

// followTheAccount writes an account's name and address onto the contact it
// hangs on, in tx, and hangs it on one where it hangs on none: the account is
// the person as they sign in, and their contact keeps that as its own. The
// name is divided afresh only where it is another name - a contact whose parts
// somebody gave, Ana Maria and da Silva, keeps them while it is still called
// what the account is - and the address the account takes is no longer one of
// the contact's others.
func followTheAccount(ctx context.Context, tx base, account *model.User) error {
	hanging, err := tx.ids(ctx, "SELECT contact_id FROM users WHERE id = ? AND contact_id IS NOT NULL", account.ID)
	if err != nil {
		return err
	}

	if len(hanging) == 0 {
		return hangOnAContact(ctx, tx, account)
	}

	email := strings.ToLower(strings.TrimSpace(account.Email))

	var contact model.Contact

	contact.Rename(account.Name)

	if _, err := tx.exec(ctx, "UPDATE contacts SET first_name = ?, last_name = ?, name = ? WHERE id = ? AND name <> ?",
		contact.FirstName, contact.LastName, contact.Name, hanging[0], contact.Name); err != nil {
		return apperror.Internal(err)
	}

	if _, err := tx.exec(ctx, "UPDATE contacts SET email = ? WHERE id = ?", nullableText(email), hanging[0]); err != nil {
		return translateContactErr(err, email)
	}

	if _, err := tx.exec(ctx, "DELETE FROM contact_emails WHERE contact_id = ? AND (position = 0 OR email = ?)",
		hanging[0], email); err != nil {
		return apperror.Internal(err)
	}

	if email == "" {
		return nil
	}

	if _, err := tx.exec(ctx, "INSERT INTO contact_emails (contact_id, position, email) VALUES (?, 0, ?)",
		hanging[0], email); err != nil {
		return translateContactErr(err, email)
	}

	return nil
}
