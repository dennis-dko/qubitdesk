package memory

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// OrganisationRepository keeps organisations in memory, with the database's rule
// that a number is unique where it is given. How many contacts and tickets
// belong to one is whatever a test says with UseIn, for the reason the
// catalog's counts are.
type OrganisationRepository struct {
	items *store[model.Organisation]

	mu   sync.Mutex
	uses map[uint][2]int

	// contacts answers which organisations a contact belongs to, for a listing of those;
	// without it a contact belongs to none - see ContactRepository.KnowOrganisations.
	contacts *ContactRepository
}

// NewOrganisationRepository creates an empty organisation repository.
func NewOrganisationRepository() *OrganisationRepository {
	return &OrganisationRepository{items: newStore[model.Organisation]("organisation"), uses: map[uint][2]int{}}
}

var _ repository.OrganisationRepository = (*OrganisationRepository)(nil)

// UseIn makes the organisation with this id look as if contacts and tickets
// belonged to it.
func (r *OrganisationRepository) UseIn(id uint, contacts, tickets int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.uses[id] = [2]int{contacts, tickets}
}

func (r *OrganisationRepository) List(
	_ context.Context,
	filter repository.CustomerFilter,
) ([]*model.Organisation, uint, error) {
	var theirs []uint

	if filter.ContactID != nil && r.contacts != nil {
		if contact, err := r.contacts.items.get(*filter.ContactID); err == nil {
			theirs = contact.OrganisationIDs
		}
	}

	matching := slices.DeleteFunc(r.items.all(), func(o *model.Organisation) bool {
		return (filter.ValidOnly && !o.Valid) || (len(filter.IDs) > 0 && !slices.Contains(filter.IDs, o.ID)) ||
			(filter.ContactID != nil && !slices.Contains(theirs, o.ID)) ||
			!saysEvery(filter.Words, organisationTexts(o, filter.NamesOnly)...)
	})

	if err := inOrder(matching, filter, organisationOrders, func(o *model.Organisation) string { return o.Name }); err != nil {
		return nil, 0, err
	}

	return page(matching, filter.Page, filter.Limit), uint(len(matching)), nil
}

func (r *OrganisationRepository) Names(_ context.Context, ids []uint) (map[uint]string, error) {
	names := map[uint]string{}

	for _, organisation := range r.items.all() {
		if slices.Contains(ids, organisation.ID) {
			names[organisation.ID] = organisation.Name
		}
	}

	return names, nil
}

func (r *OrganisationRepository) GetByID(_ context.Context, id uint) (*model.Organisation, error) {
	return r.items.get(id)
}

func (r *OrganisationRepository) Save(_ context.Context, organisation *model.Organisation) (*model.Organisation, error) {
	if r.numberTaken(organisation) {
		return nil, organisationNumberTaken(organisation.Number)
	}

	if err := r.domainTaken(organisation); err != nil {
		return nil, err
	}

	kept := *organisation
	kept.Domains = slices.Clone(organisation.Domains)
	kept.Fields, kept.FieldChanges = withFieldChanges(nil, organisation.FieldChanges), nil

	return r.items.add(&kept, func(o *model.Organisation, id uint) { o.ID = id }), nil
}

func (r *OrganisationRepository) Update(_ context.Context, organisation *model.Organisation) (*model.Organisation, error) {
	if r.numberTaken(organisation) {
		return nil, organisationNumberTaken(organisation.Number)
	}

	if err := r.domainTaken(organisation); err != nil {
		return nil, err
	}

	stored, err := r.items.get(organisation.ID)
	if err != nil {
		return nil, err
	}

	kept := *organisation
	kept.Domains = slices.Clone(organisation.Domains)
	kept.Fields, kept.FieldChanges = withFieldChanges(stored.Fields, organisation.FieldChanges), nil

	return r.items.update(organisation.ID, &kept)
}

func (r *OrganisationRepository) Delete(_ context.Context, id uint) error {
	return r.items.delete(id)
}

func (r *OrganisationRepository) CountUses(_ context.Context, id uint) (int, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.uses[id][0], r.uses[id][1], nil
}

func (r *OrganisationRepository) DomainsOffered(_ context.Context) (map[string]uint, error) {
	owners := map[string]uint{}

	for _, organisation := range r.items.all() {
		if !organisation.Valid {
			continue
		}

		for _, domain := range organisation.Domains {
			owners[domain] = organisation.ID
		}
	}

	return owners, nil
}

