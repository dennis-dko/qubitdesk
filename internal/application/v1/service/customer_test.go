package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// customerFixture is the customer service over empty in-memory tables.
type customerFixture struct {
	customers     *service.CustomerApplicationService
	organisations *memory.OrganisationRepository
	contacts      *memory.ContactRepository
}

func newCustomerFixture() customerFixture {
	f := customerFixture{
		organisations: memory.NewOrganisationRepository(),
		contacts:      memory.NewContactRepository(),
	}

	f.customers = service.NewCustomerApplicationService(f.organisations, f.contacts)

	return f
}

// An organisation contacts or tickets belong to is refused deletion with how
// many, and can be retired instead; once nothing belongs to it, it can go.
func TestAnOrganisationInUseIsRetiredRatherThanDeleted(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr("Acme")})
	if err != nil {
		t.Fatalf("create an organisation: %v", err)
	}

	f.organisations.UseIn(acme.ID, 2, 5)

	detail := refusal(t, f.customers.DeleteOrganisation(ctx, acme.ID), "organisationInUse")
	if !slices.Equal(detail.Values, []any{"Acme", 2, 5}) {
		t.Errorf("the refusal says %v, want the name, the contacts and the tickets", detail.Values)
	}

	retired, err := f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{Valid: ptr(false)})
	if err != nil || retired.Valid || retired.Name != "Acme" {
		t.Fatalf("retiring the organisation answered %+v, %v", retired, err)
	}

	f.organisations.UseIn(acme.ID, 0, 0)

	if err := f.customers.DeleteOrganisation(ctx, acme.ID); err != nil {
		t.Fatalf("deleting an organisation nothing belongs to: %v", err)
	}
}

// An organisation's website is shown as a link, so only an http or https address
// is one: anything else would be a link that runs what somebody typed.
func TestAnOrganisationsWebsiteIsAWebAddress(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	for _, website := range []string{"javascript:alert(1)", "data:text/html,<b>x</b>", "ftp://files.example.com", "example.com"} {
		_, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr("Linked"), URL: ptr(website)})
		invalidFields(t, err, "url")
	}

	linked, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Linked"), URL: ptr("https://example.com/about"),
	})
	if err != nil || linked.URL != "https://example.com/about" {
		t.Fatalf("an https website answered %+v, %v", linked, err)
	}
}

// A contact's address is checked and kept in one spelling where it is given, is
// unique, and may be absent for any number of contacts.
func TestAContactsAddressIsUniqueWhereItIsGiven(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	_, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ann"), Email: ptr("not an address")})
	invalidFields(t, err, "email")

	ann, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ann"), Email: ptr("  Ann@Example.com ")})
	if err != nil || ann.Email != "ann@example.com" {
		t.Fatalf("a contact with an address answered %+v, %v; want the address in one spelling", ann, err)
	}

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Another Ann"), Email: ptr("ann@example.com")})
	refusedWith(t, err, "contactEmailTaken")

	for _, name := range []string{"Bob", "Carl"} {
		if _, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr(name)}); err != nil {
			t.Errorf("a second contact with no address was refused: %v", err)
		}
	}
}

// Deleting a contact tickets are for asks first, with how many, and once
// confirmed the contact goes; with no tickets it simply goes.
func TestDeletingAContactTicketsAreForAsksFirst(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	ann, _ := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ann")})
	f.contacts.UseInTickets(ann.ID, 3)

	detail := refusal(t, f.customers.DeleteContact(ctx, ann.ID, false), "contactDeletionNeedsConfirming")
	if !slices.Equal(detail.Values, []any{"Ann", 3}) {
		t.Errorf("the refusal says %v, want the name and how many tickets", detail.Values)
	}

	if err := f.customers.DeleteContact(ctx, ann.ID, true); err != nil {
		t.Fatalf("a confirmed deletion: %v", err)
	}

	bob, _ := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Bob")})
	if err := f.customers.DeleteContact(ctx, bob.ID, false); err != nil {
		t.Fatalf("deleting a contact no ticket is for: %v", err)
	}
}

// A contact is put with an organisation still offered; one it already belongs
// to stays, retired or not, and saying so out loud takes it off.
func TestAContactBelongsToAnOrganisationStillOffered(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, _ := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr("Acme")})
	ann, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ann"), OrganisationID: &acme.ID})
	if err != nil || ann.OrganisationID == nil {
		t.Fatalf("a contact of Acme answered %+v, %v", ann, err)
	}

	if _, err := f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{Valid: ptr(false)}); err != nil {
		t.Fatalf("retire Acme: %v", err)
	}

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Bob"), OrganisationID: &acme.ID})
	refusedWith(t, err, "organisationRetired")

	kept, err := f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{Phone: ptr("+49 30 123")})
	if err != nil || kept.OrganisationID == nil || *kept.OrganisationID != acme.ID {
		t.Fatalf("changing Ann's phone answered %+v, %v; want her kept at Acme", kept, err)
	}

	missing := uint(999)
	_, err = f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{OrganisationID: &missing})
	invalidFields(t, err, "organisationId")

	alone, err := f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{ClearOrganisation: true})
	if err != nil || alone.OrganisationID != nil {
		t.Fatalf("taking Ann's organisation off answered %+v, %v", alone, err)
	}
}

