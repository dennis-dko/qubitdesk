package service

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/idna"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// CustomerService administers who tickets come from: the organisations and the
// contacts.
type CustomerService interface {
	ListOrganisations(ctx context.Context, filter CustomerListFilter) ([]*model.Organisation, uint, error)
	GetOrganisation(ctx context.Context, id uint) (*model.Organisation, error)
	CreateOrganisation(ctx context.Context, cmd command.OrganisationCommand) (*model.Organisation, error)
	UpdateOrganisation(ctx context.Context, id uint, cmd command.OrganisationCommand) (*model.Organisation, error)
	DeleteOrganisation(ctx context.Context, id uint) error

	ListContacts(ctx context.Context, filter CustomerListFilter) ([]*model.Contact, uint, error)
	OrganisationNames(ctx context.Context, contacts []*model.Contact) (map[uint]string, error)
	PortalAccounts(ctx context.Context, contacts []*model.Contact) (map[uint]bool, error)
	GetContact(ctx context.Context, id uint) (*model.Contact, error)
	CreateContact(ctx context.Context, cmd command.ContactCommand) (*model.Contact, error)
	UpdateContact(ctx context.Context, id uint, cmd command.ContactCommand) (*model.Contact, error)
	DeleteContact(ctx context.Context, id uint, confirmed bool) error

	// ContactFields and OrganisationFields are the values of a contact's and of
	// an organisation's dynamic fields by field name, as the API hands them out.
	ContactFields(ctx context.Context, contact *model.Contact) (map[string][]string, error)
	OrganisationFields(ctx context.Context, organisation *model.Organisation) (map[string][]string, error)

	// GivePortalAccess makes the contact an account to sign in to the portal
	// with, under the password given, or gives the account they have a new one;
	// either way it is an initial password, to be replaced at the first sign-in.
	GivePortalAccess(ctx context.Context, id uint, password string) (*model.Contact, error)

	// TakePortalAccess erases the account the contact signs in with.
	TakePortalAccess(ctx context.Context, id uint) error
}

// CustomerListFilter is what a listing of organisations or contacts asks for.
type CustomerListFilter struct {
	Search         string
	OrganisationID uint
	ValidOnly      bool
	Limit          int
	Page           int
}

// CustomerApplicationService is the CustomerService the application runs with.
//
// Customers are not narrowed by queue: a customer is the same customer whichever
// queue their ticket landed in, and an agent who could not look one up could not
// open a ticket for them.
//
// An organisation that contacts or tickets belong to is retired - made invalid -
// rather than deleted, as a ticket's state is. A contact is the person's data,
// and deleting one is allowed with its tickets kept and the contact taken off
// them, as an account goes and its tickets stay; when tickets are for it, the
// deletion has to be confirmed, and the refusal says how many.
type CustomerApplicationService struct {
	organisations repository.OrganisationRepository
	contacts      repository.ContactRepository
	now           func() time.Time

	// accounts are what a contact's portal account is made with and erased
	// with; nil keeps the contacts alone - see WithPortalAccounts.
	accounts *PortalAccounts

	// fields are the dynamic fields a contact and an organisation hold values
	// of; nil gives them none - see WithDynamicFields.
	fields repository.DynamicFieldRepository
}

// WithDynamicFields attaches the dynamic fields, so that a contact and an
// organisation are kept with their fields' values. Optional: without them
// they carry none, and a change naming one is refused.
func (s *CustomerApplicationService) WithDynamicFields(fields repository.DynamicFieldRepository) *CustomerApplicationService {
	s.fields = fields

	return s
}

// ContactFields are the values of a contact's dynamic fields by field name.
func (s *CustomerApplicationService) ContactFields(
	ctx context.Context,
	contact *model.Contact,
) (map[string][]string, error) {
	return namedFields(ctx, s.fields, model.FieldOnContact, contact.Fields)
}

// OrganisationFields are the values of an organisation's dynamic fields by
// field name.
func (s *CustomerApplicationService) OrganisationFields(
	ctx context.Context,
	organisation *model.Organisation,
) (map[string][]string, error) {
	return namedFields(ctx, s.fields, model.FieldOnOrganisation, organisation.Fields)
}

