package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// holding is a principal holding the one role given, signed in as the account
// with this id.
func holding(id uint, role *model.Role) *service.Principal {
	return &service.Principal{
		User: &model.User{ID: id, RoleID: role.ID}, Role: role, Roles: []*model.Role{role}, Permissions: role.Permissions,
	}
}

// An asset class is reached as the caller's roles say, as a team is: through
// reaching every class or through the class itself, the furthest winning. An
// item of a class not reached is not found, listed or not; one of a class only
// read is not changed and not deleted, and is not found for either; and an
// item is made only in a class the caller maintains: a class only read is
// refused as read only, and a class not reached is no class at all, as one
// that is not there.
func TestAnAssetClassIsReachedAsTheRolesSay(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)

	everything := holding(1, &model.Role{ID: 1, Name: "Asset Maintainer", AllClasses: model.AccessWrite,
		Permissions: []string{model.PermAssetRead, model.PermAssetWrite}})
	computers := holding(2, &model.Role{ID: 2, Name: "Computer Reader",
		Classes:     []model.ClassAccess{{ClassID: w.computer, Level: model.AccessRead}},
		Permissions: []string{model.PermAssetRead, model.PermAssetWrite}})
	places := holding(3, &model.Role{ID: 3, Name: "Location Maintainer",
		Classes:     []model.ClassAccess{{ClassID: w.location, Level: model.AccessWrite}},
		Permissions: []string{model.PermAssetRead, model.PermAssetWrite}})

	laptop, err := w.items.Create(ctx, everything, w.computer, w.version("Erika's laptop", w.laptopData()))
	if err != nil {
		t.Fatalf("making the laptop: %v", err)
	}

	office, err := w.items.Create(ctx, places, w.location, w.version("Office", nil))
	if err != nil {
		t.Fatalf("the location maintainer making a location: %v", err)
	}

	if office.Version.CreatedBy != 3 {
		t.Errorf("the office was written by %d, want the caller", office.Version.CreatedBy)
	}

	names := func(caller *service.Principal) []string {
		listed, _, err := w.items.List(ctx, caller, service.ConfigItemListFilter{})
		if err != nil {
			t.Fatal(err)
		}

		var all []string
		for _, item := range listed {
			all = append(all, item.Name)
		}

		slices.Sort(all)

		return all
	}

	if got := names(everything); !slices.Equal(got, []string{"Erika's laptop", "Office"}) {
		t.Errorf("reaching every class lists %v", got)
	}

	if got := names(computers); !slices.Equal(got, []string{"Erika's laptop"}) {
		t.Errorf("reading the computers lists %v; want the laptop alone", got)
	}

	if _, err := w.items.Get(ctx, computers, office.Item.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("a location read by whoever reads only the computers answered %v; want it not found", err)
	}

	if _, err := w.items.Versions(ctx, computers, office.Item.ID); apperror.KindOf(err) != apperror.KindNotFound {
		t.Errorf("a location's versions read by whoever reads only the computers answered %v; want not found", err)
	}

	if _, err := w.items.Get(ctx, computers, laptop.Item.ID); err != nil {
		t.Errorf("the laptop read by whoever reads the computers: %v", err)
	}

	data := w.laptopData()
	data["Vendor"] = []model.AttributeValue{{Value: "Globex"}}

	_, err = w.items.AddVersion(ctx, computers, laptop.Item.ID, w.version("Erika's laptop", data))
	requireKind(t, err, apperror.KindNotFound)

	requireKind(t, w.items.Delete(ctx, computers, laptop.Item.ID), apperror.KindNotFound)

	_, err = w.items.Create(ctx, computers, w.computer, w.version("Another laptop", w.laptopData()))
	requireKind(t, err, apperror.KindConflict)

	_, err = w.items.Create(ctx, computers, w.location, w.version("Cellar", nil))
	invalidFields(t, err, "classId")

	if _, err := w.items.AddVersion(ctx, places, office.Item.ID, w.version("Head office", nil)); err != nil {
		t.Errorf("the location maintainer changing the office: %v", err)
	}

	if err := w.items.Delete(ctx, places, office.Item.ID); err != nil {
		t.Errorf("the location maintainer deleting the office: %v", err)
	}
}
