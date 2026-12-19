package service_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
)

// An organisation's domains are kept as a mail server writes them: lower-cased,
// in their ASCII form, each once, so that an address written either way finds
// the organisation.
func TestAnOrganisationsDomainsAreKeptAsAMailServerWritesThem(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name:    ptr("Acme"),
		Domains: &[]string{"Example.COM", " *.Example.com ", "example.com", "müller.de", ""},
	})
	if err != nil {
		t.Fatalf("create an organisation with domains: %v", err)
	}

	want := []string{"*.example.com", "example.com", "xn--mller-kva.de"}
	if !slices.Equal(acme.Domains, want) {
		t.Errorf("the domains were kept as %q, want %q", acme.Domains, want)
	}

	renamed, err := f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{Name: ptr("Acme Ltd")})
	if err != nil || !slices.Equal(renamed.Domains, want) {
		t.Fatalf("a change that says nothing of the domains answered %q, %v; want them kept", renamed.Domains, err)
	}

	cleared, err := f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{Domains: &[]string{}})
	if err != nil || len(cleared.Domains) != 0 {
		t.Fatalf("sending no domains answered %q, %v; want none left", cleared.Domains, err)
	}
}

// A domain is a domain name of two labels at the least, so that "*." cannot
// take a whole top-level domain, and an organisation names a bounded number.
func TestAnOrganisationNamesDomainNamesOnly(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	tooMany := make([]string, 26)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("branch%d.example.com", i)
	}

	for _, domains := range [][]string{
		{"com"}, {"*.com"}, {"exa mple.com"}, {"_dmarc.example.com"}, {"-bad.example.com"}, {"a..b.com"},
		{"ann@example.com"}, {"example.com."}, {"*."}, {"**.example.com"},
		{"a123456789012345678901234567890123456789012345678901234567890123.com"},
		tooMany,
	} {
		_, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr("Acme"), Domains: &domains})
		invalidFields(t, err, "domains")
	}

	if _, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Acme"), Domains: ptr(tooMany[:25]),
	}); err != nil {
		t.Errorf("twenty-five domains were refused: %v", err)
	}
}

// A domain is one organisation's, or two would claim the same people; the
// refusal says whose it is. A domain below it taken by "*." is another domain.
func TestADomainIsOneOrganisations(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Acme"), Domains: &[]string{"example.com"},
	})
	if err != nil {
		t.Fatalf("create the first organisation: %v", err)
	}

	_, err = f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Globex"), Domains: &[]string{"globex.example", "EXAMPLE.com"},
	})

	detail := refusal(t, err, "organisationDomainTaken")
	if !slices.Equal(detail.Values, []any{"example.com", "Acme"}) {
		t.Errorf("the refusal says %v, want the domain and whose it is", detail.Values)
	}

	globex, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Globex"), Domains: &[]string{"*.example.com"},
	})
	if err != nil {
		t.Fatalf("the domains below another organisation's were refused: %v", err)
	}

	if _, err := f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{
		Domains: &[]string{},
	}); err != nil {
		t.Fatalf("give the domain up: %v", err)
	}

	if _, err := f.customers.UpdateOrganisation(ctx, globex.ID, command.OrganisationCommand{
		Domains: &[]string{"*.example.com", "example.com"},
	}); err != nil {
		t.Errorf("a domain given up was refused to the next organisation: %v", err)
	}
}

