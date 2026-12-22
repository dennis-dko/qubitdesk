package rest

import (
	"time"

	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
)

// CustomerHandler serves who tickets come from, under /organisations and
// /contacts. Reading takes customers:read and changing customers:write; neither
// is narrowed by queue.
type CustomerHandler struct {
	customers service.CustomerService
	authz     *Authorizer

	// sessions ends the sessions of a contact's account given a new password,
	// for the reason a reset of any account's ends them.
	sessions *SessionEnder
}

// NewCustomerHandler creates the customer handler.
func NewCustomerHandler(customers service.CustomerService, authz *Authorizer) *CustomerHandler {
	return &CustomerHandler{customers: customers, authz: authz}
}

// WithSessionEnder gives the handler a way to end the sessions of a contact's
// account given a new password.
func (h *CustomerHandler) WithSessionEnder(sessions *SessionEnder) *CustomerHandler {
	h.sessions = sessions

	return h
}

// OrganisationResponse is an organisation as the API hands it out.
type OrganisationResponse struct {
	ID         uint     `json:"id"`
	Name       string   `json:"name"`
	Number     string   `json:"number"`
	Street     string   `json:"street"`
	PostalCode string   `json:"postalCode"`
	City       string   `json:"city"`
	Country    string   `json:"country"`
	URL        string   `json:"url"`
	Note       string   `json:"note"`
	Domains    []string `json:"domains"`
	Valid      bool     `json:"valid"`
	ValidityResponse
	CreatedAt time.Time `json:"createdAt"`

	// Fields are the values of its dynamic fields by field name, on an answer
	// about one organisation rather than a page of them.
	Fields map[string][]string `json:"fields,omitempty"`
}

// OrganisationRequest creates or changes an organisation; on a change an absent
// field is left as it was.
type OrganisationRequest struct {
	Name       *string   `json:"name"`
	Number     *string   `json:"number"`
	Street     *string   `json:"street"`
	PostalCode *string   `json:"postalCode"`
	City       *string   `json:"city"`
	Country    *string   `json:"country"`
	URL        *string   `json:"url"`
	Note       *string   `json:"note"`
	Domains    *[]string `json:"domains"`
	Valid      *bool     `json:"valid"`
	ValidityRequest

	// Fields sets the dynamic fields it names; one it does not name is left.
	Fields map[string][]string `json:"fields"`
}

// ContactOrganisation is an organisation a contact belongs to, named.
type ContactOrganisation struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// ContactResponse is a contact as the API hands it out, naming its organisations
// as well as numbering them - the primary as organisationId and
// organisationName, and every one, the primary first, as organisations.
// HasAccount says an account hangs on the contact, as every account hangs on
// one; HasPortalAccount that it is the contact's alone, signing in to the
// portal and nowhere else - an account of the staff's or the directory's is
// administered where accounts are. Neither says which account it is, which is
// the account's own business.
type ContactResponse struct {
	ID               uint                  `json:"id"`
	OrganisationID   *uint                 `json:"organisationId"`
	OrganisationName string                `json:"organisationName"`
	Organisations    []ContactOrganisation `json:"organisations"`
	Title            string                `json:"title"`
	FirstName        string                `json:"firstName"`
	LastName         string                `json:"lastName"`
	Name             string                `json:"name"`
	Email            string                `json:"email"`
	OtherEmails      []string              `json:"otherEmails"`
	Phone            string                `json:"phone"`
	Mobile           string                `json:"mobile"`
	Fax              string                `json:"fax"`
	Street           string                `json:"street"`
	PostalCode       string                `json:"postalCode"`
	City             string                `json:"city"`
	Country          string                `json:"country"`
	Note             string                `json:"note"`
	Valid            bool                  `json:"valid"`
	ValidityResponse
	HasAccount       bool      `json:"hasAccount"`
	HasPortalAccount bool      `json:"hasPortalAccount"`
	SeesOrganisation bool      `json:"seesOrganisation"`
	CreatedAt        time.Time `json:"createdAt"`

	// Fields are the values of its dynamic fields by field name, on an answer
	// about one contact rather than a page of them.
	Fields map[string][]string `json:"fields,omitempty"`
}

// ContactRequest creates or changes a contact; on a change an absent field is
// left as it was, and ClearOrganisation takes the organisation off, because an
// id sent as null cannot be told apart from one that was not sent. Name is a
// name sent whole, divided at its last space where neither part is sent.
type ContactRequest struct {
	Title             *string   `json:"title"`
	FirstName         *string   `json:"firstName"`
	LastName          *string   `json:"lastName"`
	Name              *string   `json:"name"`
	Email             *string   `json:"email"`
	OtherEmails       *[]string `json:"otherEmails"`
	Phone             *string   `json:"phone"`
	Mobile            *string   `json:"mobile"`
	Fax               *string   `json:"fax"`
	Street            *string   `json:"street"`
	PostalCode        *string   `json:"postalCode"`
	City              *string   `json:"city"`
	Country           *string   `json:"country"`
	Note              *string   `json:"note"`
	OrganisationID    *uint     `json:"organisationId"`
	ClearOrganisation bool      `json:"clearOrganisation"`
	OrganisationIDs   *[]uint   `json:"organisationIds"`
	Valid             *bool     `json:"valid"`
	ValidityRequest
	SeesOrganisation *bool `json:"seesOrganisation"`

	// Fields sets the dynamic fields it names; one it does not name is left.
	Fields map[string][]string `json:"fields"`
}