// NewCustomerApplicationService works on the two tables alone.
func NewCustomerApplicationService(
	organisations repository.OrganisationRepository,
	contacts repository.ContactRepository,
) *CustomerApplicationService {
	return &CustomerApplicationService{organisations: organisations, contacts: contacts, now: time.Now}
}

var _ CustomerService = (*CustomerApplicationService)(nil)

func (s *CustomerApplicationService) ListOrganisations(
	ctx context.Context,
	filter CustomerListFilter,
) ([]*model.Organisation, uint, error) {
	page, err := customerPage(filter)
	if err != nil {
		return nil, 0, err
	}

	return s.organisations.List(ctx, page)
}

func (s *CustomerApplicationService) GetOrganisation(ctx context.Context, id uint) (*model.Organisation, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.organisations.GetByID(ctx, id)
}

func (s *CustomerApplicationService) CreateOrganisation(
	ctx context.Context,
	cmd command.OrganisationCommand,
) (*model.Organisation, error) {
	if cmd.Name == nil {
		return nil, apperror.InvalidFields("name")
	}

	organisation := &model.Organisation{Valid: true, CreatedAt: s.now().UTC()}
	if err := applyOrganisation(organisation, cmd); err != nil {
		return nil, err
	}

	changed, err := changedFields(ctx, s.fields, model.FieldOnOrganisation, nil, cmd.Fields)
	if err != nil {
		return nil, err
	}

	organisation.FieldChanges = changesOf(changed)

	return s.organisations.Save(ctx, organisation)
}