// A listing of customers is one page and the true total, with the same bound as
// a page of tickets.
func TestAListingOfCustomersIsOnePage(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	for _, name := range []string{"Acme", "Bolt", "Cogs"} {
		if _, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr(name)}); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}

	page, total, err := f.customers.ListOrganisations(ctx, service.CustomerListFilter{Limit: 2})
	if err != nil || total != 3 || len(page) != 2 || page[0].Name != "Acme" {
		t.Fatalf("the first page holds %d of %d, %v; want two of three, by name", len(page), total, err)
	}

	found, total, _ := f.customers.ListOrganisations(ctx, service.CustomerListFilter{Search: "olt"})
	if total != 1 || found[0].Name != "Bolt" {
		t.Errorf("searching for olt found %d", total)
	}

	_, _, err = f.customers.ListContacts(ctx, service.CustomerListFilter{Limit: service.MaxTicketPage + 1})
	invalidFields(t, err, "limit")
}

// A contact's name is kept in parts: a name sent whole is divided at its last
// space, the parts sent say it exactly and win, either part changes alone, and
// the name a listing sorts by is always the two joined. The last name is the one
// a contact cannot be without, and a refusal names the field it was sent in.
func TestAContactsNameIsKeptInPartsAndJoined(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	ada, err := f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("Ada King Lovelace")})
	if err != nil || ada.FirstName != "Ada King" || ada.LastName != "Lovelace" || ada.Name != "Ada King Lovelace" {
		t.Fatalf("a name sent whole answered %+v, %v", ada, err)
	}

	grace, err := f.customers.CreateContact(ctx, command.ContactCommand{
		Title: ptr("Dr."), FirstName: ptr(" Grace "), LastName: ptr("Hopper"), Name: ptr("Somebody Else"),
	})
	if err != nil || grace.Title != "Dr." || grace.FirstName != "Grace" || grace.LastName != "Hopper" ||
		grace.Name != "Grace Hopper" {
		t.Fatalf("a name sent in parts answered %+v, %v", grace, err)
	}

	married, err := f.customers.UpdateContact(ctx, grace.ID, command.ContactCommand{LastName: ptr("Murray  Hopper")})
	if err != nil || married.FirstName != "Grace" || married.LastName != "Murray Hopper" ||
		married.Name != "Grace Murray Hopper" {
		t.Fatalf("changing the last name alone answered %+v, %v", married, err)
	}

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{FirstName: ptr("Cher")})
	invalidFields(t, err, "lastName")

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{Name: ptr("   ")})
	invalidFields(t, err, "name")

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{})
	invalidFields(t, err, "lastName")

	long := strings.Repeat("x", 200)

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{FirstName: ptr(long), LastName: ptr(long)})
	invalidFields(t, err, "firstName", "lastName")
}

// A contact keeps the telephones and the address a person is reached at, each
// bounded by the column it is kept in.
func TestAContactKeepsItsTelephonesAndItsAddress(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	jana, err := f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Krüger"), Mobile: ptr("+49 170 1"), Fax: ptr("+49 40 2"),
		Street: ptr("Hafenstraße 12"), PostalCode: ptr("20459"), City: ptr("Hamburg"), Country: ptr("Germany"),
	})
	if err != nil {
		t.Fatal(err)
	}

	kept := []string{jana.Mobile, jana.Fax, jana.Street, jana.PostalCode, jana.City, jana.Country}
	if !slices.Equal(kept, []string{"+49 170 1", "+49 40 2", "Hafenstraße 12", "20459", "Hamburg", "Germany"}) {
		t.Errorf("the contact keeps %q", kept)
	}

	_, err = f.customers.UpdateContact(ctx, jana.ID, command.ContactCommand{
		Title: ptr(strings.Repeat("x", 65)), PostalCode: ptr(strings.Repeat("1", 33)), Mobile: ptr(strings.Repeat("1", 65)),
	})
	invalidFields(t, err, "title", "mobile", "postalCode")
}

