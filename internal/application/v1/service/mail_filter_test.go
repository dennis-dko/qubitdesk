package service_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dennis-dko/qubitdesk/internal/application/v1/command"
	"github.com/dennis-dko/qubitdesk/internal/application/v1/service"
	"github.com/dennis-dko/qubitdesk/internal/domain/model"
	"github.com/dennis-dko/qubitdesk/internal/infrastructure/persistence/memory"
)

// mailFilterFixture is the mail filter service over in-memory tables holding a
// record of each kind a filter can choose, offered or not.
type mailFilterFixture struct {
	filters *service.MailFilterApplicationService
	ids     map[string]uint
}

func newMailFilterFixture(t *testing.T) mailFilterFixture {
	t.Helper()

	ctx := context.Background()
	states := memory.NewTicketStateRepository()
	priorities := memory.NewTicketPriorityRepository()
	types := memory.NewTicketTypeRepository()
	queues := memory.NewQueueRepository()
	users := memory.NewUserRepository()
	roles := memory.NewRoleRepository(users)
	contacts := memory.NewContactRepository()
	organisations := memory.NewOrganisationRepository()
	levels := memory.NewServiceLevelRepository()
	ids := map[string]uint{}

	for _, seed := range []model.TicketState{
		{Name: "open", Type: model.StateTypeOpen, Valid: true},
		{Name: "pending-reminder", Type: model.StateTypePendingReminder, Valid: true},
		{Name: "merged", Type: model.StateTypeMerged, Valid: true},
		{Name: "resolved", Type: model.StateTypeClosed},
	} {
		state, err := states.Save(ctx, &seed)
		if err != nil {
			t.Fatal(err)
		}

		ids[seed.Name] = state.ID
	}

	workers, _ := roles.Save(ctx, &model.Role{Name: "agent", Permissions: []string{model.PermTicketRead, model.PermTicketWrite}})
	readers, _ := roles.Save(ctx, &model.Role{Name: "viewer", Permissions: []string{model.PermTicketRead}})
	agent, _ := users.Save(ctx, &model.User{Name: "Agnes Agent", Email: "agent@example.com", RoleID: workers.ID})
	viewer, _ := users.Save(ctx, &model.User{Name: "Vic Viewer", Email: "viewer@example.com", RoleID: readers.ID})
	gone, _ := users.Save(ctx, &model.User{Name: "Gus Gone", Email: "gone@example.com", RoleID: workers.ID})
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	if err := users.SetAccess(ctx, &model.User{ID: gone.ID, DeactivatedAt: &since}); err != nil {
		t.Fatal(err)
	}

	high, _ := priorities.Save(ctx, &model.TicketPriority{Name: "high", Level: 1, Valid: true})
	low, _ := priorities.Save(ctx, &model.TicketPriority{Name: "low", Level: 5})
	incident, _ := types.Save(ctx, &model.TicketType{Name: "incident", Valid: true})
	desk, _ := queues.Save(ctx, &model.Queue{Name: "Service Desk", Valid: true})
	closed, _ := queues.Save(ctx, &model.Queue{Name: "Old desk"})
	ann, _ := contacts.Save(ctx, &model.Contact{Name: "Ann", Valid: true})
	acme, _ := organisations.Save(ctx, &model.Organisation{Name: "Acme", Valid: true})
	gold, _ := levels.Save(ctx, &model.ServiceLevel{Name: "Gold", Valid: true})
	bronze, _ := levels.Save(ctx, &model.ServiceLevel{Name: "Bronze"})

	for name, id := range map[string]uint{
		"high": high.ID, "low": low.ID, "incident": incident.ID, "desk": desk.ID, "closed desk": closed.ID,
		"agent": agent.ID, "viewer": viewer.ID, "gone": gone.ID, "ann": ann.ID, "acme": acme.ID,
		"gold": gold.ID, "bronze": bronze.ID,
	} {
		ids[name] = id
	}

	return mailFilterFixture{
		filters: service.NewMailFilterApplicationService(memory.NewMailFilterRepository(), service.MailFilterReferences{
			MacroReferences: service.MacroReferences{
				Catalog:   service.TicketCatalogRepositories{States: states, Priorities: priorities, Types: types},
				Customers: service.TicketCustomerRepositories{Contacts: contacts, Organisations: organisations},
				Queues:    queues,
				Users:     users,
				Roles:     roles,
			},
			Levels: levels,
		}),
		ids: ids,
	}
}

