package service_test

import (
	"context"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A role's reach into the asset classes is kept with it and checked as it is
// saved: a class one by one is a class of the catalog, named once, read or
// maintained; a correction saying nothing of the classes keeps them; and a
// shipped role reaches as it ships - the Superuser and System Admin every class
// maintained, Asset Reader every class read, its Base Permission none - and a
// fixed one keeps that reach.
func TestAClassReachIsKeptWithTheRole(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := newItemWorld(t)
	roles := service.NewRoleApplicationService(f.roleRepo, f.contactRepo).WithCatalog(w.catalog)

	for name, classes := range map[string][]model.ClassAccess{
		"a value of another list": {{ClassID: w.laptop, Level: model.AccessRead}},
		"a class named twice":     {{ClassID: w.computer, Level: model.AccessRead}, {ClassID: w.computer, Level: model.AccessWrite}},
		"no level":                {{ClassID: w.computer}},
		"a level there is not":    {{ClassID: w.computer, Level: "everything"}},
	} {
		_, err := roles.CreateRole(ctx, command.CreateRoleCommand{
			Name: "Refused", Classes: classes, Permissions: []string{model.PermAssetRead},
		})
		if apperror.KindOf(err) != apperror.KindInvalid {
			t.Errorf("a role reaching %s was answered %v; want it refused", name, err)
		}
	}

	made, err := roles.CreateRole(ctx, command.CreateRoleCommand{
		Name: "Computer Reader", Classes: []model.ClassAccess{{ClassID: w.computer, Level: model.AccessRead}},
		Permissions: []string{model.PermAssetRead},
	})
	if err != nil || len(made.Classes) != 1 || made.Classes[0].ClassID != w.computer {
		t.Fatalf("made reading the computers, the role reaches %v, %v", made, err)
	}

	write := model.AccessWrite
	description := "Reads the computers"

	kept, err := roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: made.ID, Description: &description, AllClasses: &write})
	if err != nil || len(kept.Classes) != 1 || kept.AllClasses != write {
		t.Errorf("a correction of the description and every class kept %v, %v; want the computers kept", kept, err)
	}

	cleared, err := roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: made.ID, Classes: []model.ClassAccess{}})
	if err != nil || len(cleared.Classes) != 0 {
		t.Errorf("an empty list of classes left %v, %v; want none", cleared, err)
	}

	for name, want := range map[string]model.AccessLevel{
		model.RoleSuperuser: model.AccessWrite, model.RoleSystemAdmin: model.AccessWrite,
		model.RoleAssetReader: model.AccessRead, model.RoleAssetReaderBase: "",
	} {
		shipped, err := f.roleRepo.GetByName(ctx, name)
		if err != nil {
			t.Fatal(err)
		}

		if shipped.AllClasses != want {
			t.Errorf("the shipped role %s reaches every class as %q, want %q", name, shipped.AllClasses, want)
		}

		if !shipped.IsFixed() {
			continue
		}

		none := model.AccessLevel("")

		_, err = roles.UpdateRole(ctx, command.UpdateRoleCommand{ID: shipped.ID, AllClasses: &none})
		requireKind(t, err, apperror.KindConflict)
	}
}
