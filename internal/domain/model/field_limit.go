package model

import "strings"

// The lengths the database columns actually are.
//
// They are here, and enforced before a write, because SQLite does not enforce
// them and the servers do. A name longer than its column is stored without
// complaint on a developer's SQLite file and rejected by PostgreSQL and MySQL
// with a driver error the caller reads as "the application is broken" - so the
// shape of the bug is a form that works everywhere it is tried and fails only
// where it matters.
//
// Each one matches a column in internal/infrastructure/persistence/migration.
// TEXT columns have no width, and the two limits for those are chosen rather
// than derived: a description is a description, and nothing good comes of one
// large enough to slow every page that lists it.
const (
	// MaxNameLength covers the names kept in a VARCHAR(255): an account's, a
	// queue's, an organisation's, a contact's - and a contact's first and last
	// name, which joined have to fit the contact's.
	MaxNameLength = 255

	// MaxEmailLength covers users.email, VARCHAR(255).
	MaxEmailLength = 255

	// MaxRoleNameLength covers roles.name, VARCHAR(64).
	MaxRoleNameLength = 64

	// MaxTokenLabelLength covers api_tokens.name, VARCHAR(120).
	MaxTokenLabelLength = 120
	// MaxOrganisationNumberLength covers organisations.number, VARCHAR(64).
	MaxOrganisationNumberLength = 64
	// MaxURLLength covers organisations.url, VARCHAR(255).
	MaxURLLength = 255
	// MaxDomainPatternLength covers organisation_domains.domain, VARCHAR(255): a
	// domain name's 253 characters and the "*." before it.
	MaxDomainPatternLength = 255
	// MaxOrganisationDomains is how many mail domains one organisation names.
	MaxOrganisationDomains = 25
	// MaxContactOrganisations is how many organisations one contact belongs to.
	MaxContactOrganisations = 25
	// MaxOtherEmails is how many addresses a contact has beside its own: six in
	// all, as the help desk QubitDesk follows keeps them, each in
	// contact_emails.email, VARCHAR(255).
	MaxOtherEmails = 5
	// MaxMailFilterConditions is how many conditions one mail filter tests.
	MaxMailFilterConditions = 20
	// MaxMailPatternLength bounds what one condition of a mail filter looks for:
	// an expression or an address.
	MaxMailPatternLength = 500
	// MaxMailHeaderNameLength bounds the name of the header a condition tests.
	MaxMailHeaderNameLength = 100
	// MaxPhoneLength covers contacts.phone, contacts.mobile and contacts.fax,
	// VARCHAR(64) each.
	MaxPhoneLength = 64
	// MaxPersonTitleLength covers contacts.title, VARCHAR(64).
	MaxPersonTitleLength = 64
	// MaxPlaceLength covers the street, the city and the country of contacts and
	// organisations, VARCHAR(255) each.
	MaxPlaceLength = 255
	// MaxPostalCodeLength covers contacts.postal_code and organisations.postal_code,
	// VARCHAR(32) each.
	MaxPostalCodeLength = 32
	// MaxCatalogNameLength covers the names of what tickets are sorted by:
	// ticket_states.name, ticket_priorities.name and ticket_types.name, each
	// VARCHAR(120).
	MaxCatalogNameLength = 120

	// MaxDescriptionLength bounds the TEXT columns that describe something - a
	// role, a queue, a service level. Chosen, not derived: long enough for what
	// anybody types to say what a thing is for, short enough that a listing stays
	// a listing.
	MaxDescriptionLength = 2000

	// MaxSignatureLength bounds a queue's signature: a few lines under an
	// answer, and the same ceiling as a description for the same reason.
	MaxSignatureLength = MaxDescriptionLength

	// MaxAutoReplyLength bounds a queue's receipt, a few sentences answering a
	// customer's message, for the same reason.
	MaxAutoReplyLength = MaxDescriptionLength

	// MaxMarkupLength bounds the markup a request sends for any formatted text,
	// whose words are held to the text's own bound besides. Chosen, not derived:
	// it leaves four characters of formatting for each one of the longest text
	// somebody keeps, an article of the knowledge base, and is read while a
	// request waits.
	MaxMarkupLength = 500000

	// MaxArticleLength bounds what an article in a ticket says. Chosen, not
	// derived: as much as one may that arrived by mail.
	MaxArticleLength = MaxMailText

	// MaxRejectionLength bounds what a queue tells the sender of an answer it
	// takes no more, for the same reason; VARCHAR(2000) holds it.
	MaxRejectionLength = MaxDescriptionLength
)

// What the installation may call itself.
//
// The settings table stores every one of these in a TEXT column, so nothing
// below is a column width - they are the numbers the form has always claimed. It
// claimed them alone: each field carries a maxlength and the API accepted
// anything, which makes a limit a suggestion to whoever uses the screen and no
// limit at all to whoever uses the endpoint. The banner and the title are read
// by everyone who opens the sign-in page, before there is a session, so an
// unbounded one is unbounded in the one response this application hands out
// freely.
//
// A test compares each of these against the maxlength in the markup, so the two
// cannot drift apart again.
const (
	// MaxTitleLength bounds what the header says.
	MaxTitleLength = 80

	// MaxTabTitleLength bounds what the browser tab says on its own.
	//
	// Shorter than the header's, because the tab is where the room actually runs
	// out: a browser gives a tab a couple of dozen characters before it cuts the
	// name off with an ellipsis, and somebody with six of these open has less
	// than that. A limit that let the full header name through would be a limit
	// that never fired on the one field where length is the whole problem.
	MaxTabTitleLength = 40

	// MaxBannerLength bounds the announcement above the application.
	MaxBannerLength = 300

	// MaxFooterTextLength and MaxLegalNoticeLength bound the two lines at the
	// bottom of every screen.
	MaxFooterTextLength  = 200
	MaxLegalNoticeLength = 200

	// MaxCompanyNameLength bounds the name beside the footer's link.
	MaxCompanyNameLength = 120

	// MaxCompanyURLLength bounds the address that link leads to: more than any
	// address somebody means, and a bound, which it had been nowhere - an
	// address of any length was stored and handed to every screen's footer.
	MaxCompanyURLLength = 2000

	// MaxScheduleLength bounds the directory synchronisation's schedule: far more
	// than any expression somebody means, a list of every minute of an hour
	// included, which a bound of 120 refused.
	MaxScheduleLength = 255
)

// TooLong reports whether a value exceeds a column, counting the way a database
// does.
//
// Runes rather than bytes, because a VARCHAR(255) holds 255 characters and a
// name in any language that needs more than one byte per letter would otherwise
// be refused at well under its real limit - which reads as the application
// disliking the alphabet.
func TooLong(value string, limit int) bool {
	return len([]rune(strings.TrimSpace(value))) > limit
}
