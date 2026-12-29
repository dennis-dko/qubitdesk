package model

import (
	"slices"
	"strings"
	"time"
)

// Organisation is a company tickets come from.
type Organisation struct {
	ID   uint
	Name string

	// Number is the organisation's customer number, unique where it is given and
	// empty where the installation keeps none.
	Number string

	// Street, PostalCode, City and Country are where the organisation is written
	// to, in the parts a contact's address has.
	Street     string
	PostalCode string
	City       string
	Country    string

	// URL is the organisation's website, shown as a link and therefore only ever
	// an http or https address.
	URL string

	Note string

	// Domains are the mail domains the organisation is recognised by: a new
	// contact whose address is at one of them belongs to it unless somebody
	// says otherwise. Each is a domain name in its ASCII form, or one behind
	// "*.", which takes every domain below it and not the domain itself. A
	// domain is one organisation's, or two would claim the same people.
	Domains []string

	// Valid says whether the organisation is offered for a ticket or a contact
	// from now on; one that is not keeps what it already has.
	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool

	CreatedAt time.Time

	// Fields and FieldChanges are the organisation's dynamic fields as a
	// ticket's are: read with it, and written with it in its transaction.
	Fields       map[uint][]string
	FieldChanges map[uint][]string
}

// DomainOf is the domain of an address, lower-cased, or "" for an address
// without one.
func DomainOf(address string) string {
	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return ""
	}

	return strings.ToLower(address[at+1:])
}

// OrganisationOfDomain finds the organisation whose domains take a domain,
// among owners, which maps each domain an organisation names to it: one naming
// the domain itself before one taking it by "*.", and of those the one nearest
// the domain, so a department naming its own subdomain is not outranked by its
// company.
func OrganisationOfDomain(owners map[string]uint, domain string) (uint, bool) {
	if id, named := owners[domain]; named {
		return id, true
	}

	for below := domain; ; {
		_, above, found := strings.Cut(below, ".")
		if !found {
			return 0, false
		}

		if id, taken := owners["*."+above]; taken {
			return id, true
		}

		below = above
	}
}

// Contact is a person tickets come from.
type Contact struct {
	ID uint

	// OrganisationID is the contact's primary organisation, which a ticket for
	// the contact is for unless it says otherwise.
	OrganisationID *uint

	// OrganisationIDs are every organisation the contact belongs to, the primary
	// first and among them whenever there is one: a person can work for several
	// companies, or for a company and its parent, as the help desk QubitDesk
	// follows keeps them.
	OrganisationIDs []uint

	// Title, FirstName and LastName are the person's name as a form asks for
	// it; the last name is the one a contact cannot be without. Name is the
	// first and the last joined, kept beside them because a listing sorts and
	// searches by it and every screen shows it - so whatever writes one of the
	// two parts writes Name with them, as Rename and the customer service do.
	Title     string
	FirstName string
	LastName  string
	Name      string

	// Email is unique where it is given: an arriving message finds its sender by
	// it, and an address that were two contacts would have no answer to whose.
	Email string

	// OtherEmails are the addresses the person writes from beside Email, at most
	// MaxOtherEmails of them, each unique among every contact's addresses as
	// Email is: a message from any of them finds the contact.
	OtherEmails []string

	Phone  string
	Mobile string
	Fax    string

	// Street, PostalCode, City and Country are where the person is written to.
	Street     string
	PostalCode string
	City       string
	Country    string

	Note string

	// Valid means what it means for an organisation.
	Valid bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow bool

	// UserID is the account the contact signs in to the portal with, made for
	// the contact when somebody keeping the customers gives them the portal; the
	// erasure of that account takes it off.
	UserID *uint

	// AccountID is the account that hangs on the contact, as every account
	// hangs on one: the person's record, which follows the name and the address
	// the account has. A portal account hangs on the contact it signs in as; an
	// account of the staff hangs on one without signing in to the portal as it.
	AccountID *uint

	// WorksHere says that an account of the contact's, either of the two above, holds
	// a role the agents use: whoever it is signs in to the staff side.
	WorksHere bool

	// SeesOrganisation lets the contact follow their organisation's tickets in
	// the portal as well as their own. Off unless somebody says otherwise: a
	// colleague's ticket is not news to everybody at the same company.
	SeesOrganisation bool

	CreatedAt time.Time

	// Fields and FieldChanges are the contact's dynamic fields as a ticket's
	// are: read with it, and written with it in its transaction.
	Fields       map[uint][]string
	FieldChanges map[uint][]string
}

// Addresses are every address the contact is found by, Email first.
func (c *Contact) Addresses() []string {
	addresses := make([]string, 0, 1+len(c.OtherEmails))
	if c.Email != "" {
		addresses = append(addresses, c.Email)
	}

	return append(addresses, c.OtherEmails...)
}

// FullName is a person's name as every screen shows it: the first name, then
// the last, either of which may be absent.
func FullName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}

// SplitName divides a name given whole at its last space, so that Ada King
// Lovelace is Ada King and Lovelace. A name without a space is a last name
// alone: the last name is the one a contact cannot be without, and an address
// standing in for somebody's name has no first name in it.
func SplitName(whole string) (first, last string) {
	whole = strings.Join(strings.Fields(whole), " ")

	at := strings.LastIndexByte(whole, ' ')
	if at < 0 {
		return "", whole
	}

	return whole[:at], whole[at+1:]
}

// Rename gives the contact a name given whole, divided as SplitName divides
// it.
func (c *Contact) Rename(whole string) {
	c.FirstName, c.LastName = SplitName(whole)
	c.Name = FullName(c.FirstName, c.LastName)
}

// Follows reports whether the portal shows the contact the ticket: one for
// them, or one for any of their organisations where they see their tickets.
func (c *Contact) Follows(ticket *Ticket) bool {
	if ticket.ContactID != nil && *ticket.ContactID == c.ID {
		return true
	}

	return c.SeesOrganisation && ticket.OrganisationID != nil && slices.Contains(c.OrganisationIDs, *ticket.OrganisationID)
}
