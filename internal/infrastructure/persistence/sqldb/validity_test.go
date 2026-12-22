package sqldb_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/sqldb"
)

// Every repository of an entry that keeps validity keeps all three states: an
// entry saved invalid for a while reads back so, and made valid reads back
// valid and no longer withdrawn - written and read through each repository's
// own statements, which name the columns one by one.
func TestEveryEntryKeepsItsValidityInAllThreeStates(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)
	d := sqldb.DialectSQLite

	for _, each := range []struct {
		name  string
		repo  any
		entry any
	}{
		{"calendars", sqldb.NewCalendarRepository(db, d), &model.Calendar{Name: "Night shift", Zone: "UTC"}},
		{"general_catalog", sqldb.NewGeneralCatalogRepository(db, d), &model.CatalogItem{Class: "ITSM::Core::Impact", Name: "6 tiny"}},
		{"contacts", sqldb.NewContactRepository(db, d), &model.Contact{LastName: "Krüger", Name: "Krüger"}},
		{"organisations", sqldb.NewOrganisationRepository(db, d), &model.Organisation{Name: "Acme"}},
		{"dynamic_fields", sqldb.NewDynamicFieldRepository(db, d),
			&model.DynamicField{Name: "Shoe", Label: "Shoe", Object: model.FieldOnTicket, Type: model.DynamicText}},
		{"exec_plans", sqldb.NewExecPlanRepository(db, d), &model.ExecPlan{Name: "Nightly", Type: model.PlanTimeBased}},
		{"faq_categories", sqldb.NewFAQCategoryRepository(db, d), &model.FAQCategory{Name: "Printers"}},
		{"faq_articles", sqldb.NewFAQArticleRepository(db, d), &model.FAQArticle{CategoryID: 1, Title: "Paper", Body: "Load it."}},
		{"jobs", sqldb.NewJobRepository(db, d), &model.Job{Name: "Close the old"}},
		{"macros", sqldb.NewMacroRepository(db, d), &model.Macro{Name: "Take over"}},
		{"mail_filters", sqldb.NewMailFilterRepository(db, d), &model.MailFilter{Name: "Spam"}},
		{"mail_oauth_profiles", sqldb.NewMailOAuthProfileRepository(db, d), &model.MailOAuthProfile{Name: "Tenant"}},
		{"notification_definitions", sqldb.NewNotificationDefinitionRepository(db, d), &model.NotificationDefinition{Name: "Told"}},
		{"queues", sqldb.NewQueueRepository(db, d), &model.Queue{Name: "Night desk"}},
		{"response_templates", sqldb.NewResponseTemplateRepository(db, d), &model.ResponseTemplate{Name: "Thanks"}},
		{"service_levels", sqldb.NewServiceLevelRepository(db, d), &model.ServiceLevel{Name: "Bronze"}},
		{"system_addresses", sqldb.NewSystemAddressRepository(db, d), &model.SystemAddress{Address: "night@example.com"}},
		{"ticket_priorities", sqldb.NewTicketPriorityRepository(db, d), &model.TicketPriority{Name: "6 whenever", Level: 5}},
		{"ticket_states", sqldb.NewTicketStateRepository(db, d), &model.TicketState{Name: "parked", Type: model.StateTypeOpen}},
		{"ticket_types", sqldb.NewTicketTypeRepository(db, d), &model.TicketType{Name: "Night request"}},
	} {
		t.Run(each.name, func(t *testing.T) {
			set := func(entry reflect.Value, valid, forNow bool) {
				entry.Elem().FieldByName("Valid").SetBool(valid)
				entry.Elem().FieldByName("InvalidForNow").SetBool(forNow)
			}

			call := func(method string, args ...any) reflect.Value {
				in := []reflect.Value{reflect.ValueOf(ctx)}
				for _, arg := range args {
					in = append(in, reflect.ValueOf(arg))
				}

				out := reflect.ValueOf(each.repo).MethodByName(method).Call(in)
				if err, _ := out[len(out)-1].Interface().(error); err != nil {
					t.Fatalf("%s: %v", method, err)
				}

				return out[0]
			}

			validity := func(entry reflect.Value) model.Validity {
				return model.ValidityOf(entry.Elem().FieldByName("Valid").Bool(),
					entry.Elem().FieldByName("InvalidForNow").Bool())
			}

			entry := reflect.ValueOf(each.entry)
			set(entry, false, true)

			saved := call("Save", each.entry)
			id := uint(saved.Elem().FieldByName("ID").Uint())

			if read := call("GetByID", id); validity(read) != model.ValidityInvalidForNow {
				t.Errorf("saved invalid for a while, it reads back %q", validity(read))
			}

			set(saved, true, false)
			call("Update", saved.Interface())

			if read := call("GetByID", id); validity(read) != model.ValidityValid {
				t.Errorf("made valid, it reads back %q", validity(read))
			}

			set(saved, false, true)
			call("Update", saved.Interface())

			if read := call("GetByID", id); validity(read) != model.ValidityInvalidForNow {
				t.Errorf("withdrawn for a while again, it reads back %q", validity(read))
			}
		})
	}
}
