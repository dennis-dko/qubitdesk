package service_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/common"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// A change made to a customer as it was before another change is refused, whichever part of
// it that one was; sent with no version, or with the one the customer has by now, it is made.
func TestAChangeMadeToAnOlderVersionOfACustomerIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()
	fields := memory.NewDynamicFieldRepository()
	customers := f.customers.WithDynamicFields(fields)

	for name, object := range map[string]model.FieldObject{
		"Contract": model.FieldOnOrganisation, "Badge": model.FieldOnContact,
	} {
		if _, err := fields.Save(ctx, &model.DynamicField{Name: name, Label: name, Object: object,
			Type: model.DynamicText, Valid: true}); err != nil {
			t.Fatal(err)
		}
	}

	valid, retired, withdrawn := model.ValidityValid, model.ValidityInvalid, model.ValidityInvalidForNow

	organisation := func(name string, validity model.Validity) *model.Organisation {
		t.Helper()

		made, err := customers.CreateOrganisation(ctx, command.OrganisationCommand{Name: &name, Validity: &validity})
		if err != nil {
			t.Fatalf("add the organisation %s: %v", name, err)
		}

		return made
	}

	for part, meanwhile := range map[string]command.OrganisationCommand{
		"the name":                  {Name: ptr("Bolt & Sons")},
		"the number":                {Number: ptr("K-100")},
		"the street":                {Street: ptr("Seeweg 1")},
		"the postal code":           {PostalCode: ptr("20457")},
		"the city":                  {City: ptr("Lima")},
		"the country":               {Country: ptr("Peru")},
		"the website":               {URL: ptr("https://bolt.example")},
		"the comment":               {Note: ptr("Pays late")},
		"a mail domain":             {Domains: &[]string{"bolt.example"}},
		"that it is retired":        {Validity: &valid},
		"how it is retired":         {Validity: &withdrawn},
		"a field of the desk's own": {Fields: map[string][]string{"Contract": {"4711"}}},
	} {
		bolt := organisation("Bolt", retired)
		opened := common.OrganisationVersion(bolt)

		meanwhile.Version = opened
		if _, err := customers.UpdateOrganisation(ctx, bolt.ID, meanwhile); err != nil {
			t.Fatalf("change %s: %v", part, err)
		}

		mine := command.OrganisationCommand{Name: ptr("Bolt Ltd"), Version: opened}
		if _, err := customers.UpdateOrganisation(ctx, bolt.ID, mine); !hasCode(err, "changedMeanwhile") {
			t.Errorf("once %s of an organisation was changed, a change of what it was before answered %v, "+
				"want changedMeanwhile", part, err)
		}

		mine.Version = ""
		if changed, err := customers.UpdateOrganisation(ctx, bolt.ID, mine); err != nil || changed.Name != "Bolt Ltd" {
			t.Errorf("the same change of an organisation sent with no version answered %+v, %v", changed, err)
		}
	}

	acme, mill := organisation("Acme", valid).ID, organisation("Mill", valid).ID

	for part, meanwhile := range map[string]command.ContactCommand{
		"the title":                 {Title: ptr("Dr.")},
		"the first name":            {FirstName: ptr("Anna")},
		"the last name":             {LastName: ptr("Archer-Lee")},
		"the address":               {Email: ptr("lee@example.com")},
		"another address":           {OtherEmails: &[]string{"ann@private.example"}},
		"the phone":                 {Phone: ptr("1")},
		"the mobile":                {Mobile: ptr("2")},
		"the fax":                   {Fax: ptr("3")},
		"the street":                {Street: ptr("Seeweg 1")},
		"the postal code":           {PostalCode: ptr("20457")},
		"the city":                  {City: ptr("Lima")},
		"the country":               {Country: ptr("Peru")},
		"the comment":               {Note: ptr("Calls back")},
		"the first organisation":    {OrganisationID: &mill},
		"a further organisation":    {OrganisationIDs: &[]uint{acme, mill}},
		"that they are retired":     {Validity: &valid},
		"how they are retired":      {Validity: &withdrawn},
		"what the portal shows":     {SeesOrganisation: ptr(true)},
		"a field of the desk's own": {Fields: map[string][]string{"Badge": {"4711"}}},
	} {
		ann, err := customers.CreateContact(ctx, command.ContactCommand{FirstName: ptr("Ann"), LastName: ptr("Archer"),
			Email: ptr("ann@example.com"), OrganisationID: &acme, Validity: &retired})
		if err != nil {
			t.Fatal(err)
		}

		opened := common.ContactVersion(ann)

		meanwhile.Version = opened
		if _, err := customers.UpdateContact(ctx, ann.ID, meanwhile); err != nil {
			t.Fatalf("change %s: %v", part, err)
		}

		mine := command.ContactCommand{LastName: ptr("Lee"), Version: opened}
		if _, err := customers.UpdateContact(ctx, ann.ID, mine); !hasCode(err, "changedMeanwhile") {
			t.Errorf("once %s of a contact was changed, a change of what it was before answered %v, want changedMeanwhile",
				part, err)
		}

		mine.Version = ""
		if changed, err := customers.UpdateContact(ctx, ann.ID, mine); err != nil || changed.LastName != "Lee" {
			t.Errorf("the same change of a contact sent with no version answered %+v, %v", changed, err)
		}

		if err := customers.DeleteContact(ctx, ann.ID, true); err != nil {
			t.Fatalf("take the contact away again: %v", err)
		}
	}
}

