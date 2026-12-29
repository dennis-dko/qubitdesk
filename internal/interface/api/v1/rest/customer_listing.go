package rest

import (
	"gofr.dev/pkg/gofr"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// ListOrganisations handles GET /api/v1/organisations: a page of them, narrowed and
// ordered by the parameters customerListingAskedFor reads.
func (h *CustomerHandler) ListOrganisations(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	filter, err := customerListingAskedFor(c.Param)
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

// ListContacts handles GET /api/v1/contacts: a page of them, asked for as
// organisations are.
func (h *CustomerHandler) ListContacts(c *gofr.Context) (any, error) {
	if _, err := h.authz.Require(c, model.PermCustomerRead); err != nil {
		return nil, err
	}

	filter, err := customerListingAskedFor(c.Param)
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

// customersAskedFor reads which organisations or contacts a request asks for: with
// which words, whether only those still offered, and which page of them.
func customersAskedFor(param func(string) string) (service.CustomerListFilter, error) {
	filter := service.CustomerListFilter{Search: param("q"), ValidOnly: param("valid") == "true"}

	var err error

	if filter.Limit, err = strictInt(param("limit"), "limit"); err != nil {
		return filter, err
	}

	filter.Page, err = strictInt(param("page"), "page")

	return filter, err
}

// customerListingAskedFor reads what the customers' own listings can be asked for
// beside that: some by their ids separated by commas, whose organisations, by a contact's
// id, or whose contacts, by the ids of some organisations or by the words a search of them
// takes, and what the list is ordered by, in the repository's words. It runs from the first
// letter unless ?order=desc turns it round.
func customerListingAskedFor(param func(string) string) (service.CustomerListFilter, error) {
	filter, err := customersAskedFor(param)
	if err != nil {
		return filter, err
	}

	filter.Organisations = param("organisations")

	if filter.IDs, err = queryUints(param, "id"); err != nil {
		return filter, err
	}

	if filter.ContactID, err = paramUint(param, "contact"); err != nil {
		return filter, err
	}

	if filter.OrganisationIDs, err = queryUints(param, "organisation"); err != nil {
		return filter, err
	}

	switch param("order") {
	case "", "asc":
	case "desc":
		filter.Sort.Descending = true
	default:
		return filter, apperror.InvalidFields("order")
	}

	filter.Sort.By = repository.CustomerSortKey(param("sort"))

	return filter, nil
}