// A contact has its own address and up to five more it writes from, each kept
// in one spelling, none twice and none another contact has; a message from any
// of them finds the contact, and an address made its own is none of its others.
func TestAContactIsFoundByEveryAddressItHas(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	jana, err := f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Krüger"), Email: ptr("jana@example.com"),
		OtherEmails: &[]string{" J.Krueger@Example.org ", "jana@example.com", "j.krueger@example.org", ""},
	})
	if err != nil || !slices.Equal(jana.OtherEmails, []string{"j.krueger@example.org"}) {
		t.Fatalf("a contact with other addresses answered %+v, %v; want one other, in one spelling", jana, err)
	}

	if found, err := f.contacts.GetByEmail(ctx, "J.KRUEGER@example.org"); err != nil || found.ID != jana.ID {
		t.Errorf("her other address finds %+v, %v; want Jana", found, err)
	}

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Else"), Email: ptr("j.krueger@example.org"),
	})
	refusedWith(t, err, "contactEmailTaken")

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Else"), Email: ptr("else@example.com"), OtherEmails: &[]string{"jana@example.com"},
	})
	refusedWith(t, err, "contactEmailTaken")

	six := []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com", "e@example.com", "f@example.com"}

	_, err = f.customers.UpdateContact(ctx, jana.ID, command.ContactCommand{OtherEmails: &six})
	invalidFields(t, err, "otherEmails")

	_, err = f.customers.UpdateContact(ctx, jana.ID, command.ContactCommand{OtherEmails: &[]string{"not an address"}})
	invalidFields(t, err, "otherEmails")

	_, err = f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Nobody"), OtherEmails: &[]string{"n@example.com"},
	})
	invalidFields(t, err, "email")

	moved, err := f.customers.UpdateContact(ctx, jana.ID, command.ContactCommand{Email: ptr("j.krueger@example.org")})
	if err != nil || moved.Email != "j.krueger@example.org" || len(moved.OtherEmails) != 0 {
		t.Fatalf("making her other address her own answered %+v, %v; want it hers and no other left", moved, err)
	}
}

// A contact belongs to several organisations, its primary first among them. A
// primary that leaves the list is followed by the first of the others; one the
// contact belongs to already stays when it is retired, and a new one has to be
// offered. Clearing the organisation takes every one away.
func TestAContactBelongsToSeveralOrganisationsWithAPrimary(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	organisation := func(name string) uint {
		t.Helper()

		made, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: ptr(name)})
		if err != nil {
			t.Fatal(err)
		}

		return made.ID
	}

	acme, beta, gamma, delta := organisation("Acme"), organisation("Beta"), organisation("Gamma"), organisation("Delta")

	ann, err := f.customers.CreateContact(ctx, command.ContactCommand{
		LastName: ptr("Anders"), OrganisationID: &beta, OrganisationIDs: &[]uint{acme},
	})
	if err != nil || ann.OrganisationID == nil || *ann.OrganisationID != beta ||
		!slices.Equal(ann.OrganisationIDs, []uint{beta, acme}) {
		t.Fatalf("a contact of two organisations answered %+v, %v; want Beta its primary and first", ann, err)
	}

	moved, err := f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{OrganisationIDs: &[]uint{gamma, acme}})
	if err != nil || moved.OrganisationID == nil || *moved.OrganisationID != gamma ||
		!slices.Equal(moved.OrganisationIDs, []uint{gamma, acme}) {
		t.Fatalf("leaving the primary out answered %+v, %v; want the first of the others its primary", moved, err)
	}

	for _, retire := range []uint{gamma, delta} {
		if _, err := f.customers.UpdateOrganisation(ctx, retire, command.OrganisationCommand{Valid: ptr(false)}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{OrganisationIDs: &[]uint{gamma, acme}}); err != nil {
		t.Errorf("keeping an organisation retired since: %v", err)
	}

	_, err = f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{OrganisationIDs: &[]uint{gamma, acme, delta}})
	refusedWith(t, err, "organisationRetired")

	_, err = f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{OrganisationIDs: &[]uint{acme, 999}})
	invalidFields(t, err, "organisationIds")

	_, err = f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{ClearOrganisation: true, OrganisationIDs: &[]uint{acme}})
	invalidFields(t, err, "organisationIds")

	cleared, err := f.customers.UpdateContact(ctx, ann.ID, command.ContactCommand{ClearOrganisation: true})
	if err != nil || cleared.OrganisationID != nil || len(cleared.OrganisationIDs) != 0 {
		t.Errorf("clearing the organisation answered %+v, %v; want none left", cleared, err)
	}
}

// An organisation keeps its address in the parts a contact's has, each bounded
// by the column it is kept in.
func TestAnOrganisationKeepsItsAddressInParts(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, err := f.customers.CreateOrganisation(ctx, command.OrganisationCommand{
		Name: ptr("Acme"), Street: ptr(" Am Hafen 4 "), PostalCode: ptr("20457"), City: ptr("Hamburg"), Country: ptr("Germany"),
	})
	if err != nil {
		t.Fatal(err)
	}

	if kept := []string{acme.Street, acme.PostalCode, acme.City, acme.Country}; !slices.Equal(kept,
		[]string{"Am Hafen 4", "20457", "Hamburg", "Germany"}) {
		t.Errorf("Acme keeps the address %q", kept)
	}

	_, err = f.customers.UpdateOrganisation(ctx, acme.ID, command.OrganisationCommand{
		PostalCode: ptr(strings.Repeat("1", 33)), Country: ptr(strings.Repeat("x", 256)),
	})
	invalidFields(t, err, "postalCode", "country")
}