func (s *CustomerApplicationService) UpdateOrganisation(
	ctx context.Context,
	id uint,
	cmd command.OrganisationCommand,
) (*model.Organisation, error) {
	organisation, err := s.GetOrganisation(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := applyOrganisation(organisation, cmd); err != nil {
		return nil, err
	}

	changed, err := changedFields(ctx, s.fields, model.FieldOnOrganisation, organisation.Fields, cmd.Fields)
	if err != nil {
		return nil, err
	}

	organisation.FieldChanges = changesOf(changed)

	return s.organisations.Update(ctx, organisation)
}

func (s *CustomerApplicationService) DeleteOrganisation(ctx context.Context, id uint) error {
	organisation, err := s.GetOrganisation(ctx, id)
	if err != nil {
		return err
	}

	contacts, tickets, err := s.organisations.CountUses(ctx, id)
	if err != nil {
		return err
	}

	if contacts > 0 || tickets > 0 {
		return apperror.Conflictf("%d contact(s) and %d ticket(s) belong to %q; make it invalid instead of deleting it",
			contacts, tickets, organisation.Name).WithCode("organisationInUse", organisation.Name, contacts, tickets)
	}

	return s.organisations.Delete(ctx, id)
}

func (s *CustomerApplicationService) ListContacts(
	ctx context.Context,
	filter CustomerListFilter,
) ([]*model.Contact, uint, error) {
	page, err := customerPage(filter)
	if err != nil {
		return nil, 0, err
	}

	return s.contacts.List(ctx, page)
}

func (s *CustomerApplicationService) GetContact(ctx context.Context, id uint) (*model.Contact, error) {
	if id == 0 {
		return nil, apperror.InvalidFields("id")
	}

	return s.contacts.GetByID(ctx, id)
}

// OrganisationNames are the names of every organisation the contacts belong
// to, so a contact says where it works by itself: a screen that read the
// organisations to name them got two hundred at most, and named a contact of
// the next one as working nowhere. One that is gone has none.
func (s *CustomerApplicationService) OrganisationNames(
	ctx context.Context,
	contacts []*model.Contact,
) (map[uint]string, error) {
	names := map[uint]string{}

	for _, contact := range contacts {
		for _, id := range primaryFirst(contact.OrganisationID, contact.OrganisationIDs) {
			if _, known := names[id]; known {
				continue
			}

			organisation, err := s.organisations.GetByID(ctx, id)
			if err != nil && apperror.KindOf(err) != apperror.KindNotFound {
				return nil, err
			}

			names[id] = ""
			if organisation != nil {
				names[id] = organisation.Name
			}
		}
	}

	return names, nil
}

func (s *CustomerApplicationService) CreateContact(ctx context.Context, cmd command.ContactCommand) (*model.Contact, error) {
	if cmd.Name == nil && cmd.FirstName == nil && cmd.LastName == nil {
		return nil, apperror.InvalidFields("lastName")
	}

	contact := &model.Contact{Valid: true, CreatedAt: s.now().UTC()}
	if err := s.applyContact(ctx, contact, cmd); err != nil {
		return nil, err
	}

	changed, err := changedFields(ctx, s.fields, model.FieldOnContact, nil, cmd.Fields)
	if err != nil {
		return nil, err
	}

	contact.FieldChanges = changesOf(changed)

	// A contact somebody added without saying which organisation, and without
	// saying none, belongs to the one its address is at.
	if contact.OrganisationID == nil && cmd.OrganisationID == nil && !cmd.ClearOrganisation {
		organisation, err := organisationOfAddress(ctx, s.organisations, contact.Email)
		if err != nil {
			return nil, err
		}

		contact.OrganisationID = organisation
	}

	return s.contacts.Save(ctx, contact)
}

func (s *CustomerApplicationService) UpdateContact(
	ctx context.Context,
	id uint,
	cmd command.ContactCommand,
) (*model.Contact, error) {
	contact, err := s.GetContact(ctx, id)
	if err != nil {
		return nil, err
	}

	was := *contact

	if err := s.applyContact(ctx, contact, cmd); err != nil {
		return nil, err
	}

	changed, err := changedFields(ctx, s.fields, model.FieldOnContact, contact.Fields, cmd.Fields)
	if err != nil {
		return nil, err
	}

	contact.FieldChanges = changesOf(changed)

	// An address that changes on a contact belonging nowhere finds its
	// organisation as a new contact's does; one whose organisation was just
	// taken away keeps having none, because somebody said so.
	if contact.Email != was.Email && was.OrganisationID == nil && contact.OrganisationID == nil {
		organisation, err := organisationOfAddress(ctx, s.organisations, contact.Email)
		if err != nil {
			return nil, err
		}

		contact.OrganisationID = organisation
	}

	account, err := s.accountInStep(ctx, &was, contact)
	if err != nil {
		return nil, err
	}

	updated, err := s.contacts.Update(ctx, contact)
	if err != nil {
		return nil, err
	}

	if account != nil {
		if err := s.accounts.Users.SetIdentity(ctx, account); err != nil {
			return nil, err
		}
	}

	return updated, nil
}

func (s *CustomerApplicationService) DeleteContact(ctx context.Context, id uint, confirmed bool) error {
	contact, err := s.GetContact(ctx, id)
	if err != nil {
		return err
	}

	tickets, err := s.contacts.CountTickets(ctx, id)
	if err != nil {
		return err
	}

	if tickets > 0 && !confirmed {
		return apperror.Conflictf("%d ticket(s) are for %q and would keep no contact; confirm to delete",
			tickets, contact.Name).WithCode("contactDeletionNeedsConfirming", contact.Name, tickets)
	}

	if err := s.eraseWithContact(ctx, contact); err != nil {
		return err
	}

	return s.contacts.Delete(ctx, id)
}

// applyOrganisation writes what cmd says onto organisation and refuses the result
// if any of it cannot be stored. The website is shown as a link, so only an http
// or https address is one: anything else - javascript:, data: - would be a link
// that runs what somebody typed.
func applyOrganisation(organisation *model.Organisation, cmd command.OrganisationCommand) error {
	for field, value := range map[*string]*string{
		&organisation.Name: cmd.Name, &organisation.Number: cmd.Number, &organisation.Street: cmd.Street,
		&organisation.PostalCode: cmd.PostalCode, &organisation.City: cmd.City, &organisation.Country: cmd.Country,
		&organisation.URL: cmd.URL, &organisation.Note: cmd.Note,
	} {
		if value != nil {
			*field = strings.TrimSpace(*value)
		}
	}

	if !applyValidity(&organisation.Valid, &organisation.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	var invalid []string

	if cmd.Domains != nil {
		domains, ok := domainPatterns(*cmd.Domains)
		if !ok {
			invalid = append(invalid, "domains")
		}

		organisation.Domains = domains
	}

	if organisation.Name == "" || model.TooLong(organisation.Name, model.MaxNameLength) {
		invalid = append(invalid, "name")
	}

	if model.TooLong(organisation.Number, model.MaxOrganisationNumberLength) {
		invalid = append(invalid, "number")
	}

	if model.TooLong(organisation.Street, model.MaxPlaceLength) {
		invalid = append(invalid, "street")
	}

	if model.TooLong(organisation.PostalCode, model.MaxPostalCodeLength) {
		invalid = append(invalid, "postalCode")
	}

	if model.TooLong(organisation.City, model.MaxPlaceLength) {
		invalid = append(invalid, "city")
	}

	if model.TooLong(organisation.Country, model.MaxPlaceLength) {
		invalid = append(invalid, "country")
	}

	if model.TooLong(organisation.URL, model.MaxURLLength) || (organisation.URL != "" && !webAddress(organisation.URL)) {
		invalid = append(invalid, "url")
	}

	if model.TooLong(organisation.Note, model.MaxDescriptionLength) {
		invalid = append(invalid, "note")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return nil
}

// organisationOfAddress is the organisation still offered whose domains take
// the address, or nil where none does - an address without a domain of two
// labels included.
func organisationOfAddress(
	ctx context.Context,
	organisations repository.OrganisationRepository,
	address string,
) (*uint, error) {
	domain, ok := asciiDomain(model.DomainOf(address))
	if !ok {
		return nil, nil
	}

	owners, err := organisations.DomainsOffered(ctx)
	if err != nil {
		return nil, err
	}

	id, found := model.OrganisationOfDomain(owners, domain)
	if !found {
		return nil, nil
	}

	return &id, nil
}

// domainPatterns are the domains an organisation is to be recognised by, as
// they are kept: each lower-cased and in its ASCII form, so that "Müller.de"
// takes the address a mail server writes as xn--mller-kva.de; each once, and in
// order. A domain behind "*." takes every domain below it. Not ok where one is
// not a domain name of at least two labels, or where there are more than an
// organisation names.
func domainPatterns(given []string) ([]string, bool) {
	patterns := make([]string, 0, len(given))

	for _, raw := range given {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		wildcard := strings.HasPrefix(raw, "*.")

		domain, ok := asciiDomain(strings.TrimPrefix(raw, "*."))
		if !ok {
			return nil, false
		}

		if wildcard {
			domain = "*." + domain
		}

		if !slices.Contains(patterns, domain) {
			patterns = append(patterns, domain)
		}
	}

	slices.Sort(patterns)

	return patterns, len(patterns) <= model.MaxOrganisationDomains
}

// asciiDomain is a domain name in the form a mail server writes it, or not ok
// where it is none: letters, digits and hyphens in labels of up to 63
// characters, at least two of them - a "*." in front of a single label would
// take a whole top-level domain.
func asciiDomain(domain string) (string, bool) {
	ascii, err := idna.Lookup.ToASCII(strings.ToLower(domain))
	if err != nil || len(ascii) > model.MaxDomainPatternLength-len("*.") {
		return "", false
	}

	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", false
	}

	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return "", false
		}
	}

	return ascii, true
}