// untilASecond holds every read of a customer until a second one has come or a moment has
// passed; see heldRoleReads.
type untilASecond struct {
	reads atomic.Int32
	both  chan struct{}
}

func (h *untilASecond) hold() {
	if h.reads.Add(1) == 2 {
		close(h.both)
	}

	select {
	case <-h.both:
	case <-time.After(300 * time.Millisecond):
	}
}

type heldOrganisationReads struct {
	repository.OrganisationRepository
	*untilASecond
}

func (r heldOrganisationReads) GetByID(ctx context.Context, id uint) (*model.Organisation, error) {
	organisation, err := r.OrganisationRepository.GetByID(ctx, id)
	r.hold()

	return organisation, err
}

type heldContactReads struct {
	repository.ContactRepository
	*untilASecond
}

func (r heldContactReads) GetByID(ctx context.Context, id uint) (*model.Contact, error) {
	contact, err := r.ContactRepository.GetByID(ctx, id)
	r.hold()

	return contact, err
}

// Two changes at once of one version of a customer: one is made and the other refused.
func TestTwoChangesAtOnceOfOneVersionOfACustomerMakeOne(t *testing.T) {
	ctx := context.Background()
	f := newCustomerFixture()

	acme, err := f.organisations.Save(ctx, &model.Organisation{Name: "Acme", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	ann, err := f.contacts.Save(ctx, &model.Contact{LastName: "Archer", Name: "Archer", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	customers := service.NewCustomerApplicationService(
		heldOrganisationReads{f.organisations, &untilASecond{both: make(chan struct{})}},
		heldContactReads{f.contacts, &untilASecond{both: make(chan struct{})}})

	for of, change := range map[string]func(string) error{
		"an organisation": func(city string) error {
			_, err := customers.UpdateOrganisation(ctx, acme.ID,
				command.OrganisationCommand{City: &city, Version: common.OrganisationVersion(acme)})

			return err
		},
		"a contact": func(city string) error {
			_, err := customers.UpdateContact(ctx, ann.ID,
				command.ContactCommand{City: &city, Version: common.ContactVersion(ann)})

			return err
		},
	} {
		var turn atomic.Int32

		refused := 0

		for _, err := range atOnce(func() error {
			if turn.Add(1) == 2 {
				return change("Lima")
			}

			return change("Quito")
		}) {
			switch {
			case err == nil:
			case hasCode(err, "changedMeanwhile"):
				refused++
			default:
				t.Errorf("a change of %s failed for another reason: %v", of, err)
			}
		}

		if refused != 1 {
			t.Errorf("two changes of one version of %s at once: %d refused, want one", of, refused)
		}
	}
}
