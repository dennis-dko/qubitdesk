package service

import (
	"cmp"
	"context"
	"slices"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// CustomerListFilter is what a listing of organisations or contacts asks for.
type CustomerListFilter struct {
	Search string

	// IDs asks for the entries of these ids.
	IDs []uint

	// ContactID asks for the organisations of one contact. OrganisationIDs asks for the
	// contacts of some organisations, and Organisations for those of every organisation
	// a search for these words finds.
	ContactID       uint
	OrganisationIDs []uint
	Organisations   string

	ValidOnly bool
	Sort      repository.CustomerSort
	Limit     int
	Page      int
}

func (s *CustomerApplicationService) ListOrganisations(
	ctx context.Context,
	filter CustomerListFilter,
) ([]*model.Organisation, uint, error) {
	page, err := customerPage(filter, repository.OrganisationSortKeys())
	if err != nil {
		return nil, 0, err
	}

	return s.organisations.List(ctx, page)
}

func (s *CustomerApplicationService) ListContacts(
	ctx context.Context,
	filter CustomerListFilter,
) ([]*model.Contact, uint, error) {
	page, err := customerPage(filter, repository.ContactSortKeys())
	if err != nil {
		return nil, 0, err
	}

	return s.contacts.List(ctx, page)
}

// OrganisationNames are the names of every organisation the contacts belong
// to, so a contact says where it works by itself: a screen that read the
// organisations to name them got two hundred at most, and named a contact of
// the next one as working nowhere. One that is gone has none.
func (s *CustomerApplicationService) OrganisationNames(
	ctx context.Context,
	contacts []*model.Contact,
) (map[uint]string, error) {
	var belongTo []uint

	for _, contact := range contacts {
		belongTo = append(belongTo, primaryFirst(contact.OrganisationID, contact.OrganisationIDs)...)
	}

	slices.Sort(belongTo)

	return s.organisations.Names(ctx, slices.Compact(belongTo))
}

// customerPage is a listing's page as the repositories take it, ordered by one of the
// keys, by the first of them where nothing is asked for, and within the bounds of a page
// of tickets.
func customerPage(filter CustomerListFilter, keys []repository.CustomerSortKey) (repository.CustomerFilter, error) {
	limit, err := pageAsked(filter.Limit, filter.Page)
	if err != nil {
		return repository.CustomerFilter{}, err
	}

	filter.Sort.By = cmp.Or(filter.Sort.By, keys[0])
	if !slices.Contains(keys, filter.Sort.By) {
		return repository.CustomerFilter{}, apperror.InvalidFields("sort")
	}

	page := repository.CustomerFilter{
		IDs: filter.IDs, OrganisationIDs: filter.OrganisationIDs, ValidOnly: filter.ValidOnly,
		Sort: filter.Sort, Limit: limit, Page: filter.Page,
	}

	if page.Words, err = searchedWords("q", filter.Search); err != nil {
		return repository.CustomerFilter{}, err
	}

	if page.OrganisationWords, err = searchedWords("organisations", filter.Organisations); err != nil {
		return repository.CustomerFilter{}, err
	}

	if filter.ContactID != 0 {
		page.ContactID = &filter.ContactID
	}

	return page, nil
}

// customerChoices is a listing as whoever may not read the customers asks for it, to
// choose one: found by its name, its number or its address, which the choice shows, and
// by nothing else - neither by the rest of what it says nor by an order that follows it.
func customerChoices(filter CustomerListFilter) (repository.CustomerFilter, error) {
	page, err := customerPage(CustomerListFilter{
		Search: filter.Search, ValidOnly: filter.ValidOnly, Limit: filter.Limit, Page: filter.Page,
	}, []repository.CustomerSortKey{repository.CustomersByRelevance})
	if err != nil {
		return repository.CustomerFilter{}, err
	}

	page.NamesOnly = true

	return page, nil
}