// applyContact writes what cmd says onto contact and refuses the result if any of
// it cannot be stored. An organisation newly chosen has to exist and still be
// offered; one the contact already belongs to stays, retired or not.
func (s *CustomerApplicationService) applyContact(ctx context.Context, contact *model.Contact, cmd command.ContactCommand) error {
	for field, value := range map[*string]*string{
		&contact.Title: cmd.Title, &contact.Phone: cmd.Phone, &contact.Mobile: cmd.Mobile, &contact.Fax: cmd.Fax,
		&contact.Street: cmd.Street, &contact.PostalCode: cmd.PostalCode, &contact.City: cmd.City,
		&contact.Country: cmd.Country, &contact.Note: cmd.Note,
	} {
		if value != nil {
			*field = strings.TrimSpace(*value)
		}
	}

	// A refusal names the field the caller sent the name in.
	nameField := "lastName"

	switch {
	case cmd.FirstName != nil || cmd.LastName != nil:
		for field, value := range map[*string]*string{&contact.FirstName: cmd.FirstName, &contact.LastName: cmd.LastName} {
			if value != nil {
				*field = strings.Join(strings.Fields(*value), " ")
			}
		}

		contact.Name = model.FullName(contact.FirstName, contact.LastName)
	case cmd.Name != nil:
		contact.Rename(*cmd.Name)

		nameField = "name"
	}

	if cmd.Email != nil {
		contact.Email = normalizeEmail(*cmd.Email)
	}

	if cmd.OtherEmails != nil {
		contact.OtherEmails = *cmd.OtherEmails
	}

	// Whichever of the two was sent: an address the contact made its own is no
	// longer one of its others.
	contact.OtherEmails = otherEmails(contact.Email, contact.OtherEmails)

	if !applyValidity(&contact.Valid, &contact.InvalidForNow, cmd.Valid, cmd.Validity) {
		return apperror.InvalidFields("validity")
	}

	if cmd.SeesOrganisation != nil {
		contact.SeesOrganisation = *cmd.SeesOrganisation
	}

	var invalid []string

	// Each part is part of the name, so a name that fits fits both columns.
	switch {
	case contact.LastName == "":
		invalid = append(invalid, nameField)
	case model.TooLong(contact.Name, model.MaxNameLength) && nameField == "name":
		invalid = append(invalid, "name")
	case model.TooLong(contact.Name, model.MaxNameLength):
		invalid = append(invalid, "firstName", "lastName")
	}

	if model.TooLong(contact.Title, model.MaxPersonTitleLength) {
		invalid = append(invalid, "title")
	}

	// Its other addresses come after a contact's own, which a message to it is
	// written to; a contact made of others alone would be written to at none.
	if (contact.Email != "" && (!validEmail(contact.Email) || model.TooLong(contact.Email, model.MaxEmailLength))) ||
		(contact.Email == "" && len(contact.OtherEmails) > 0) {
		invalid = append(invalid, "email")
	}

	unusable := func(email string) bool { return !validEmail(email) || model.TooLong(email, model.MaxEmailLength) }

	if len(contact.OtherEmails) > model.MaxOtherEmails || slices.ContainsFunc(contact.OtherEmails, unusable) {
		invalid = append(invalid, "otherEmails")
	}

	if model.TooLong(contact.Phone, model.MaxPhoneLength) {
		invalid = append(invalid, "phone")
	}

	if model.TooLong(contact.Mobile, model.MaxPhoneLength) {
		invalid = append(invalid, "mobile")
	}

	if model.TooLong(contact.Fax, model.MaxPhoneLength) {
		invalid = append(invalid, "fax")
	}

	if model.TooLong(contact.Street, model.MaxPlaceLength) {
		invalid = append(invalid, "street")
	}

	if model.TooLong(contact.PostalCode, model.MaxPostalCodeLength) {
		invalid = append(invalid, "postalCode")
	}

	if model.TooLong(contact.City, model.MaxPlaceLength) {
		invalid = append(invalid, "city")
	}

	if model.TooLong(contact.Country, model.MaxPlaceLength) {
		invalid = append(invalid, "country")
	}

	if model.TooLong(contact.Note, model.MaxDescriptionLength) {
		invalid = append(invalid, "note")
	}

	if cmd.ClearOrganisation && cmd.OrganisationID != nil {
		invalid = append(invalid, "organisationId")
	}

	if cmd.OrganisationIDs != nil &&
		((cmd.ClearOrganisation && len(*cmd.OrganisationIDs) > 0) || len(*cmd.OrganisationIDs) > model.MaxContactOrganisations) {
		invalid = append(invalid, "organisationIds")
	}

	if len(invalid) > 0 {
		return apperror.InvalidFields(invalid...)
	}

	return s.applyOrganisations(ctx, contact, cmd)
}

