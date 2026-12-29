package repository

import (
	"context"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// OrganisationRepository keeps the companies tickets come from.
type OrganisationRepository interface {
	// List answers one page of the organisations a filter allows, in the order it
	// says, and how many it allows altogether.
	List(ctx context.Context, filter CustomerFilter) ([]*model.Organisation, uint, error)

	GetByID(ctx context.Context, id uint) (*model.Organisation, error)

	// Names are the names of the organisations with these ids, by id; one that is
	// gone is missing.
	Names(ctx context.Context, ids []uint) (map[uint]string, error)

	Save(ctx context.Context, organisation *model.Organisation) (*model.Organisation, error)
	Update(ctx context.Context, organisation *model.Organisation) (*model.Organisation, error)
	Delete(ctx context.Context, id uint) error

	// CountUses reports how many contacts and how many tickets belong to the
	// organisation, so deleting one in use is refused rather than leaving them
	// pointing at nothing.
	CountUses(ctx context.Context, id uint) (contacts, tickets int, err error)

	// DomainsOffered maps every domain an organisation still offered names to
	// that organisation, for a new contact to be given the one its address is
	// at.
	DomainsOffered(ctx context.Context) (map[string]uint, error)
}

// ContactRepository keeps the people tickets come from.
type ContactRepository interface {
	// List answers one page of the contacts a filter allows, in the order it says,
	// and how many it allows altogether.
	List(ctx context.Context, filter CustomerFilter) ([]*model.Contact, uint, error)

	GetByID(ctx context.Context, id uint) (*model.Contact, error)

	// GetByUserID is the contact that signs in to the portal with the account,
	// not found where none does.
	GetByUserID(ctx context.Context, userID uint) (*model.Contact, error)
	// GetByAccountID is the contact the account hangs on, as every account
	// hangs on one; not found where it hangs on none yet.
	GetByAccountID(ctx context.Context, accountID uint) (*model.Contact, error)

	// GetByEmail finds the contact an address belongs to, case aside - who a
	// message that arrived came from; not found where nobody has it.
	GetByEmail(ctx context.Context, email string) (*model.Contact, error)

	Save(ctx context.Context, contact *model.Contact) (*model.Contact, error)

	// Update writes what a contact says about the person; it leaves the
	// account alone, which only LinkAccount sets and the erasure takes off.
	Update(ctx context.Context, contact *model.Contact) (*model.Contact, error)

	// LinkAccount makes the account the one the contact signs in to the portal
	// with, while the contact has none; false where it already had one by then.
	LinkAccount(ctx context.Context, contactID, userID uint) (bool, error)

	// CountLinkedWithRole reports how many accounts that contacts sign in with
	// hold the role.
	CountLinkedWithRole(ctx context.Context, roleID uint) (int, error)

	// Delete removes the contact and takes it off the tickets it is on rather
	// than taking them along, in one transaction: a ticket is the organisation's
	// record, as it stays when an account goes.
	Delete(ctx context.Context, id uint) error

	// CountTickets reports how many tickets are for the contact.
	CountTickets(ctx context.Context, id uint) (int, error)
}

// CustomerFilter says which organisations or contacts a listing allows, in what
// order, and which page of them.
type CustomerFilter struct {
	// Words narrow the listing to what says every one of them, case aside and not
	// all in the same place, an asterisk in one standing for whatever is said there.
	// An organisation says its name, its number, its website and its address; a
	// contact its title, its name, every address it writes from, its telephones,
	// where it is written to, its note, and the name and the number of every
	// organisation it belongs to.
	Words []string

	// NamesOnly looks for the words in a name, a number and the addresses a contact
	// writes from alone, for whoever chooses an entry without the right to read the
	// rest: one found by a word in its note says that the note holds the word.
	NamesOnly bool

	// IDs narrow it to the entries of these ids, when given.
	IDs []uint

	// ContactID narrows a listing of organisations to those one contact belongs to;
	// OrganisationIDs narrow one of contacts to the people of any of some organisations,
	// and OrganisationWords to those of every organisation that says these words.
	ContactID         *uint
	OrganisationIDs   []uint
	OrganisationWords []string

	// ValidOnly leaves out what is no longer offered.
	ValidOnly bool

	Sort CustomerSort

	// Limit and Page choose the page: Limit entries, the first page being 1.
	Limit int
	Page  int
}

// CustomerSort orders a listing of organisations or of contacts, from the first letter
// unless it is descending.
type CustomerSort struct {
	By         CustomerSortKey
	Descending bool
}

// CustomerSortKey is what a listing of organisations or of contacts is ordered by.
type CustomerSortKey string

// What a listing can be ordered by: an organisation's number, a contact's parts, and what
// both have. By relevance, as a filter that names no order is, is by name, those whose
// name says every word looked for before those found by something else, for whoever types
// a name to choose one. A contact is ordered by its primary organisation; one that signs
// in to the portal, or works here as an agent, before one that does not; and by validity
// what is offered, then what is withdrawn for a while, then the rest. What has nothing
// there comes last whichever way the rest runs, and those alike in it by name and then by
// id.
const (
	CustomersByRelevance    CustomerSortKey = "relevance"
	CustomersByName         CustomerSortKey = "name"
	CustomersByNumber       CustomerSortKey = "number"
	CustomersByFirstName    CustomerSortKey = "firstName"
	CustomersByLastName     CustomerSortKey = "lastName"
	CustomersByEmail        CustomerSortKey = "email"
	CustomersByOrganisation CustomerSortKey = "organisation"
	CustomersByPortal       CustomerSortKey = "portal"
	CustomersByAgent        CustomerSortKey = "agent"
	CustomersByPhone        CustomerSortKey = "phone"
	CustomersByCountry      CustomerSortKey = "country"
	CustomersByCity         CustomerSortKey = "city"
	CustomersByStreet       CustomerSortKey = "street"
	CustomersByValidity     CustomerSortKey = "validity"
)

// OrganisationSortKeys are what a listing of organisations can be ordered by, first what
// it is ordered by where nobody says.
func OrganisationSortKeys() []CustomerSortKey {
	return []CustomerSortKey{
		CustomersByName, CustomersByRelevance, CustomersByNumber, CustomersByCountry, CustomersByCity,
		CustomersByStreet, CustomersByValidity,
	}
}

// ContactSortKeys are what a listing of contacts can be ordered by, first what it is
// ordered by where nobody says.
func ContactSortKeys() []CustomerSortKey {
	return []CustomerSortKey{
		CustomersByLastName, CustomersByRelevance, CustomersByName, CustomersByFirstName, CustomersByEmail,
		CustomersByOrganisation, CustomersByPortal, CustomersByAgent, CustomersByPhone, CustomersByCountry,
		CustomersByCity, CustomersByStreet, CustomersByValidity,
	}
}
