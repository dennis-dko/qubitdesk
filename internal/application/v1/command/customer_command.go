package command

import "github.com/dennis-dko/qubitdesk/internal/domain/model"

// OrganisationCommand creates an organisation or changes one. Creating needs
// Name; changing leaves a nil field as it was. The number, the address's parts,
// the website and the note are emptied by sending them empty, since an empty
// value is a value they can hold, and the domains by sending none.
type OrganisationCommand struct {
	Name       *string
	Number     *string
	Street     *string
	PostalCode *string
	City       *string
	Country    *string
	URL        *string
	Note       *string
	Domains    *[]string
	Valid      *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity *model.Validity

	// Fields sets the dynamic fields it names, by name: the values each is to
	// hold, none to clear it. A field it does not name is left as it is.
	Fields map[string][]string

	// Version is the organisation as the change was made to it, as an article's is.
	Version string
}

// ContactCommand creates a contact or changes one. Creating needs a last name;
// changing leaves a nil field as it was. The primary organisation is the one
// field that has to be emptiable and cannot say so by being empty, so
// ClearOrganisation says it - and takes every organisation away with it.
type ContactCommand struct {
	Title     *string
	FirstName *string
	LastName  *string

	// Name is a name given whole, divided at its last space into a first and a
	// last name - what an older caller sends, and what a form asking for one name
	// has. FirstName and LastName say it more exactly and win where either is
	// sent.
	Name *string

	Email *string

	// OtherEmails replaces the addresses the person writes from beside Email;
	// an empty list takes them all away.
	OtherEmails *[]string

	Phone             *string
	Mobile            *string
	Fax               *string
	Street            *string
	PostalCode        *string
	City              *string
	Country           *string
	Note              *string
	OrganisationID    *uint
	ClearOrganisation bool

	// OrganisationIDs replaces every organisation the contact belongs to; the
	// primary stays where it is among them, and is otherwise the first.
	OrganisationIDs *[]uint

	Valid *bool
	// Validity sets the validity in all three states and wins over Valid,
	// which knows two.
	Validity         *model.Validity
	SeesOrganisation *bool

	// Fields sets the dynamic fields it names, as an organisation's does.
	Fields map[string][]string

	// Version is the contact as the change was made to it, as an article's is.
	Version string
}
