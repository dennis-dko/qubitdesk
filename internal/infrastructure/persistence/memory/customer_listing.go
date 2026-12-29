package memory

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// organisationOrders and contactOrders are what a listing can be ordered by here, each a
// text that comes last where it is empty. The rest - validity, and what takes another
// repository to know - is the database's alone, and answering in some other order would
// pass for the right one.
var (
	organisationOrders = map[repository.CustomerSortKey]func(*model.Organisation) string{
		repository.CustomersByName:    func(o *model.Organisation) string { return o.Name },
		repository.CustomersByNumber:  func(o *model.Organisation) string { return o.Number },
		repository.CustomersByCountry: func(o *model.Organisation) string { return o.Country },
		repository.CustomersByCity:    func(o *model.Organisation) string { return o.City },
		repository.CustomersByStreet:  func(o *model.Organisation) string { return o.Street },
	}

	contactOrders = map[repository.CustomerSortKey]func(*model.Contact) string{
		repository.CustomersByName:      func(c *model.Contact) string { return c.Name },
		repository.CustomersByFirstName: func(c *model.Contact) string { return c.FirstName },
		repository.CustomersByLastName:  func(c *model.Contact) string { return c.LastName },
		repository.CustomersByEmail:     func(c *model.Contact) string { return c.Email },
		repository.CustomersByPhone:     func(c *model.Contact) string { return c.Phone },
		repository.CustomersByCountry:   func(c *model.Contact) string { return c.Country },
		repository.CustomersByCity:      func(c *model.Contact) string { return c.City },
		repository.CustomersByStreet:    func(c *model.Contact) string { return c.Street },
	}
)

// organisationTexts are what an organisation says to a word looked for, or its names
// alone; see repository.CustomerFilter.
func organisationTexts(o *model.Organisation, namesOnly bool) []string {
	if namesOnly {
		return []string{o.Name, o.Number}
	}

	return []string{o.Name, o.Number, o.URL, o.Street, o.PostalCode, o.City, o.Country}
}

// contactTexts are what a contact of these organisations says to a word looked for, or
// its names alone.
func contactTexts(c *model.Contact, organisations []*model.Organisation, namesOnly bool) []string {
	texts := append(c.Addresses(), c.Name)
	if namesOnly {
		return texts
	}

	texts = append(texts, c.Title, c.Phone, c.Mobile, c.Fax, c.Street, c.PostalCode, c.City, c.Country, c.Note)
	for _, organisation := range organisations {
		texts = append(texts, organisation.Name, organisation.Number)
	}

	return texts
}

// saysEvery reports whether each of the words is in one of the texts.
func saysEvery(words []string, texts ...string) bool {
	return !slices.ContainsFunc(words, func(word string) bool {
		return !slices.ContainsFunc(texts, func(text string) bool { return holds(text, strings.ToLower(word)) })
	})
}

// inOrder sorts what a filter found as it asks, those alike in that by name.
func inOrder[T any](
	found []*T,
	filter repository.CustomerFilter,
	orders map[repository.CustomerSortKey]func(*T) string,
	nameOf func(*T) string,
) error {
	compared, known := orders[filter.Sort.By]
	if by := cmp.Or(filter.Sort.By, repository.CustomersByRelevance); !known && by != repository.CustomersByRelevance {
		return apperror.Internal(fmt.Errorf("the in-memory customers cannot be ordered by %q", filter.Sort.By))
	}

	last := func(entry *T) int {
		if (known && compared(entry) == "") || (!known && !saysEvery(filter.Words, nameOf(entry))) {
			return 1
		}

		return 0
	}

	if !known {
		compared = nameOf
	}

	alike := func(text func(*T) string, a, b *T) int {
		return strings.Compare(strings.ToLower(text(a)), strings.ToLower(text(b)))
	}

	slices.SortStableFunc(found, func(a, b *T) int {
		by := alike(compared, a, b)
		if filter.Sort.Descending {
			by = -by
		}

		return cmp.Or(cmp.Compare(last(a), last(b)), by, alike(nameOf, a, b))
	})

	return nil
}