// domainTaken refuses a domain another organisation names, as the database's
// unique index does.
func (r *OrganisationRepository) domainTaken(organisation *model.Organisation) error {
	for _, other := range r.items.all() {
		if other.ID == organisation.ID {
			continue
		}

		for _, domain := range organisation.Domains {
			if slices.Contains(other.Domains, domain) {
				return apperror.Conflictf("the domain %q belongs to %q already", domain, other.Name).
					WithCode("organisationDomainTaken", domain, other.Name)
			}
		}
	}

	return nil
}

func (r *OrganisationRepository) numberTaken(organisation *model.Organisation) bool {
	if organisation.Number == "" {
		return false
	}

	return slices.ContainsFunc(r.items.all(), func(other *model.Organisation) bool {
		return other.ID != organisation.ID && other.Number == organisation.Number
	})
}

func organisationNumberTaken(number string) error {
	return apperror.Conflictf("an organisation numbered %q already exists", number).
		WithCode("organisationNumberTaken", number)
}

// ContactRepository keeps contacts in memory, with the database's rule that an
// address is unique where it is given. How many tickets are for one is whatever
// a test says with UseInTickets.
type ContactRepository struct {
	items *store[model.Contact]

	mu      sync.Mutex
	tickets map[uint]int

	// users answers which role a linked account holds, for
	// CountLinkedWithRole; without it none holds any - see KnowAccounts.
	users *UserRepository

	// organisations answers what a contact's organisations say, for a listing that
	// looks for it; without it they say nothing - see KnowOrganisations.
	organisations *OrganisationRepository
}

// NewContactRepository creates an empty contact repository.
func NewContactRepository() *ContactRepository {
	return &ContactRepository{items: newStore[model.Contact]("contact"), tickets: map[uint]int{}}
}

var _ repository.ContactRepository = (*ContactRepository)(nil)

// KnowAccounts lets the repository say which roles the accounts contacts sign
// in with hold, as the database answers it by joining the two tables.
func (r *ContactRepository) KnowAccounts(users *UserRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.users = users
}

// KnowOrganisations lets the repository find contacts by what the organisations they
// belong to say, and the organisations be found by who belongs to them, as the database
// answers both by joining the tables.
func (r *ContactRepository) KnowOrganisations(organisations *OrganisationRepository) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.organisations = organisations
	organisations.contacts = r
}

// ForgetAccount takes the account off the contact that signs in with it, which
// is what the erasure of an account does to the contacts table.
func (r *ContactRepository) ForgetAccount(userID uint) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, contact := range r.items.all() {
		if contact.UserID != nil && *contact.UserID == userID {
			contact.UserID = nil
			_, _ = r.items.update(contact.ID, contact)
		}
	}
}

// UseInTickets makes the contact with this id look as if count tickets were for it.
func (r *ContactRepository) UseInTickets(id uint, count int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.tickets[id] = count
}

func (r *ContactRepository) List(_ context.Context, filter repository.CustomerFilter) ([]*model.Contact, uint, error) {
	matching := slices.DeleteFunc(r.items.all(), func(c *model.Contact) bool {
		theirs := r.organisationsOf(c)

		return (filter.ValidOnly && !c.Valid) || (len(filter.IDs) > 0 && !slices.Contains(filter.IDs, c.ID)) ||
			(len(filter.OrganisationIDs) > 0 && !slices.ContainsFunc(filter.OrganisationIDs, func(id uint) bool {
				return slices.Contains(c.OrganisationIDs, id)
			})) ||
			(len(filter.OrganisationWords) > 0 && !slices.ContainsFunc(theirs, func(o *model.Organisation) bool {
				return saysEvery(filter.OrganisationWords, organisationTexts(o, false)...)
			})) ||
			!saysEvery(filter.Words, contactTexts(c, theirs, filter.NamesOnly)...)
	})

	if err := inOrder(matching, filter, contactOrders, func(c *model.Contact) string { return c.Name }); err != nil {
		return nil, 0, err
	}

	return page(matching, filter.Page, filter.Limit), uint(len(matching)), nil
}

// organisationsOf are the organisations a contact belongs to, of those the repository
// knows.
func (r *ContactRepository) organisationsOf(contact *model.Contact) []*model.Organisation {
	r.mu.Lock()
	organisations := r.organisations
	r.mu.Unlock()

	if organisations == nil {
		return nil
	}

	return slices.DeleteFunc(organisations.items.all(), func(o *model.Organisation) bool {
		return !slices.Contains(contact.OrganisationIDs, o.ID)
	})
}

func (r *ContactRepository) GetByID(_ context.Context, id uint) (*model.Contact, error) {
	return r.items.get(id)
}

func (r *ContactRepository) GetByUserID(_ context.Context, userID uint) (*model.Contact, error) {
	for _, contact := range r.items.all() {
		if contact.UserID != nil && *contact.UserID == userID {
			return contact, nil
		}
	}

	return nil, apperror.NotFound("contact", strconv.FormatUint(uint64(userID), 10))
}