// applyOrganisations writes what cmd says about the organisations a contact
// belongs to. One it belongs to already stays, retired or not; one newly
// chosen has to exist and still be offered. The primary is one of them
// whenever there is one, first among them, and the first of them where the
// one it was has gone.
func (s *CustomerApplicationService) applyOrganisations(
	ctx context.Context,
	contact *model.Contact,
	cmd command.ContactCommand,
) error {
	if cmd.ClearOrganisation {
		contact.OrganisationID, contact.OrganisationIDs = nil, []uint{}

		return nil
	}

	kept := slices.Clone(contact.OrganisationIDs)
	if contact.OrganisationID != nil && !slices.Contains(kept, *contact.OrganisationID) {
		kept = append(kept, *contact.OrganisationID)
	}

	if cmd.OrganisationIDs != nil {
		chosen := []uint{}

		for _, id := range *cmd.OrganisationIDs {
			if slices.Contains(chosen, id) {
				continue
			}

			if err := s.organisationChosen(ctx, id, kept, "organisationIds"); err != nil {
				return err
			}

			chosen = append(chosen, id)
		}

		contact.OrganisationIDs = chosen

		if contact.OrganisationID != nil && !slices.Contains(chosen, *contact.OrganisationID) {
			contact.OrganisationID = nil
		}
	}

	if cmd.OrganisationID != nil && (contact.OrganisationID == nil || *contact.OrganisationID != *cmd.OrganisationID) {
		if err := s.organisationChosen(ctx, *cmd.OrganisationID, kept, "organisationId"); err != nil {
			return err
		}

		id := *cmd.OrganisationID
		contact.OrganisationID = &id
	}

	if contact.OrganisationID == nil && len(contact.OrganisationIDs) > 0 {
		first := contact.OrganisationIDs[0]
		contact.OrganisationID = &first
	}

	contact.OrganisationIDs = primaryFirst(contact.OrganisationID, contact.OrganisationIDs)

	return nil
}

