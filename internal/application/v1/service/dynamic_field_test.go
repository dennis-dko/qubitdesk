package service_test

import (
	"context"
	"slices"
	"testing"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
	"github.com/dennis-dko/qubitdesk/internal/support/apperror"
)

// A dynamic field is checked whole as it is saved: a name that identifies it,
// a kind of record and a type there are, options for a selection and none for
// anything else, and a bound only a text takes. Its name, its record and its
// type stay as it was made, and a field records hold values of is retired
// rather than deleted.
func TestADynamicFieldIsCheckedAsItIsSaved(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewDynamicFieldRepository()
	fields := service.NewDynamicFieldApplicationService(repo)

	device, err := fields.Create(ctx, command.DynamicFieldCommand{
		Name: ptr("Device"), Label: ptr(" Device "), Object: ptr("ticket"), Type: ptr("selection"),
		Options: &[]command.FieldOptionCommand{{Key: "laptop", Label: "Laptop"}, {Key: "desktop", Label: "Desktop"}},
	})
	if err != nil || device.Label != "Device" || !device.Valid || len(device.Options) != 2 {
		t.Fatalf("the field was kept as %+v, %v", device, err)
	}

	for _, tc := range []struct {
		name  string
		cmd   command.DynamicFieldCommand
		field string
	}{
		{"no name", command.DynamicFieldCommand{Label: ptr("x"), Object: ptr("ticket"), Type: ptr("text")}, "name"},
		{"a name that is no identifier", command.DynamicFieldCommand{
			Name: ptr("Asset tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("text"),
		}, "name"},
		{"a record there is not", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("invoice"), Type: ptr("text"),
		}, "object"},
		{"a type there is not", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("colour"),
		}, "type"},
		{"a selection of nothing", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("selection"),
		}, "options"},
		{"options on a text", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("text"),
			Options: &[]command.FieldOptionCommand{{Key: "a", Label: "A"}},
		}, "options"},
		{"a key twice", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("selection"),
			Options: &[]command.FieldOptionCommand{{Key: "a", Label: "A"}, {Key: "a", Label: "B"}},
		}, "options"},
		{"a bound on a date", command.DynamicFieldCommand{
			Name: ptr("Due"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("date"), MaxLength: ptr(10),
		}, "maxLength"},
		{"no label", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr(" "), Object: ptr("ticket"), Type: ptr("text"),
		}, "label"},
		{"a place past any form", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("text"), Position: ptr(1 << 40),
		}, "position"},
		{"a place before the first", command.DynamicFieldCommand{
			Name: ptr("Tag"), Label: ptr("x"), Object: ptr("ticket"), Type: ptr("text"), Position: ptr(-1),
		}, "position"},
	} {
		_, err := fields.Create(ctx, tc.cmd)
		invalidFields(t, err, tc.field)
	}

	_, err = fields.Create(ctx, command.DynamicFieldCommand{
		Name: ptr("Device"), Label: ptr("Again"), Object: ptr("contact"), Type: ptr("text"),
	})
	refusedWith(t, err, "fieldNameTaken")

	_, err = fields.Update(ctx, device.ID, command.DynamicFieldCommand{Type: ptr("text")})
	invalidFields(t, err, "type")

	repo.UseInRecords(device.ID, 3)
	refusedWith(t, fields.Delete(ctx, device.ID), "fieldInUse")
}