// subjectSays is a condition on the subject.
func subjectSays(pattern string) []command.MailConditionCommand {
	return []command.MailConditionCommand{{Header: "Subject", Pattern: pattern}}
}

// A filter is kept with its conditions in order and what it gives, and a
// change that sends conditions or a set writes it whole while one that sends
// neither leaves both as they were.
func TestAMailFilterIsKeptWithItsConditionsAndWhatItGives(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	queue, high := f.ids["desk"], f.ids["high"]

	made, err := f.filters.Create(ctx, command.MailFilterCommand{
		Name: ptr(" 020 Alerts "), Comment: ptr("From the monitoring"),
		Conditions: &[]command.MailConditionCommand{
			{Header: " From ", Pattern: " alerts@monitor.example ", Address: true},
			{Header: "Subject", Pattern: "^CRITICAL", Negate: false},
		},
		Set: &command.MailFilterSetCommand{QueueID: &queue, PriorityID: &high},
	})
	if err != nil {
		t.Fatalf("create the filter: %v", err)
	}

	if made.Name != "020 Alerts" || !made.Valid || len(made.Conditions) != 2 ||
		made.Conditions[0] != (model.MailCondition{Header: "From", Pattern: "alerts@monitor.example", Address: true}) ||
		made.Set.QueueID == nil || *made.Set.QueueID != queue || made.Set.PriorityID == nil {
		t.Fatalf("the filter was kept as %+v", made)
	}

	renamed, err := f.filters.Update(ctx, made.ID, command.MailFilterCommand{Name: ptr("030 Alerts")})
	if err != nil || len(renamed.Conditions) != 2 || renamed.Set.QueueID == nil {
		t.Fatalf("a rename answered %+v, %v; want the conditions and the set kept", renamed, err)
	}

	rewritten, err := f.filters.Update(ctx, made.ID, command.MailFilterCommand{
		Conditions: &[]command.MailConditionCommand{{Header: "Subject", Pattern: "disk full"}},
		Set:        &command.MailFilterSetCommand{PriorityID: &high},
	})
	if err != nil || len(rewritten.Conditions) != 1 || rewritten.Set.QueueID != nil {
		t.Fatalf("a change sending conditions and a set answered %+v, %v; want both written whole", rewritten, err)
	}
}

// A filter that could not run as it says is refused: no name or no condition,
// a condition naming no header or one a header cannot be called, looking for
// nothing, for an expression that does not compile or for an address that is
// none; a filter that gives nothing and stops nothing; an Ignore beside
// another choice.
func TestAMailFilterThatCouldNotRunAsItSaysIsRefused(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	queue := f.ids["desk"]
	gives := &command.MailFilterSetCommand{QueueID: &queue}

	_, err := f.filters.Create(ctx, command.MailFilterCommand{Set: gives})
	invalidFields(t, err, "name", "conditions")

	_, err = f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("Empty"), Conditions: &[]command.MailConditionCommand{}, Set: gives})
	invalidFields(t, err, "conditions")

	for _, c := range []struct {
		condition command.MailConditionCommand
		field     string
	}{
		{command.MailConditionCommand{Header: "", Pattern: "x"}, "header"},
		{command.MailConditionCommand{Header: "X Spam", Pattern: "x"}, "header"},
		{command.MailConditionCommand{Header: "Subject:", Pattern: "x"}, "header"},
		{command.MailConditionCommand{Header: "Subject", Pattern: "  "}, "pattern"},
		{command.MailConditionCommand{Header: "Subject", Pattern: "printer("}, "pattern"},
		{command.MailConditionCommand{Header: "Subject", Pattern: strings.Repeat("x", 501)}, "pattern"},
		{command.MailConditionCommand{Header: "From", Pattern: "not an address", Address: true}, "pattern"},
	} {
		_, err := f.filters.Create(ctx, command.MailFilterCommand{
			Name: ptr("Broken"), Conditions: &[]command.MailConditionCommand{{Header: "To", Pattern: "desk"}, c.condition},
			Set: gives,
		})

		detail := refusal(t, err, "mailConditionInvalid")
		if !slices.Equal(detail.Values, []any{2, c.field}) {
			t.Errorf("%+v was refused with %v, want the second condition's %s", c.condition, detail.Values, c.field)
		}
	}

	_, err = f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("Idle"), Conditions: ptr(subjectSays("x")),
		Set: &command.MailFilterSetCommand{}})
	invalidFields(t, err, "set")

	if _, err := f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("Stop"), Conditions: ptr(subjectSays("x")),
		StopAfterMatch: ptr(true), Set: &command.MailFilterSetCommand{}}); err != nil {
		t.Errorf("a filter that gives nothing but stops the run was refused: %v", err)
	}

	_, err = f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("Drop"), Conditions: ptr(subjectSays("x")),
		Set: &command.MailFilterSetCommand{Ignore: true, QueueID: &queue}})
	invalidFields(t, err, "set")
}