// PortalAccessRequest gives a contact the portal: the initial password the
// account is made with, or given anew.
type PortalAccessRequest struct {
	Password string `json:"password"`
}

func newOrganisationResponse(o *model.Organisation) OrganisationResponse {
	return OrganisationResponse{
		ID: o.ID, Name: o.Name, Number: o.Number,
		Street: o.Street, PostalCode: o.PostalCode, City: o.City, Country: o.Country, URL: o.URL, Note: o.Note,
		Domains: append([]string{}, o.Domains...), Valid: o.Valid, ValidityResponse: validityResponse(o.Valid, o.InvalidForNow), CreatedAt: o.CreatedAt,
	}
}

func newContactResponse(c *model.Contact, organisations map[uint]string, portal map[uint]bool) ContactResponse {
	named := make([]ContactOrganisation, 0, len(c.OrganisationIDs))
	for _, id := range c.OrganisationIDs {
		named = append(named, ContactOrganisation{ID: id, Name: organisations[id]})
	}

	return ContactResponse{
		ID: c.ID, OrganisationID: c.OrganisationID, OrganisationName: nameIn(organisations, c.OrganisationID),
		Organisations: named,
		Title:         c.Title, FirstName: c.FirstName, LastName: c.LastName, Name: c.Name, Email: c.Email,
		OtherEmails: append([]string{}, c.OtherEmails...), Phone: c.Phone, Mobile: c.Mobile, Fax: c.Fax,
		Street: c.Street, PostalCode: c.PostalCode, City: c.City, Country: c.Country, Note: c.Note,
		Valid: c.Valid, ValidityResponse: validityResponse(c.Valid, c.InvalidForNow), HasAccount: c.AccountID != nil || c.UserID != nil, HasPortalAccount: portal[c.ID],
		SeesOrganisation: c.SeesOrganisation, CreatedAt: c.CreatedAt,
	}
}

// contactResponse answers with one contact, naming its organisation, with its
// fields' values.
func (h *CustomerHandler) contactResponse(c *gofr.Context, contact *model.Contact) (any, error) {
	names, err := h.customers.OrganisationNames(c, []*model.Contact{contact})
	if err != nil {
		return nil, toHTTPError(err)
	}

	portal, err := h.customers.PortalAccounts(c, []*model.Contact{contact})
	if err != nil {
		return nil, toHTTPError(err)
	}

	fields, err := h.customers.ContactFields(c, contact)
	if err != nil {
		return nil, toHTTPError(err)
	}

	answer := newContactResponse(contact, names, portal)
	answer.Fields = fields

	return answer, nil
}

// organisationResponse answers with one organisation, with its fields' values.
func (h *CustomerHandler) organisationResponse(c *gofr.Context, organisation *model.Organisation) (any, error) {
	fields, err := h.customers.OrganisationFields(c, organisation)
	if err != nil {
		return nil, toHTTPError(err)
	}

	answer := newOrganisationResponse(organisation)
	answer.Fields = fields

	return answer, nil
}