// A ticket is opened and changed with its dynamic fields' values: each checked
// against its field, written into the history as the field's label and what
// it held and holds, cleared by nothing, and refused by the field's name where
// the field is not kept on tickets, or is no longer offered and the ticket
// does not hold it already.
func TestATicketKeepsItsDynamicFields(t *testing.T) {
	ctx := context.Background()
	f := newTicketFixture(t)
	repo := memory.NewDynamicFieldRepository()
	tickets := f.tickets.WithDynamicFields(repo)

	_, _ = repo.Save(ctx, &model.DynamicField{Name: "Device", Label: "Device", Object: model.FieldOnTicket,
		Type: model.DynamicSelection, Valid: true,
		Options: []model.FieldOption{{Key: "laptop", Label: "Laptop"}, {Key: "desktop", Label: "Desktop"}}})
	retired, _ := repo.Save(ctx, &model.DynamicField{Name: "Old", Label: "Old", Object: model.FieldOnTicket,
		Type: model.DynamicText})
	_, _ = repo.Save(ctx, &model.DynamicField{Name: "Customer", Label: "Customer number",
		Object: model.FieldOnContact, Type: model.DynamicText, Valid: true})

	opened, err := tickets.CreateTicket(ctx, f.agent, command.CreateTicketCommand{
		Title: ptr("Printer"), QueueID: &f.desk.ID, Body: ptr("It jams."),
		Fields: map[string][]string{"Device": {"laptop"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if named, _ := tickets.NamedFields(ctx, opened); !slices.Equal(named["Device"], []string{"laptop"}) {
		t.Fatalf("the ticket opened with the fields %v; want its device", named)
	}

	for name, values := range map[string][]string{
		"Device": {"tablet"}, "Customer": {"C-1"}, "Old": {"x"}, "Missing": {"x"},
	} {
		_, err := tickets.UpdateTicket(ctx, f.agent, opened.ID, command.UpdateTicketCommand{
			Fields: map[string][]string{name: values},
		})
		invalidFields(t, err, "fields."+name)
	}

	changed, err := tickets.UpdateTicket(ctx, f.agent, opened.ID, command.UpdateTicketCommand{
		Fields: map[string][]string{"Device": {"desktop"}, "Old": {}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if named, _ := tickets.NamedFields(ctx, changed); !slices.Equal(named["Device"], []string{"desktop"}) || len(named) != 1 {
		t.Errorf("the ticket's fields read %v; want the desktop alone", named)
	}

	history, err := f.repo.History(ctx, opened.ID)
	if err != nil {
		t.Fatal(err)
	}

	last := history[len(history)-1]
	if last.Event != model.HistoryField || last.OldValue != "Device: Laptop" || last.NewValue != "Device: Desktop" {
		t.Errorf("the history ends with %+v; want the device changed, in its words", last)
	}

	cleared, err := tickets.UpdateTicket(ctx, f.agent, opened.ID, command.UpdateTicketCommand{
		Fields: map[string][]string{"Device": {}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if named, _ := tickets.NamedFields(ctx, cleared); len(named) != 0 {
		t.Errorf("after clearing the device the ticket's fields read %v", named)
	}

	if retired.Valid {
		t.Fatal("the retired field was kept offered")
	}
}

// A job's filter asks a dynamic field of tickets by its name, as the field
// takes it: one of its options, a text, a tick or whether it holds anything.
// A field there is not, one of contacts, an operator the field is not compared
// by and an option it does not offer are refused - and without the fields at
// all, any condition on one is.
func TestAJobAsksADynamicFieldAsTheFieldTakesIt(t *testing.T) {
	ctx := context.Background()
	fields := memory.NewDynamicFieldRepository()
	queues := memory.NewQueueRepository()
	macros := memory.NewMacroRepository()

	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Device", Label: "Device", Object: model.FieldOnTicket,
		Type: model.DynamicSelection, Options: []model.FieldOption{{Key: "laptop", Label: "Laptop"}}, Valid: true})
	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Serial", Label: "Serial", Object: model.FieldOnTicket,
		Type: model.DynamicText, Valid: true})
	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Account", Label: "Account", Object: model.FieldOnContact,
		Type: model.DynamicText, Valid: true})
	escalate, _ := macros.Save(ctx, &model.Macro{Name: "Escalate", Valid: true})

	refs := service.MacroReferences{
		Catalog: service.TicketCatalogRepositories{
			States: memory.NewTicketStateRepository(), Priorities: memory.NewTicketPriorityRepository(),
			Types: memory.NewTicketTypeRepository(),
		},
		Queues: queues, Fields: fields,
	}
	jobs := service.NewJobApplicationService(memory.NewJobRepository(), macros, memory.NewExecPlanRepository(), refs)

	asking := func(field, operator string, values ...string) command.JobCommand {
		return command.JobCommand{Name: ptr(field + " " + operator), MacroIDs: &[]uint{escalate.ID},
			Filter: &command.TicketFilterCommand{Groups: []command.TicketConditionGroupCommand{{
				Conditions: []command.TicketConditionCommand{{Field: field, Operator: operator, Values: values}},
			}}}}
	}

	for _, sent := range []command.JobCommand{
		asking("dynamic.Device", "in", "laptop"),
		asking("dynamic.Device", "empty"),
		asking("dynamic.Serial", "contains", "SN-"),
	} {
		if _, err := jobs.Create(ctx, sent); err != nil {
			t.Errorf("a job asking %+v was refused: %v", sent.Filter.Groups[0].Conditions[0], err)
		}
	}

	for name, sent := range map[string]command.JobCommand{
		"a field there is not":    asking("dynamic.Missing", "empty"),
		"a field of contacts":     asking("dynamic.Account", "contains", "x"),
		"a text asked as a list":  asking("dynamic.Serial", "in", "x"),
		"an option not offered":   asking("dynamic.Device", "in", "tablet"),
		"a list asked as a text":  asking("dynamic.Device", "contains", "lap"),
		"a tick asked of a list":  asking("dynamic.Device", "is", "true"),
		"a name that is no field": asking("dynamic.", "empty"),
	} {
		_, err := jobs.Create(ctx, sent)
		invalidFields(t, err, "filter")

		if err == nil {
			t.Errorf("%s: the job was kept", name)
		}
	}

	refs.Fields = nil
	blind := service.NewJobApplicationService(memory.NewJobRepository(), macros, memory.NewExecPlanRepository(), refs)

	_, err := blind.Create(ctx, asking("dynamic.Device", "in", "laptop"))
	invalidFields(t, err, "filter")
}

// A macro's step sets a dynamic field of tickets, named by its name and
// offered, to a value the field takes - several of a list one per line, or
// nothing, which clears it. A field there is not, one retired, one of
// contacts, an option the field does not offer and two values of a list that
// holds one are refused as the step's, by the parameter at fault.
func TestAMacroStepSetsAFieldToAValueItTakes(t *testing.T) {
	ctx := context.Background()
	fields := memory.NewDynamicFieldRepository()

	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Device", Label: "Device", Object: model.FieldOnTicket,
		Type: model.DynamicSelection, Valid: true,
		Options: []model.FieldOption{{Key: "laptop", Label: "Laptop"}, {Key: "desktop", Label: "Desktop"}}})
	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Rooms", Label: "Rooms", Object: model.FieldOnTicket,
		Type: model.DynamicMultiselect, Valid: true,
		Options: []model.FieldOption{{Key: "a1", Label: "A1"}, {Key: "b2", Label: "B2"}}})
	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Old", Label: "Old", Object: model.FieldOnTicket,
		Type: model.DynamicText})
	_, _ = fields.Save(ctx, &model.DynamicField{Name: "Account", Label: "Account", Object: model.FieldOnContact,
		Type: model.DynamicText, Valid: true})

	macros := service.NewMacroApplicationService(memory.NewMacroRepository(), service.MacroReferences{
		Catalog: service.TicketCatalogRepositories{
			States: memory.NewTicketStateRepository(), Priorities: memory.NewTicketPriorityRepository(),
			Types: memory.NewTicketTypeRepository(),
		},
		Queues: memory.NewQueueRepository(), Users: memory.NewUserRepository(), Fields: fields,
	})

	setting := func(name string, parameters map[string]string) command.MacroCommand {
		return command.MacroCommand{Name: ptr(name), Actions: &[]command.MacroActionCommand{
			{Type: "DynamicFieldSet", Parameters: parameters},
		}}
	}

	for name, parameters := range map[string]map[string]string{
		"an option":         {"field": "Device", "value": "laptop"},
		"several of a list": {"field": "Rooms", "value": "a1\nb2"},
		"nothing":           {"field": "Device"},
	} {
		if _, err := macros.Create(ctx, setting(name, parameters)); err != nil {
			t.Errorf("a step setting %s was refused: %v", name, err)
		}
	}

	for name, refused := range map[string]struct {
		parameters map[string]string
		field      string
	}{
		"no field":             {map[string]string{"value": "laptop"}, "field"},
		"a field there is not": {map[string]string{"field": "Missing", "value": "x"}, "field"},
		"a field retired":      {map[string]string{"field": "Old", "value": "x"}, "field"},
		"a field of contacts":  {map[string]string{"field": "Account", "value": "x"}, "field"},
		"an option not there":  {map[string]string{"field": "Device", "value": "tablet"}, "value"},
		"two of a single list": {map[string]string{"field": "Device", "value": "laptop\ndesktop"}, "value"},
	} {
		_, err := macros.Create(ctx, setting(name, refused.parameters))

		detail, ok := apperror.Detail(err)
		if !ok || detail.Code != "macroStepInvalid" || len(detail.Values) != 2 || detail.Values[1] != refused.field {
			t.Errorf("%s: answered %v, want step 1 refused for its %s", name, err, refused.field)
		}
	}
}

