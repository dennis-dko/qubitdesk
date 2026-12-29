package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
)

// A listing asks for the items that are warned of or broken, or for those still
// used, by what the general catalog says a state means - a retired value's items
// among them - and a chart counts the items the listing finds. Where no state can be
// as it asks, or the caller reads none of the classes, nothing is found, rather
// than everything because nothing was left to narrow it by.
func TestAListingAsksForItemsByWhatTheirStatesMean(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)
	caller := w.as(3)

	made := func(name string, deployment, incident uint) {
		t.Helper()

		if _, err := w.items.Create(ctx, caller, w.location, service.ConfigItemVersionCommand{
			Name: name, DeploymentStateID: deployment, IncidentStateID: incident,
		}); err != nil {
			t.Fatalf("making %s: %v", name, err)
		}
	}

	expect := func(says string, caller *service.Principal, filter service.ConfigItemListFilter, want ...string) {
		t.Helper()

		listed, total, err := w.items.List(ctx, caller, filter)
		if err != nil {
			t.Fatalf("%s: %v", says, err)
		}

		names := make([]string, 0, len(listed))
		for _, item := range listed {
			names = append(names, item.Name)
		}

		if !slices.Equal(names, want) || total != uint(len(want)) {
			t.Errorf("%s lists %q of %d, want %q", says, names, total, want)
		}

		counts, err := w.items.Breakdown(ctx, caller, filter)
		if err != nil {
			t.Fatalf("%s, counted: %v", says, err)
		}

		var counted uint
		for _, count := range counts {
			counted += count.Items
		}

		if counted != uint(len(want)) {
			t.Errorf("%s is counted as %d, want %d", says, counted, len(want))
		}
	}

	made("Office", w.production, w.operational)
	expect("what is critical while no state says so", caller, service.ConfigItemListFilter{Critical: true})

	state := func(class, name, functionality string) *model.CatalogItem {
		t.Helper()

		saved, err := w.catalog.Save(ctx, &model.CatalogItem{Class: class, Name: name, Functionality: functionality, Valid: true})
		if err != nil {
			t.Fatalf("adding %s: %v", name, err)
		}

		return saved
	}

	warned := state(model.CatalogIncidentState, "warning", "warning")
	broken := state(model.CatalogIncidentState, "incident", "incident")
	sold := state(model.CatalogDeploymentState, "retired", "postproductive")

	made("Depot", w.production, broken.ID)
	made("Pier", w.planned, warned.ID)
	made("Old depot", sold.ID, broken.ID)

	broken.Valid = false
	if _, err := w.catalog.Update(ctx, broken); err != nil {
		t.Fatalf("retiring a state: %v", err)
	}

	expect("everything", caller, service.ConfigItemListFilter{}, "Depot", "Office", "Old depot", "Pier")
	expect("what is critical", caller, service.ConfigItemListFilter{Critical: true}, "Depot", "Old depot", "Pier")
	expect("what is in use", caller, service.ConfigItemListFilter{InUse: true}, "Depot", "Office", "Pier")
	expect("what is critical and in use", caller, service.ConfigItemListFilter{Critical: true, InUse: true}, "Depot", "Pier")
	expect("what is critical and warned of", caller,
		service.ConfigItemListFilter{Critical: true, IncidentStateIDs: []uint{warned.ID, w.operational}}, "Pier")
	expect("what is critical and works", caller,
		service.ConfigItemListFilter{Critical: true, IncidentStateIDs: []uint{w.operational}})
	expect("what is sold and in use", caller,
		service.ConfigItemListFilter{InUse: true, DeploymentStateIDs: []uint{sold.ID}})
	expect("what holds two words, the other way round", caller, service.ConfigItemListFilter{Search: " DEPOT old "}, "Old depot")
	expect("what holds one of two words", caller, service.ConfigItemListFilter{Search: "depot new"})
	expect("what holds anything between two parts", caller, service.ConfigItemListFilter{Search: "o*d de*t"}, "Old depot")

	listed, _, err := w.items.List(ctx, caller, service.ConfigItemListFilter{Search: "pier"})
	if err != nil {
		t.Fatal(err)
	}

	expect("a number as the screen writes it", caller, service.ConfigItemListFilter{Search: "A#" + listed[0].Number}, "Pier")
	expect("a number and a word", caller, service.ConfigItemListFilter{Search: "a#" + listed[0].Number + " pier"}, "Pier")
	expect("the sign before a number alone", caller, service.ConfigItemListFilter{Search: "A#"})

	computers := holding(5, &model.Role{ID: 2, Name: "Computer Reader", Permissions: []string{model.PermAssetRead},
		Classes: []model.ClassAccess{{ClassID: w.computer, Level: model.AccessRead}}})
	expect("the places, to whoever reads the computers", computers, service.ConfigItemListFilter{ClassIDs: []uint{w.location}})
	expect("everything, to whoever reads the computers", computers, service.ConfigItemListFilter{})
}

// The items are ordered by a class or a state as the reader reads it: German puts
// what works before what is broken, which English puts the other way round. What
// they cannot be ordered by is refused.
func TestItemsAreOrderedAsTheirReaderReadsThem(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)

	broken, err := w.catalog.Save(ctx, &model.CatalogItem{Class: model.CatalogIncidentState, Name: "incident",
		Functionality: "incident", Valid: true})
	if err != nil {
		t.Fatal(err)
	}

	for name, incident := range map[string]uint{"Works": w.operational, "Broken": broken.ID} {
		if _, err := w.items.Create(ctx, w.as(3), w.location, service.ConfigItemVersionCommand{
			Name: name, DeploymentStateID: w.planned, IncidentStateID: incident,
		}); err != nil {
			t.Fatalf("making %q: %v", name, err)
		}
	}

	for language, want := range map[string][]string{
		"en": {"Broken", "Works"},
		"de": {"Works", "Broken"},
	} {
		caller := w.as(3)
		caller.User.Language = language

		listed, _, err := w.items.List(ctx, caller,
			service.ConfigItemListFilter{Sort: repository.ConfigItemSort{By: repository.ItemsByIncidentState}})
		if err != nil {
			t.Fatal(err)
		}

		names := make([]string, 0, len(listed))
		for _, item := range listed {
			names = append(names, item.Name)
		}

		if !slices.Equal(names, want) {
			t.Errorf("a reader of %q has the items by their state as %q, want %q", language, names, want)
		}
	}

	_, _, err = w.items.List(ctx, w.as(3), service.ConfigItemListFilter{Sort: repository.ConfigItemSort{By: "colour"}})
	invalidFields(t, err, "sort")
}

// A search for more than it looks for is refused, by the parameter that asked for it, in a
// listing and in the counts of one.
func TestASearchForTooManyWordsOfAnItemIsRefused(t *testing.T) {
	ctx := context.Background()
	w := newItemWorld(t)

	for says, search := range map[string]string{
		"eleven words": strings.Repeat("word ", 11),
		"a long one":   strings.Repeat("x", 256),
	} {
		_, _, err := w.items.List(ctx, w.as(3), service.ConfigItemListFilter{Search: search})
		invalidFields(t, err, "q")

		if _, err = w.items.Breakdown(ctx, w.as(3), service.ConfigItemListFilter{Search: search}); err == nil {
			t.Errorf("%s are counted; want them refused", says)
		}
	}

	if _, _, err := w.items.List(ctx, w.as(3), service.ConfigItemListFilter{Search: strings.Repeat("word ", 10)}); err != nil {
		t.Errorf("a search for ten words is refused: %v", err)
	}
}
