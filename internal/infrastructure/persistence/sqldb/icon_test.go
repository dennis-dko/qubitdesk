package sqldb_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// Every entry that has an icon keeps it - a drawing in its colour, a picture,
// or none - written and read through each repository's own statements, which
// name the columns one by one.
func TestEveryEntryWithAnIconKeepsIt(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	d := sqldb.DialectSQLite

	for _, each := range []struct {
		name  string
		repo  any
		entry any
	}{
		{"faq_categories", sqldb.NewFAQCategoryRepository(db, d), &model.FAQCategory{Name: "Printers"}},
		{"general_catalog", sqldb.NewGeneralCatalogRepository(db, d), &model.CatalogItem{Class: "ITSM::Core::Impact", Name: "6 tiny"}},
		{"queues", sqldb.NewQueueRepository(db, d), &model.Queue{Name: "Night desk"}},
		{"ticket_priorities", sqldb.NewTicketPriorityRepository(db, d), &model.TicketPriority{Name: "6 whenever", Level: 6}},
		{"ticket_states", sqldb.NewTicketStateRepository(db, d), &model.TicketState{Name: "parked", Type: model.StateTypeOpen}},
		{"ticket_types", sqldb.NewTicketTypeRepository(db, d), &model.TicketType{Name: "Night request"}},
	} {
		t.Run(each.name, func(t *testing.T) {
			call := func(method string, arg any) reflect.Value {
				out := reflect.ValueOf(each.repo).MethodByName(method).
					Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(arg)})
				if err, _ := out[len(out)-1].Interface().(error); err != nil {
					t.Fatalf("%s: %v", method, err)
				}

				return out[0]
			}

			iconOf := func(entry reflect.Value) reflect.Value { return entry.Elem().FieldByName("Icon") }

			drawn := model.Icon{Name: "clock", Tone: "violet"}
			iconOf(reflect.ValueOf(each.entry)).Set(reflect.ValueOf(drawn))

			saved := call("Save", each.entry)
			id := uint(saved.Elem().FieldByName("ID").Uint())

			if read := iconOf(call("GetByID", id)).Interface(); read != drawn {
				t.Errorf("saved with %+v, it reads back with %+v", drawn, read)
			}

			for _, icon := range []model.Icon{{Picture: "data:image/png;base64,iVBORw0KGgo="}, {Name: "dot"}, {}} {
				iconOf(saved).Set(reflect.ValueOf(icon))
				call("Update", saved.Interface())

				if read := iconOf(call("GetByID", id)).Interface(); read != icon {
					t.Errorf("changed to %+v, it reads back with %+v", icon, read)
				}
			}
		})
	}
}

// A new installation is drawn from its first day: everything its tickets are
// sorted by, its teams, the knowledge base's category, and every list of the
// general catalog whose values are told apart on a screen. A drawing there is
// none of would be a row with a hole in it.
func TestWhatAnInstallationShipsWithIsDrawn(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	d := sqldb.DialectSQLite

	drawn := map[string]model.Icon{}

	states, err := sqldb.NewTicketStateRepository(db, d).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, state := range states {
		drawn["state "+state.Name] = state.Icon
	}

	priorities, err := sqldb.NewTicketPriorityRepository(db, d).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, priority := range priorities {
		drawn["priority "+priority.Name] = priority.Icon
	}

	types, err := sqldb.NewTicketTypeRepository(db, d).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, kind := range types {
		drawn["type "+kind.Name] = kind.Icon
	}

	queues, err := sqldb.NewQueueRepository(db, d).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, queue := range queues {
		drawn["queue "+queue.Name] = queue.Icon
	}

	categories, err := sqldb.NewFAQCategoryRepository(db, d).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, category := range categories {
		drawn["category "+category.Name] = category.Icon
	}

	items, err := sqldb.NewGeneralCatalogRepository(db, d).Items(ctx, "")
	if err != nil {
		t.Fatal(err)
	}

	// The lists whose values are read as words alone.
	inWords := map[string]bool{
		"ITSM::ConfigItem::Software::LicenceType": true,
		"ITSM::ChangeManagement::Category":        true,
		"ITSM::ChangeManagement::Impact":          true,
	}

	// The values no drawing is like, which go by their name.
	without := map[string]bool{
		"ITSM::ConfigItem::Computer::Type other":  true,
		"ITSM::ConfigItem::Hardware::Type beamer": true, "ITSM::ConfigItem::Hardware::Type docking-station": true,
		"ITSM::ConfigItem::Hardware::Type other": true,
		"ITSM::ConfigItem::Location::Type floor": true, "ITSM::ConfigItem::Location::Type outlet": true,
		"ITSM::ConfigItem::Location::Type it-facility": true, "ITSM::ConfigItem::Location::Type other": true,
		"ITSM::ConfigItem::Network::Type other":  true,
		"ITSM::ConfigItem::Software::Type other": true,
	}

	for _, item := range items {
		if !inWords[item.Class] {
			drawn[item.Class+" "+item.Name] = item.Icon
		}
	}

	if len(drawn) < 100 {
		t.Fatalf("found %d shipped entries; this test is reading nothing", len(drawn))
	}

	for entry, icon := range drawn {
		if without[entry] != (icon == model.Icon{}) {
			t.Errorf("%s ships with %+v", entry, icon)
		}

		if !icon.Kept() {
			t.Errorf("%s ships with %+v, which there is no drawing for", entry, icon)
		}
	}
}

// An installation in use is drawn by the names its entries ship under: what it
// has renamed is its own and stays as it was, with no icon somebody would have
// to wonder about.
func TestARenamedEntryIsNotGivenTheIconOfWhatItWas(t *testing.T) {
	ctx := context.Background()
	db, before, after := splitChain(t, 20261228010000)

	before()

	if _, err := db.ExecContext(ctx, "UPDATE ticket_states SET name = 'discarded' WHERE name = 'removed'"); err != nil {
		t.Fatal(err)
	}

	after()

	states, err := sqldb.NewTicketStateRepository(db, sqldb.DialectSQLite).GetAll(ctx)
	if err != nil {
		t.Fatal(err)
	}

	drawn := map[string]model.Icon{}
	for _, state := range states {
		drawn[state.Name] = state.Icon
	}

	if drawn["discarded"] != (model.Icon{}) {
		t.Errorf("the state the installation renamed was given %+v", drawn["discarded"])
	}

	if want := (model.Icon{Name: "letter-open", Tone: "blue"}); drawn["open"] != want {
		t.Errorf("open was given %+v, want %+v", drawn["open"], want)
	}
}
