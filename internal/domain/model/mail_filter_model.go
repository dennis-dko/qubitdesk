package model

import (
	"cmp"
	"net/mail"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
)

// MailFilter decides what becomes of a message that arrives, before anything of
// it is written: which queue the ticket it opens lands in and how that ticket
// starts, or that the message is not taken in at all. Filters run in the order
// of their names, so that an installation orders them by naming them; every
// one still offered whose conditions all hold takes its turn, a later one's
// choice over an earlier one's, and one that stops after a match ends the run.
type MailFilter struct {
	ID      uint
	Name    string
	Comment string
	Valid   bool
	// InvalidForNow tells an entry that is not Valid withdrawn for a while from one
	// withdrawn for good; see Validity.
	InvalidForNow  bool
	StopAfterMatch bool

	// Conditions must all hold. A filter naming none would take every message,
	// so none is refused.
	Conditions []MailCondition

	Set MailFilterSet
}

// MailCondition tests a message: a header against a regular expression found
// anywhere in the header's value and whatever its case, or - with Address -
// every address the header names compared with one address exactly, because
// "anne@example.com" as an expression also finds "joanne@example.com.evil".
// Negate holds where the test does not, a header the message lacks included.
type MailCondition struct {
	Header  string
	Pattern string
	Address bool
	Negate  bool
}

// MailBodyHeader is the name a condition tests a message's text by.
const MailBodyHeader = "Body"

// MailFilterSet is what a filter gives a message whose conditions hold. Ignore
// leaves the message untaken; the rest decide the ticket it opens, an answer to
// a ticket being left as an answer is. A nil field leaves the choice where it
// was, and PendingMinutes is how long a waiting state waits from the moment the
// message arrives.
type MailFilterSet struct {
	Ignore         bool
	QueueID        *uint
	StateID        *uint
	PendingMinutes int
	PriorityID     *uint
	TypeID         *uint
	OwnerID        *uint
	ResponsibleID  *uint
	ContactID      *uint
	OrganisationID *uint
	ServiceLevelID *uint
}

// Empty reports whether the set gives a message nothing.
func (s MailFilterSet) Empty() bool {
	return !s.Ignore && s.QueueID == nil && s.StateID == nil && s.PriorityID == nil && s.TypeID == nil &&
		s.OwnerID == nil && s.ResponsibleID == nil && s.ContactID == nil && s.OrganisationID == nil &&
		s.ServiceLevelID == nil
}

// Over lays a later filter's set over this one: what it names is its, what it
// leaves alone stays, and an Ignore once given stays given.
func (s MailFilterSet) Over(later MailFilterSet) MailFilterSet {
	s.Ignore = s.Ignore || later.Ignore

	if later.StateID != nil {
		s.StateID, s.PendingMinutes = later.StateID, later.PendingMinutes
	}

	for _, field := range []struct{ to, from **uint }{
		{&s.QueueID, &later.QueueID}, {&s.PriorityID, &later.PriorityID}, {&s.TypeID, &later.TypeID},
		{&s.OwnerID, &later.OwnerID}, {&s.ResponsibleID, &later.ResponsibleID}, {&s.ContactID, &later.ContactID},
		{&s.OrganisationID, &later.OrganisationID}, {&s.ServiceLevelID, &later.ServiceLevelID},
	} {
		if *field.from != nil {
			*field.to = *field.from
		}
	}

	return s
}

// SortMailFilters puts filters in the order they run in: by name, case aside,
// so that every database runs them alike whatever it sorts names by, and by
// the name as written, then by id, where that leaves two side by side.
func SortMailFilters(filters []*MailFilter) {
	slices.SortStableFunc(filters, func(a, b *MailFilter) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			strings.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
}

// Matches reports whether every condition of the filter holds for the message.
func (f *MailFilter) Matches(message *InboundMail) bool {
	for _, condition := range f.Conditions {
		if !condition.Holds(message) {
			return false
		}
	}

	return len(f.Conditions) > 0
}

// Holds reports whether the condition holds for the message. A pattern that
// does not compile finds nothing, so that a filter saved before a rule became
// stricter takes nothing rather than everything.
func (c MailCondition) Holds(message *InboundMail) bool {
	values := message.headerValues(c.Header)

	found := false

	if c.Address {
		for _, value := range values {
			found = found || namesAddress(value, c.Pattern)
		}
	} else if pattern, err := regexp.Compile("(?i)" + c.Pattern); err == nil {
		for _, value := range values {
			found = found || pattern.MatchString(value)
		}
	} else {
		return false
	}

	return found != c.Negate
}

// headerValues is every value the message has for a header: its text for
// MailBodyHeader, and what its header said, decoded, for any other - or,
// where the message was put together without its header, what was read out
// of it.
func (m *InboundMail) headerValues(name string) []string {
	canonical := textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name))

	switch canonical {
	case MailBodyHeader:
		return []string{m.Body}
	case "Subject":
		return []string{m.Subject}
	}

	if values, kept := m.Header[canonical]; kept {
		return values
	}

	switch canonical {
	case "From":
		if m.From.Address != "" {
			return []string{m.From.String()}
		}
	case "To":
		return addressTexts(m.To)
	case "Cc":
		return addressTexts(m.Cc)
	}

	return nil
}

func addressTexts(addresses []MailAddress) []string {
	texts := make([]string, 0, len(addresses))
	for _, address := range addresses {
		texts = append(texts, address.String())
	}

	return texts
}

// namesAddress reports whether a header's value names the address, case
// aside: one of the addresses it lists, or the value itself where it lists
// none that can be read.
func namesAddress(value, address string) bool {
	listed, err := mail.ParseAddressList(value)
	if err != nil {
		return strings.EqualFold(strings.TrimSpace(value), address)
	}

	for _, each := range listed {
		if strings.EqualFold(each.Address, address) {
			return true
		}
	}

	return false
}