// A filter chooses only what is offered: no queue, priority or service level
// retired, no merged state, no account out of use or whose role may not work on
// tickets, and a wait exactly where its state waits.
func TestAMailFilterChoosesOnlyWhatIsOffered(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	missing := uint(9999)

	for _, c := range []struct {
		set   command.MailFilterSetCommand
		field string
	}{
		{command.MailFilterSetCommand{QueueID: ptr(f.ids["closed desk"])}, "queueId"},
		{command.MailFilterSetCommand{QueueID: &missing}, "queueId"},
		{command.MailFilterSetCommand{StateID: ptr(f.ids["merged"])}, "stateId"},
		{command.MailFilterSetCommand{StateID: ptr(f.ids["resolved"])}, "stateId"},
		{command.MailFilterSetCommand{PriorityID: ptr(f.ids["low"])}, "priorityId"},
		{command.MailFilterSetCommand{OwnerID: ptr(f.ids["gone"])}, "ownerId"},
		{command.MailFilterSetCommand{ResponsibleID: ptr(f.ids["viewer"])}, "responsibleId"},
		{command.MailFilterSetCommand{OwnerID: &missing}, "ownerId"},
		{command.MailFilterSetCommand{ServiceLevelID: ptr(f.ids["bronze"])}, "serviceLevelId"},
		{command.MailFilterSetCommand{StateID: ptr(f.ids["pending-reminder"])}, "pendingMinutes"},
		{command.MailFilterSetCommand{StateID: ptr(f.ids["open"]), PendingMinutes: 30}, "pendingMinutes"},
		{command.MailFilterSetCommand{PriorityID: ptr(f.ids["high"]), PendingMinutes: 30}, "pendingMinutes"},
	} {
		_, err := f.filters.Create(ctx, command.MailFilterCommand{
			Name: ptr("Choice"), Conditions: ptr(subjectSays("x")), Set: &c.set,
		})
		invalidFields(t, err, c.field)
	}

	if _, err := f.filters.Create(ctx, command.MailFilterCommand{
		Name: ptr("Everything"), Conditions: ptr(subjectSays("x")),
		Set: &command.MailFilterSetCommand{
			QueueID: ptr(f.ids["desk"]), StateID: ptr(f.ids["pending-reminder"]), PendingMinutes: 60,
			PriorityID: ptr(f.ids["high"]), TypeID: ptr(f.ids["incident"]), OwnerID: ptr(f.ids["agent"]),
			ResponsibleID: ptr(f.ids["agent"]), ContactID: ptr(f.ids["ann"]), OrganisationID: ptr(f.ids["acme"]),
			ServiceLevelID: ptr(f.ids["gold"]),
		},
	}); err != nil {
		t.Errorf("a filter choosing one offered record of every kind was refused: %v", err)
	}
}