// organisationChosen checks an organisation a contact is to belong to: one it
// belongs to already, kept, stays whatever has become of it, and a new one has
// to exist - refused as the field it was sent in otherwise - and still be
// offered.
func (s *CustomerApplicationService) organisationChosen(ctx context.Context, id uint, kept []uint, field string) error {
	if slices.Contains(kept, id) {
		return nil
	}

	organisation, err := s.organisations.GetByID(ctx, id)
	if apperror.KindOf(err) == apperror.KindNotFound {
		return apperror.InvalidFields(field)
	}

	if err != nil {
		return err
	}

	if !organisation.Valid {
		return apperror.Conflictf("the organisation %q is no longer offered", organisation.Name).
			WithCode("organisationRetired", organisation.Name)
	}

	return nil
}

// primaryFirst is a contact's organisations with its primary first and the
// others after it by id, which is the order the repositories read them in.
func primaryFirst(primary *uint, organisations []uint) []uint {
	ordered := []uint{}
	if primary != nil {
		ordered = append(ordered, *primary)
	}

	others := slices.DeleteFunc(slices.Clone(organisations), func(id uint) bool {
		return primary != nil && id == *primary
	})
	slices.Sort(others)

	return append(ordered, slices.Compact(others)...)
}

// otherEmails are the addresses sent as a contact's others, each in the one
// spelling an address is kept in, without an empty one and without one the
// contact has already - its own or one listed before.
func otherEmails(own string, sent []string) []string {
	others := make([]string, 0, len(sent))

	for _, email := range sent {
		if email = normalizeEmail(email); email != "" && email != own && !slices.Contains(others, email) {
			others = append(others, email)
		}
	}

	return others
}

// customerPage is a listing's page as the repositories take it, the same bounds
// as a page of tickets.
func customerPage(filter CustomerListFilter) (repository.CustomerFilter, error) {
	if filter.Limit == 0 {
		filter.Limit = DefaultTicketPage
	}

	if filter.Limit < 0 || filter.Limit > MaxTicketPage {
		return repository.CustomerFilter{}, apperror.InvalidFields("limit")
	}

	if filter.Page < 0 {
		return repository.CustomerFilter{}, apperror.InvalidFields("page")
	}

	page := repository.CustomerFilter{
		Search: filter.Search, ValidOnly: filter.ValidOnly, Limit: filter.Limit, Page: filter.Page,
	}

	if filter.OrganisationID != 0 {
		id := filter.OrganisationID
		page.OrganisationID = &id
	}

	return page, nil
}

// webAddress reports whether a website is an http or https address, the only
// two a link may safely point at.
func webAddress(raw string) bool {
	parsed, err := url.Parse(raw)

	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
