package service_test

import (
	"context"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// What a listing of customers does not know is refused by the name it was asked by, rather
// than answered in another order or for other words: an order the other of the two lists
// has as well as one there is none of, and more words than a search takes.
func TestAListingOfCustomersRefusesWhatItDoesNotKnow(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()
	tooMany := strings.Repeat("word ", service.MaxSearchWords+1)

	organisations := func(filter service.CustomerListFilter) error {
		_, _, err := f.customers.ListOrganisations(ctx, filter)

		return err
	}

	contacts := func(filter service.CustomerListFilter) error {
		_, _, err := f.customers.ListContacts(ctx, filter)

		return err
	}

	by := func(key repository.CustomerSortKey) service.CustomerListFilter {
		return service.CustomerListFilter{Sort: repository.CustomerSort{By: key}}
	}

	invalidFields(t, organisations(by("size")), "sort")
	invalidFields(t, contacts(by("size")), "sort")
	invalidFields(t, organisations(by(repository.CustomersByLastName)), "sort")
	invalidFields(t, contacts(by(repository.CustomersByNumber)), "sort")
	invalidFields(t, organisations(service.CustomerListFilter{Search: tooMany}), "q")
	invalidFields(t, contacts(service.CustomerListFilter{Search: tooMany}), "q")
	invalidFields(t, contacts(service.CustomerListFilter{Organisations: tooMany}), "organisations")

	if err := contacts(service.CustomerListFilter{Search: strings.Repeat("word ", service.MaxSearchWords)}); err != nil {
		t.Errorf("as many words as a search takes were answered %v", err)
	}
}

// Organisations are listed by name and contacts by their last name until something else is
// asked for, and by relevance whoever is called what was typed before whoever is found by
// the rest.
func TestCustomersAreListedByNameUntilSomethingElseIsAskedFor(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	for _, organisation := range []*model.Organisation{
		{Name: "Zander Ltd", Number: "1", Valid: true}, {Name: "Mill", Number: "2", City: "Zander", Valid: true},
	} {
		if _, err := f.organisations.Save(ctx, organisation); err != nil {
			t.Fatal(err)
		}
	}

	for _, contact := range []*model.Contact{
		{FirstName: "Ann", LastName: "Zander", Name: "Ann Zander", Valid: true},
		{FirstName: "Tom", LastName: "Fischer", Name: "Tom Fischer", City: "Zander", Valid: true},
	} {
		if _, err := f.contacts.Save(ctx, contact); err != nil {
			t.Fatal(err)
		}
	}

	for _, asked := range []struct {
		by                      repository.CustomerSortKey
		organisation, whoeverIs string
	}{
		{"", "Mill", "Tom Fischer"},
		{repository.CustomersByRelevance, "Zander Ltd", "Ann Zander"},
	} {
		filter := service.CustomerListFilter{Search: "zander", Sort: repository.CustomerSort{By: asked.by}}

		organisations, total, err := f.customers.ListOrganisations(ctx, filter)
		if err != nil || total != 2 || organisations[0].Name != asked.organisation {
			t.Errorf("the organisations by %q begin with %+v of %d, %v; want %s", asked.by, organisations, total, err, asked.organisation)
		}

		contacts, total, err := f.customers.ListContacts(ctx, filter)
		if err != nil || total != 2 || contacts[0].Name != asked.whoeverIs {
			t.Errorf("the contacts by %q begin with %+v of %d, %v; want %s", asked.by, contacts, total, err, asked.whoeverIs)
		}
	}
}

// Whoever sets the automation up chooses a customer without the right to read one. So a
// choice is found by what it shows - a name, a number, an address - and a word of the rest
// finds nothing: that somebody was found by it would say that their note, their telephone
// or where they work says it. Nor are the choices narrowed or ordered by any of that.
func TestAChoiceOfACustomerSaysNothingMoreThanItShows(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	f.contacts.KnowOrganisations(f.organisations)

	acme, err := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Number: "K-100", City: "Lima", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	for _, contact := range []*model.Contact{
		{FirstName: "Ann", LastName: "Archer", Name: "Ann Archer", Email: "ann@example.com",
			Phone: "555", Note: "owes us money", OrganisationID: &acme.ID, OrganisationIDs: []uint{acme.ID}, Valid: true},
		{FirstName: "Bob", LastName: "Baker", Name: "Bob Baker", Valid: true},
	} {
		if _, err := f.contacts.Save(ctx, contact); err != nil {
			t.Fatal(err)
		}
	}

	macros := service.NewMacroApplicationService(memory.NewMacroRepository(), service.MacroReferences{
		Customers: service.TicketCustomerRepositories{Contacts: f.contacts, Organisations: f.organisations},
	})

	contacts := func(filter service.CustomerListFilter) (names []string) {
		t.Helper()

		found, err := macros.FindContacts(ctx, filter)
		if err != nil {
			t.Fatalf("choose from %+v: %v", filter, err)
		}

		for _, contact := range found {
			names = append(names, contact.Name)
		}

		return names
	}

	for _, says := range []string{"archer ann", "ann@example"} {
		if found := contacts(service.CustomerListFilter{Search: says}); len(found) != 1 || found[0] != "Ann Archer" {
			t.Errorf("%q finds %q among the choices, want Ann", says, found)
		}

		// The customers' own listing, which takes the right to read them, finds her either way.
		if _, total, err := f.customers.ListContacts(ctx, service.CustomerListFilter{Search: says}); err != nil || total != 1 {
			t.Errorf("%q finds %d in the listing, %v; want Ann", says, total, err)
		}
	}

	for _, says := range []string{"money", "555", "acme", "k-100"} {
		if found := contacts(service.CustomerListFilter{Search: says}); len(found) != 0 {
			t.Errorf("a choice is found by %q, which it does not show: %q", says, found)
		}

		if _, total, err := f.customers.ListContacts(ctx, service.CustomerListFilter{Search: says}); err != nil || total != 1 {
			t.Errorf("%q finds %d in the listing, %v; want Ann", says, total, err)
		}
	}

	for asked, filter := range map[string]service.CustomerListFilter{
		"of an organisation":                {OrganisationIDs: []uint{acme.ID}},
		"of the organisations a word finds": {Organisations: "lima"},
		"ordered by a telephone":            {Sort: repository.CustomerSort{By: repository.CustomersByPhone, Descending: true}},
	} {
		if found := contacts(filter); len(found) != 2 || found[0] != "Ann Archer" {
			t.Errorf("the choices %s are %q, want both by name", asked, found)
		}
	}

	if found, err := macros.FindOrganisations(ctx, service.CustomerListFilter{Search: "k-100"}); err != nil || len(found) != 1 {
		t.Errorf("an organisation's number finds %d among the choices, %v", len(found), err)
	}

	if found, err := macros.FindOrganisations(ctx, service.CustomerListFilter{Search: "lima"}); err != nil || len(found) != 0 {
		t.Errorf("where an organisation is finds %d among the choices, %v; want none", len(found), err)
	}
}