// A name is one filter's whatever its case, because the names order the run.
func TestAMailFiltersNameIsItsAloneWhateverItsCase(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	queue := f.ids["desk"]
	gives := &command.MailFilterSetCommand{QueueID: &queue}

	if _, err := f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("Spam"), Conditions: ptr(subjectSays("x")), Set: gives}); err != nil {
		t.Fatalf("create the first filter: %v", err)
	}

	_, err := f.filters.Create(ctx, command.MailFilterCommand{Name: ptr("SPAM"), Conditions: ptr(subjectSays("y")), Set: gives})

	detail := refusal(t, err, "mailFilterNameTaken")
	if !slices.Equal(detail.Values, []any{"Spam"}) {
		t.Errorf("the refusal names %v, want the filter that has the name", detail.Values)
	}
}

// The filters still offered run in the order of their names, case aside: each
// whose conditions all hold lays what it gives over what the earlier ones gave,
// one that stops after a match ends the run, and a retired one takes nothing.
func TestTheMailFiltersRunInTheOrderOfTheirNames(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	desk, high, incident, agent := f.ids["desk"], f.ids["high"], f.ids["incident"], f.ids["agent"]

	for _, filter := range []command.MailFilterCommand{
		{Name: ptr("b: every printer"), Conditions: ptr(subjectSays("printer")),
			Set: &command.MailFilterSetCommand{QueueID: &desk, PriorityID: &high}},
		{Name: ptr("A: jams are incidents"), Conditions: ptr(subjectSays("jam")),
			Set: &command.MailFilterSetCommand{TypeID: &incident}},
		{Name: ptr("c: stop at printers"), Conditions: ptr(subjectSays("printer")), StopAfterMatch: ptr(true),
			Set: &command.MailFilterSetCommand{}},
		{Name: ptr("d: never reached"), Conditions: ptr(subjectSays("printer")),
			Set: &command.MailFilterSetCommand{OwnerID: &agent}},
		{Name: ptr("0 retired"), Conditions: ptr(subjectSays("printer")), Valid: ptr(false),
			Set: &command.MailFilterSetCommand{Ignore: true}},
	} {
		if _, err := f.filters.Create(ctx, filter); err != nil {
			t.Fatalf("create %s: %v", *filter.Name, err)
		}
	}

	verdict, err := f.filters.Verdict(ctx, &model.InboundMail{Subject: "Printer jams"})
	if err != nil {
		t.Fatalf("run the filters: %v", err)
	}

	if want := []string{"A: jams are incidents", "b: every printer", "c: stop at printers"}; !slices.Equal(verdict.Matched, want) {
		t.Errorf("the filters that took the message are %q, want %q", verdict.Matched, want)
	}

	set := verdict.Set
	if set.Ignore || set.OwnerID != nil || set.QueueID == nil || *set.QueueID != desk ||
		set.PriorityID == nil || *set.PriorityID != high || set.TypeID == nil || *set.TypeID != incident {
		t.Errorf("the filters gave the message %+v", set)
	}

	listed, err := f.filters.List(ctx)
	if err != nil || len(listed) != 5 || listed[0].Name != "0 retired" || listed[1].Name != "A: jams are incidents" {
		t.Errorf("the filters are listed as %v, %v; want the order they run in", names(listed), err)
	}
}

func names(filters []*model.MailFilter) []string {
	named := make([]string, 0, len(filters))
	for _, filter := range filters {
		named = append(named, filter.Name)
	}

	return named
}

// A filter choosing two accounts neither of which may be given a ticket is
// refused for the owner, which the form asks for first - every time, not by
// the order a map happens to keep.
func TestAMailFilterRefusingBothAccountsNamesTheOwner(t *testing.T) {
	ctx := context.Background()
	f := newMailFilterFixture(t)
	gone, viewer := f.ids["gone"], f.ids["viewer"]

	_, err := f.filters.Create(ctx, command.MailFilterCommand{
		Name: ptr("Agents"), Conditions: ptr(subjectSays("x")),
		Set: &command.MailFilterSetCommand{OwnerID: &gone, ResponsibleID: &viewer},
	})
	invalidFields(t, err, "ownerId")
}
