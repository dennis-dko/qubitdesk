package sqldb_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/domain/repository"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// value is an attribute's occurrences holding these values.
func value(values ...string) []model.AttributeValue {
	occurrences := make([]model.AttributeValue, 0, len(values))
	for _, value := range values {
		occurrences = append(occurrences, model.AttributeValue{Value: value})
	}

	return occurrences
}

// The items naming a contact or an organisation are those whose newest version
// does, in an attribute of that type of the definition it was written under: at
// whatever level, whichever of its occurrences, and either of the two where both
// are asked for. The same number in an attribute of another type names nobody. The
// database and the store the service's own cases read are held to the same
// answers.
func TestItemsAreListedByWhomTheyName(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	inMemory := memory.NewClassDefinitionRepository()
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

	// Classes no installation has, so that what ships has no part in the answers.
	const computers, places = uint(9001), uint(9002)

	attribute := func(key string, kind model.AttributeType, sub ...model.ClassAttribute) model.ClassAttribute {
		return model.ClassAttribute{Key: key, Name: key, Type: kind, CountMax: 5, Sub: sub}
	}

	for name, stores := range map[string]struct {
		items       repository.ConfigItemRepository
		definitions repository.ClassDefinitionRepository
	}{
		"the database": {sqldb.NewConfigItemRepository(db, sqldb.DialectSQLite),
			sqldb.NewClassDefinitionRepository(db, sqldb.DialectSQLite)},
		"memory": {memory.NewConfigItemRepository(inMemory), inMemory},
	} {
		t.Run(name, func(t *testing.T) {
			defined := func(class uint, attributes ...model.ClassAttribute) uint {
				definition, err := stores.definitions.Add(ctx, &model.ClassDefinition{ClassID: class,
					Attributes: attributes, CreatedAt: at})
				if err != nil {
					t.Fatalf("define class %d: %v", class, err)
				}

				return definition.ID
			}

			owned := defined(computers,
				attribute("SectionOwner", model.AttributeSection,
					attribute("OwnerOrganisation", model.AttributeOrganisation),
					attribute("OwnerContact", model.AttributeContact)),
				attribute("Zone", model.AttributeText))
			kept := defined(places,
				attribute("ContactRole", model.AttributeText, attribute("Contact", model.AttributeContact)))
			// The class later calls its owner by name, under the same key.
			written := defined(computers, attribute("SectionOwner", model.AttributeSection,
				attribute("OwnerContact", model.AttributeText)))

			owner := func(data model.AttributeData) model.AttributeData {
				return model.AttributeData{"SectionOwner": {{Sub: data}}}
			}

			made := func(class, definition uint, name string, data model.AttributeData) *model.ConfigItem {
				item, err := stores.items.Create(ctx, &model.ConfigItem{ClassID: class, Name: name, CreatedAt: at},
					&model.ConfigItemVersion{DefinitionID: definition, Name: name, Data: data, CreatedAt: at},
					func(id uint) string { return fmt.Sprintf("8%05d", id) })
				if err != nil {
					t.Fatalf("make %s: %v", name, err)
				}

				return item
			}

			made(computers, owned, "Laptop", owner(model.AttributeData{
				"OwnerContact": value("4"), "OwnerOrganisation": value("2")}))
			made(computers, owned, "Shared screen", owner(model.AttributeData{"OwnerContact": value("9", "4")}))
			made(places, kept, "Depot", model.AttributeData{"ContactRole": {{Value: "Keys",
				Sub: model.AttributeData{"Contact": value("4")}}}})
			made(computers, owned, "Oven", owner(model.AttributeData{"OwnerOrganisation": value("2")}))

			zoned := owner(model.AttributeData{"OwnerContact": value("9")})
			zoned["Zone"] = value("4")
			made(computers, owned, "In zone 4", zoned)
			made(computers, owned, "Owned by 44", owner(model.AttributeData{"OwnerContact": value("44")}))
			made(computers, owned, "Of organisation 4", owner(model.AttributeData{"OwnerOrganisation": value("4")}))
			made(computers, written, "Owner written as 4", owner(model.AttributeData{"OwnerContact": value("4")}))

			handed := made(computers, owned, "Handed on", owner(model.AttributeData{"OwnerContact": value("4")}))

			if _, err := stores.items.AddVersion(ctx, &model.ConfigItemVersion{ItemID: handed.ID, DefinitionID: owned,
				Name: handed.Name, Data: owner(model.AttributeData{"OwnerContact": value("9")}), CreatedAt: at}, 0); err != nil {
				t.Fatalf("hand the item on: %v", err)
			}

			for _, asked := range []struct {
				says   string
				filter repository.ConfigItemFilter
				want   []string
				total  uint
			}{
				{"a contact", repository.ConfigItemFilter{ContactID: 4}, []string{"Depot", "Laptop", "Shared screen"}, 3},
				{"an organisation", repository.ConfigItemFilter{OrganisationID: 2}, []string{"Laptop", "Oven"}, 2},
				{"either of them", repository.ConfigItemFilter{ContactID: 4, OrganisationID: 2},
					[]string{"Depot", "Laptop", "Oven", "Shared screen"}, 4},
				{"the second page", repository.ConfigItemFilter{ContactID: 4, OrganisationID: 2, Limit: 3, Page: 2},
					[]string{"Shared screen"}, 4},
				{"a page past the last", repository.ConfigItemFilter{ContactID: 4, Limit: 3, Page: 3}, nil, 3},
				{"of one class", repository.ConfigItemFilter{ContactID: 4, ClassIDs: []uint{places}}, []string{"Depot"}, 1},
				{"by its name", repository.ConfigItemFilter{ContactID: 4, Words: []string{"lap"}}, []string{"Laptop"}, 1},
				{"somebody no item names", repository.ConfigItemFilter{ContactID: 77, OrganisationID: 77}, nil, 0},
				{"the last name first", repository.ConfigItemFilter{ContactID: 4,
					Sort: repository.ConfigItemSort{Descending: true}}, []string{"Shared screen", "Laptop", "Depot"}, 3},
				{"the computers first", repository.ConfigItemFilter{ContactID: 4, Limit: 2, Sort: repository.ConfigItemSort{
					By: repository.ItemsByClass, Order: []uint{computers, places}}}, []string{"Laptop", "Shared screen"}, 3},
			} {
				if asked.filter.Limit == 0 {
					asked.filter.Limit = 50
				}

				listed, total, err := stores.items.List(ctx, asked.filter)
				if err != nil {
					t.Fatalf("%s: %v", asked.says, err)
				}

				var names []string
				for _, item := range listed {
					names = append(names, item.Name)
				}

				if !slices.Equal(names, asked.want) || total != asked.total {
					t.Errorf("%s: listed %q of %d, want %q of %d", asked.says, names, total, asked.want, asked.total)
				}
			}

			counts, err := stores.items.Breakdown(ctx, repository.ConfigItemFilter{ContactID: 4})
			if err != nil {
				t.Fatal(err)
			}

			if want := []model.ConfigItemCount{{ClassID: computers, Items: 2}, {ClassID: places, Items: 1}}; !slices.Equal(counts, want) {
				t.Errorf("the items naming the contact are counted as %+v, want %+v", counts, want)
			}
		})
	}
}
