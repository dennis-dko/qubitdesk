package service_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// naming is a laptop's data in which the attributes given name the records
// given, and nothing else is named but its type.
func (w itemWorld) naming(records map[string]uint) model.AttributeData {
	data := w.laptopData()
	delete(data, "Owner")

	for key, id := range records {
		data[key] = []model.AttributeValue{{Value: strconv.FormatUint(uint64(id), 10)}}
	}

	return data
}

// everythingALaptopNames makes an office, and answers it with the contact and
// the organisation of the world by the attributes that name them.
func (w itemWorld) everythingALaptopNames(t *testing.T) map[string]uint {
	t.Helper()

	office, err := w.items.Create(context.Background(), w.as(1), w.location, w.version("Harbour office", nil))
	if err != nil {
		t.Fatal(err)
	}

	return map[string]uint{"Location": office.Item.ID, "Owner": w.contact, "Company": w.organisation}
}

// goneFor holds the laptop with one record named, by a caller, to being refused
// as naming what is not there.
func (w itemWorld) goneFor(t *testing.T, caller *service.Principal, key string, id uint) {
	t.Helper()

	_, err := w.items.Create(context.Background(), caller, w.computer,
		w.version("Another laptop", w.naming(map[string]uint{key: id})))
	if detail, ok := apperror.Detail(err); !ok || detail.Code != "configItemValueGone" {
		t.Errorf("another laptop with %d for its %s answered %v, want configItemValueGone", id, key, err)
	}
}

// An asset goes on naming what is gone. A contact is deleted with the person and
// another asset with the thing, and nobody asks which assets name them: one that
// could not be kept without somebody in their place could not be changed at all.
// Nothing names them anew.
func TestAnAssetGoesOnNamingWhatIsGone(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)
	named := w.everythingALaptopNames(t)

	laptop, err := w.items.Create(ctx, w.as(1), w.computer, w.version("Erika's laptop", w.naming(named)))
	if err != nil {
		t.Fatal(err)
	}

	for _, err := range []error{
		w.items.Delete(ctx, w.as(1), named["Location"]),
		w.contacts.Delete(ctx, named["Owner"]),
		w.organisations.Delete(ctx, named["Company"]),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	data := w.naming(named)
	data["Vendor"] = []model.AttributeValue{{Value: "Globex"}}

	changed, err := w.items.AddVersion(ctx, w.as(1), laptop.Item.ID, w.version("Erika's laptop", data))
	if err != nil {
		t.Fatalf("changing a laptop that names what is gone: %v", err)
	}

	for key, id := range named {
		if got := changed.Version.Data[key][0].Value; got != strconv.FormatUint(uint64(id), 10) {
			t.Errorf("the laptop's %s is %q since, want %d as before", key, got, id)
		}

		w.goneFor(t, w.as(1), key, id)
	}
}

// What the writer of an asset may not see is not there for the asset to name: an
// asset of a class they do not reach, and a contact or an organisation without the
// right to read the customers - a retired one included, which is refused by its
// name to whoever reads them. What the asset names already stays, whoever changes
// it next.
func TestAnAssetNamesNothingItsWriterMayNotSee(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)
	named := w.everythingALaptopNames(t)

	laptop, err := w.items.Create(ctx, w.as(1), w.computer, w.version("Erika's laptop", w.naming(named)))
	if err != nil {
		t.Fatal(err)
	}

	unseeing := holding(2, &model.Role{ID: 2, Name: "Computer Maintainer",
		Classes:     []model.ClassAccess{{ClassID: w.computer, Level: model.AccessWrite}},
		Permissions: []string{model.PermAssetRead, model.PermAssetWrite}})

	for key, id := range named {
		w.goneFor(t, unseeing, key, id)
	}

	if _, err := w.items.AddVersion(ctx, unseeing, laptop.Item.ID,
		w.version("Erika's laptop, upstairs", w.naming(named))); err != nil {
		t.Errorf("changing a laptop that names what its writer may not see: %v", err)
	}

	seeing := holding(3, &model.Role{ID: 3, Name: "Computer Maintainer who reads the rest",
		Classes: []model.ClassAccess{{ClassID: w.computer, Level: model.AccessWrite},
			{ClassID: w.location, Level: model.AccessRead}},
		Permissions: []string{model.PermAssetRead, model.PermAssetWrite, model.PermCustomerRead}})

	if _, err := w.items.Create(ctx, seeing, w.computer, w.version("Another laptop", w.naming(named))); err != nil {
		t.Errorf("another laptop naming what its writer reads: %v", err)
	}

	retired, err := w.contacts.Save(ctx, &model.Contact{Name: "Max Muster", Valid: false})
	if err != nil {
		t.Fatal(err)
	}

	w.goneFor(t, unseeing, "Owner", retired.ID)
}