// A contact added without an organisation belongs to the one still offered
// whose domains take its address - the domain itself, or one below a "*." -
// unless whoever adds it chooses another or says none.
func TestANewContactBelongsToTheOrganisationItsAddressIsAt(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme := organisationWith(t, f, "Acme", true, "example.com", "*.example.com", "müller.de")
	organisationWith(t, f, "Globex", false, "globex.example")
	chosen := organisationWith(t, f, "Initech", true)

	for _, c := range []struct {
		cmd  command.ContactCommand
		want *uint
	}{
		{command.ContactCommand{Name: ptr("Ann"), Email: ptr("ann@example.com")}, &acme},
		{command.ContactCommand{Name: ptr("Bob"), Email: ptr("bob@mail.example.com")}, &acme},
		{command.ContactCommand{Name: ptr("Fay"), Email: ptr("fay@xn--mller-kva.de")}, &acme},
		{command.ContactCommand{Name: ptr("Cy"), Email: ptr("cy@globex.example")}, nil},
		{command.ContactCommand{Name: ptr("Gus"), Email: ptr("gus@example.org")}, nil},
		{command.ContactCommand{Name: ptr("Hal")}, nil},
		{command.ContactCommand{Name: ptr("Di"), Email: ptr("di@example.com"), OrganisationID: &chosen}, &chosen},
		{command.ContactCommand{Name: ptr("Ed"), Email: ptr("ed@example.com"), ClearOrganisation: true}, nil},
	} {
		contact, err := f.customers.CreateContact(ctx, c.cmd)
		if err != nil {
			t.Fatalf("add %s: %v", *c.cmd.Name, err)
		}

		if !sameID(contact.OrganisationID, c.want) {
			t.Errorf("%s was given the organisation %v, want %v", *c.cmd.Name, idOf(contact.OrganisationID), idOf(c.want))
		}
	}
}

// An address that changes on a contact belonging nowhere finds its
// organisation as a new contact's does - the form sends "none" for a contact
// that has none, and that takes nothing away. A contact that belongs somewhere
// keeps it, and one whose organisation is taken away keeps having none.
func TestAContactWhoseAddressChangesFindsItsOrganisation(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme := organisationWith(t, f, "Acme", true, "example.com")
	organisationWith(t, f, "Initech", true, "initech.example")

	nowhere, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ann"), Email: ptr("ann@other.example")})
	if err != nil || nowhere.OrganisationID != nil {
		t.Fatalf("a contact at no organisation's domain answered %+v, %v", nowhere, err)
	}

	renamed, err := f.customers.UpdateContact(ctx, nowhere.ID, command.ContactCommand{Name: ptr("Ann Lee")})
	if err != nil || renamed.OrganisationID != nil {
		t.Fatalf("a change leaving the address alone answered %v, %v; want no organisation", idOf(renamed.OrganisationID), err)
	}

	moved, err := f.customers.UpdateContact(ctx, nowhere.ID, command.ContactCommand{
		Email: ptr("ann@example.com"), ClearOrganisation: true,
	})
	if err != nil || !sameID(moved.OrganisationID, &acme) {
		t.Fatalf("an address moved to Acme's domain answered %v, %v; want Acme", idOf(moved.OrganisationID), err)
	}

	kept, err := f.customers.UpdateContact(ctx, nowhere.ID, command.ContactCommand{Email: ptr("ann@initech.example")})
	if err != nil || !sameID(kept.OrganisationID, &acme) {
		t.Fatalf("a contact of Acme moving to Initech's domain answered %v, %v; want Acme kept",
			idOf(kept.OrganisationID), err)
	}

	taken, err := f.customers.UpdateContact(ctx, nowhere.ID, command.ContactCommand{
		Email: ptr("ann@example.com"), ClearOrganisation: true,
	})
	if err != nil || taken.OrganisationID != nil {
		t.Fatalf("taking the organisation away while the address changes answered %v, %v; want none",
			idOf(taken.OrganisationID), err)
	}
}

// organisationWith adds an organisation naming the domains, offered or not,
// and answers its id.
func organisationWith(t *testing.T, f customerFixture, name string, offered bool, domains ...string) uint {
	t.Helper()

	organisation, err := f.customers.CreateOrganisation(context.Background(), command.OrganisationCommand{
		Name: ptr(name), Domains: &domains, Valid: ptr(offered),
	})
	if err != nil {
		t.Fatalf("add %s: %v", name, err)
	}

	return organisation.ID
}

func sameID(a, b *uint) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

func idOf(id *uint) any {
	if id == nil {
		return "none"
	}

	return *id
}
