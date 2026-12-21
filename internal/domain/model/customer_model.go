package model

import (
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

	Address string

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

	// OrganisationID is the company the contact belongs to, which a ticket for
	// the contact is for unless it says otherwise.
	OrganisationID *uint

	Name string

	// Email is unique where it is given: an arriving message finds its sender by
	// it, and an address that were two contacts would have no answer to whose.
	Email string

	Phone string
	Note  string

	// Valid means what it means for an organisation.
	Valid bool

	// UserID is the account the contact signs in to the portal with, made for
	// the contact when somebody keeping the customers gives them the portal; the
	// erasure of that account takes it off.
	UserID *uint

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

// Follows reports whether the portal shows the contact the ticket: one for
// them, or one for their organisation where they see its tickets.
func (c *Contact) Follows(ticket *Ticket) bool {
	if ticket.ContactID != nil && *ticket.ContactID == c.ID {
		return true
	}

	return c.SeesOrganisation && c.OrganisationID != nil && ticket.OrganisationID != nil &&
		*ticket.OrganisationID == *c.OrganisationID
}