// ListOrganisations handles GET /api/v1/organisations.
func (h *CustomerHandler) ListOrganisations(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	filter, err := customerListFilter(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	organisations, total, err := h.customers.ListOrganisations(c, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	page := listOf(organisations, newOrganisationResponse)
	page.TotalCount = total

	return page, nil
}

// GetOrganisation handles GET /api/v1/organisations/{id}.
func (h *CustomerHandler) GetOrganisation(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	organisation, err := h.customers.GetOrganisation(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.organisationResponse(c, organisation)
}

// CreateOrganisation handles POST /api/v1/organisations.
func (h *CustomerHandler) CreateOrganisation(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	var req OrganisationRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	organisation, err := h.customers.CreateOrganisation(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.organisationResponse(c, organisation)
}

// UpdateOrganisation handles PUT /api/v1/organisations/{id}.
func (h *CustomerHandler) UpdateOrganisation(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req OrganisationRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	organisation, err := h.customers.UpdateOrganisation(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.organisationResponse(c, organisation)
}

// DeleteOrganisation handles DELETE /api/v1/organisations/{id}.
func (h *CustomerHandler) DeleteOrganisation(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.customers.DeleteOrganisation(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// ListContacts handles GET /api/v1/contacts.
func (h *CustomerHandler) ListContacts(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	filter, err := customerListFilter(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	contacts, total, err := h.customers.ListContacts(c, filter)
	if err != nil {
		return nil, toHTTPError(err)
	}

	names, err := h.customers.OrganisationNames(c, contacts)
	if err != nil {
		return nil, toHTTPError(err)
	}

	portal, err := h.customers.PortalAccounts(c, contacts)
	if err != nil {
		return nil, toHTTPError(err)
	}

	page := listOf(contacts, func(contact *model.Contact) ContactResponse {
		return newContactResponse(contact, names, portal)
	})
	page.TotalCount = total

	return page, nil
}

// GetContact handles GET /api/v1/contacts/{id}.
func (h *CustomerHandler) GetContact(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	contact, err := h.customers.GetContact(c, id)
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.contactResponse(c, contact)
}

// CreateContact handles POST /api/v1/contacts.
func (h *CustomerHandler) CreateContact(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	var req ContactRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	contact, err := h.customers.CreateContact(c, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.contactResponse(c, contact)
}

// UpdateContact handles PUT /api/v1/contacts/{id}.
func (h *CustomerHandler) UpdateContact(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req ContactRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	contact, err := h.customers.UpdateContact(c, id, req.command())
	if err != nil {
		return nil, toHTTPError(err)
	}

	return h.contactResponse(c, contact)
}

// DeleteContact handles DELETE /api/v1/contacts/{id}. ?confirm=true says that
// whoever asked knows the tickets for the contact will keep no contact; without
// it a contact tickets are for is refused, with how many.
func (h *CustomerHandler) DeleteContact(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.customers.DeleteContact(c, id, boolParam(c, "confirm")); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// GivePortalAccess handles PUT /api/v1/contacts/{id}/portal-access: the contact
// is made an account to sign in to the portal with, under the password sent, or
// the account they have is given it - an initial password either way.
//
// customers:write, not users:write, because the account it makes is the
// contact's and can be nothing else: it holds the shipped customer role, and one
// that holds anything of the staff side is refused here.
func (h *CustomerHandler) GivePortalAccess(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	var req PortalAccessRequest
	if err := bind(c, &req); err != nil {
		return nil, toHTTPError(err)
	}

	contact, err := h.customers.GivePortalAccess(c, id, req.Password)
	if err != nil {
		return nil, toHTTPError(err)
	}

	// An account made a moment ago has none open; one given a new password may
	// have, on a device of whoever knew the old one.
	if contact.UserID != nil {
		h.sessions.after(c, *contact.UserID, "given a new password")
	}

	return h.contactResponse(c, contact)
}

// TakePortalAccess handles DELETE /api/v1/contacts/{id}/portal-access: the
// account the contact signs in with is erased, and the tickets stay theirs.
func (h *CustomerHandler) TakePortalAccess(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerWrite); err != nil {
		return nil, err
	}

	id, err := pathID(c)
	if err != nil {
		return nil, toHTTPError(err)
	}

	if err := h.customers.TakePortalAccess(c, id); err != nil {
		return nil, toHTTPError(err)
	}

	return map[string]string{"status": "deleted"}, nil
}

// customerListFilter reads what a listing of organisations or contacts asks for.
func customerListFilter(c *gofr.Context) (service.CustomerListFilter, error) {
	organisation, err := queryUint(c, "organisation")
	if err != nil {
		return service.CustomerListFilter{}, err
	}

	limit, err := strictInt(c.Param("limit"), "limit")
	if err != nil {
		return service.CustomerListFilter{}, err
	}

	page, err := strictInt(c.Param("page"), "page")
	if err != nil {
		return service.CustomerListFilter{}, err
	}

	return service.CustomerListFilter{
		Search: c.Param("q"), OrganisationID: organisation, ValidOnly: c.Param("valid") == "true",
		Limit: limit, Page: page,
	}, nil
}

func (r OrganisationRequest) command() command.OrganisationCommand {
	return command.OrganisationCommand{
		Name: r.Name, Number: r.Number,
		Street: r.Street, PostalCode: r.PostalCode, City: r.City, Country: r.Country,
		URL: r.URL, Note: r.Note, Domains: r.Domains,
		Valid: r.Valid, Validity: r.validity(), Fields: r.Fields,
	}
}

func (r ContactRequest) command() command.ContactCommand {
	return command.ContactCommand{
		Title: r.Title, FirstName: r.FirstName, LastName: r.LastName, Name: r.Name, Email: r.Email,
		OtherEmails: r.OtherEmails, Phone: r.Phone, Mobile: r.Mobile, Fax: r.Fax,
		Street: r.Street, PostalCode: r.PostalCode, City: r.City, Country: r.Country, Note: r.Note,
		OrganisationID: r.OrganisationID, ClearOrganisation: r.ClearOrganisation, OrganisationIDs: r.OrganisationIDs,
		Valid: r.Valid, Validity: r.validity(),
		SeesOrganisation: r.SeesOrganisation, Fields: r.Fields,
	}
}