// A field the installation ships because the code relies on it is internal: it
// is never deleted, whatever its values, and a change to it keeps it internal.
// No request makes a field internal, so every field an administrator adds can
// go again.
func TestAnInternalFieldIsNeverDeleted(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewDynamicFieldRepository()
	fields := service.NewDynamicFieldApplicationService(repo)

	planned, err := repo.Save(ctx, &model.DynamicField{
		Name: "PlanBegin", Label: "Plan Begin", Object: model.FieldOnTicket, Type: model.DynamicDateTime,
		Valid: true, Internal: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	refusedWith(t, fields.Delete(ctx, planned.ID), "fieldInternal")

	if renamed, err := fields.Update(ctx, planned.ID, command.DynamicFieldCommand{Label: ptr("Planned start")}); err != nil ||
		!renamed.Internal || renamed.Label != "Planned start" {
		t.Errorf("the internal field was corrected to %+v, %v; want its new label and still internal", renamed, err)
	}

	made, err := fields.Create(ctx, command.DynamicFieldCommand{
		Name: ptr("Tag"), Label: ptr("Tag"), Object: ptr("ticket"), Type: ptr("text"),
	})
	if err != nil || made.Internal {
		t.Fatalf("an administrator's field was made as %+v, %v; want one that is not internal", made, err)
	}

	if err := fields.Delete(ctx, made.ID); err != nil {
		t.Errorf("deleting an administrator's field was refused: %v", err)
	}
}