func (r *ContactRepository) GetByAccountID(_ context.Context, accountID uint) (*model.Contact, error) {
	for _, contact := range r.items.all() {
		if contact.AccountID != nil && *contact.AccountID == accountID {
			return contact, nil
		}
	}

	return nil, apperror.NotFound("contact", strconv.FormatUint(uint64(accountID), 10))
}

func (r *ContactRepository) GetByEmail(_ context.Context, email string) (*model.Contact, error) {
	for _, contact := range r.items.all() {
		if slices.ContainsFunc(contact.Addresses(), func(address string) bool { return strings.EqualFold(address, email) }) {
			return contact, nil
		}
	}

	return nil, apperror.NotFound("contact", email)
}

func (r *ContactRepository) Save(_ context.Context, contact *model.Contact) (*model.Contact, error) {
	if taken := r.emailTaken(contact); taken != "" {
		return nil, contactEmailTaken(taken)
	}

	saved := *contact
	saved.OtherEmails = slices.Clone(contact.OtherEmails)
	saved.OrganisationIDs = withPrimary(contact)
	saved.UserID = nil
	saved.Fields, saved.FieldChanges = withFieldChanges(nil, contact.FieldChanges), nil

	return r.items.add(&saved, func(c *model.Contact, id uint) { c.ID = id }), nil
}

// Update leaves the account where it was, as the database's statement does.
func (r *ContactRepository) Update(_ context.Context, contact *model.Contact) (*model.Contact, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if taken := r.emailTaken(contact); taken != "" {
		return nil, contactEmailTaken(taken)
	}

	stored, err := r.items.get(contact.ID)
	if err != nil {
		return nil, err
	}

	updated := *contact
	updated.OtherEmails = slices.Clone(contact.OtherEmails)
	updated.OrganisationIDs = withPrimary(contact)
	updated.UserID = stored.UserID
	updated.Fields, updated.FieldChanges = withFieldChanges(stored.Fields, contact.FieldChanges), nil

	return r.items.update(contact.ID, &updated)
}

func (r *ContactRepository) LinkAccount(_ context.Context, contactID, userID uint) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// An update matching no row is not an error, as in the database.
	contact, err := r.items.get(contactID)
	if apperror.KindOf(err) == apperror.KindNotFound || (err == nil && contact.UserID != nil) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	contact.UserID = &userID
	_, err = r.items.update(contactID, contact)

	return err == nil, err
}

func (r *ContactRepository) CountLinkedWithRole(ctx context.Context, roleID uint) (int, error) {
	r.mu.Lock()
	users := r.users
	r.mu.Unlock()

	count := 0

	for _, contact := range r.items.all() {
		if contact.UserID == nil || users == nil {
			continue
		}

		if user, err := users.GetByID(ctx, *contact.UserID); err == nil && user.HoldsAnyOf(map[uint]bool{roleID: true}) {
			count++
		}
	}

	return count, nil
}

func (r *ContactRepository) Delete(_ context.Context, id uint) error {
	if err := r.items.delete(id); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.tickets, id)

	return nil
}

func (r *ContactRepository) CountTickets(_ context.Context, id uint) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.tickets[id], nil
}

// withPrimary is every organisation the contact belongs to, its primary first
// and the others by id, as the database's repository reads them.
func withPrimary(contact *model.Contact) []uint {
	organisations := []uint{}
	if contact.OrganisationID != nil {
		organisations = append(organisations, *contact.OrganisationID)
	}

	others := slices.Clone(contact.OrganisationIDs)
	slices.Sort(others)

	for _, organisation := range others {
		if !slices.Contains(organisations, organisation) {
			organisations = append(organisations, organisation)
		}
	}

	return organisations
}

// emailTaken is the first of the contact's addresses another contact has, as
// the database's one index across every address refuses it, or "".
func (r *ContactRepository) emailTaken(contact *model.Contact) string {
	others := r.items.all()

	for _, address := range contact.Addresses() {
		if slices.ContainsFunc(others, func(other *model.Contact) bool {
			return other.ID != contact.ID && slices.Contains(other.Addresses(), address)
		}) {
			return address
		}
	}

	return ""
}

func contactEmailTaken(email string) error {
	return apperror.Conflictf("a contact with the address %q already exists", email).
		WithCode("contactEmailTaken", email)
}

// page is one page of a sorted listing, the first being 1.
func page[T any](items []*T, number, limit int) []*T {
	start := (max(number, 1) - 1) * limit
	if limit <= 0 || start >= len(items) {
		return []*T{}
	}

	return items[start:min(start+limit, len(items))]
}
