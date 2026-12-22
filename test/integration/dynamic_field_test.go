//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strconv"
	"testing"
)

// A dynamic field is added, and a ticket opened and changed with its values,
// on every database: the values read back by the field's name, a selection of
// several in its order, the change written into the history with the field's
// label, and a field records hold values of refused its deletion with how many
// - which the ticket's deletion takes with it, after which the field goes.
func TestATicketKeepsItsDynamicFieldsOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	var device, rooms struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Device", "label": "Device", "object": "ticket", "type": "selection",
		"options": []map[string]string{{"key": "laptop", "label": "Laptop"}, {"key": "desktop", "label": "Desktop"}},
	}), http.StatusCreated).Data(t, &device)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Rooms", "label": "Rooms", "object": "ticket", "type": "multiselect",
		"options": []map[string]string{{"key": "a1", "label": "A1"}, {"key": "b2", "label": "B2"}, {"key": "c3", "label": "C3"}},
	}), http.StatusCreated).Data(t, &rooms)

	opened := openTicket(t, admin, desk, "Printer", map[string]any{
		"fields": map[string][]string{"Device": {"laptop"}, "Rooms": {"c3", "a1"}},
	})

	var read struct {
		Fields map[string][]string `json:"fields"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(opened.ID), nil), http.StatusOK).Data(t, &read)

	if !slices.Equal(read.Fields["Device"], []string{"laptop"}) || !slices.Equal(read.Fields["Rooms"], []string{"c3", "a1"}) {
		t.Fatalf("the ticket reads the fields %v; want its device and its rooms in their order", read.Fields)
	}

	// Emptied first: a map decoded into keeps the keys an answer does not
	// name, which would hide the rooms going missing.
	read.Fields = nil

	admin.must(admin.api(http.MethodPut, ticketPath(opened.ID), map[string]any{
		"fields": map[string][]string{"Device": {"desktop"}},
	}), http.StatusOK).Data(t, &read)

	if !slices.Equal(read.Fields["Device"], []string{"desktop"}) || len(read.Fields["Rooms"]) != 2 {
		t.Errorf("after the change the ticket reads %v; want the desktop, the rooms as they were", read.Fields)
	}

	if got := admin.api(http.MethodPut, ticketPath(opened.ID), map[string]any{
		"fields": map[string][]string{"Device": {"tablet"}},
	}); got.Status != http.StatusBadRequest {
		t.Errorf("a device the field does not offer answered %d, want 400", got.Status)
	}

	var history struct {
		Items []struct {
			Event    string `json:"event"`
			OldValue string `json:"oldValue"`
			NewValue string `json:"newValue"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(opened.ID, "history"), nil), http.StatusOK).Data(t, &history)

	if last := history.Items[len(history.Items)-1]; last.Event != "field" || last.NewValue != "Device: Desktop" {
		t.Errorf("the history ends with %+v; want the device changed, in its words", last)
	}

	field := "/dynamic-fields/" + strconv.FormatUint(uint64(device.ID), 10)

	if got := admin.api(http.MethodDelete, field, nil); got.Status != http.StatusConflict || errorCode(t, got) != "fieldInUse" {
		t.Errorf("deleting a field a ticket holds answered %d %s, want 409 fieldInUse", got.Status, got.Body)
	}

	admin.must(admin.api(http.MethodDelete, ticketPath(opened.ID), nil), http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodDelete, field, nil), http.StatusOK, http.StatusNoContent)
}

// A job takes the tickets its filter's conditions on dynamic fields take, on
// every database: one of a list's options, and in another group a text found
// nowhere in a field together with none of the options - which a ticket
// holding no value of either field is as well.
func TestAJobTakesTheTicketsADynamicFieldSaysOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Device", "label": "Device", "object": "ticket", "type": "selection",
		"options": []map[string]string{{"key": "laptop", "label": "Laptop"}, {"key": "desktop", "label": "Desktop"}},
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Serial", "label": "Serial", "object": "ticket", "type": "text",
	}), http.StatusCreated)

	var priorities catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-priorities", nil), http.StatusOK).Data(t, &priorities)

	var high uint

	for _, priority := range priorities.Items {
		if priority.Name == "2-high" {
			high = priority.ID
		}
	}

	laptop := openTicket(t, admin, desk, "Laptop", map[string]any{"fields": map[string][]string{"Device": {"laptop"}}})
	known := openTicket(t, admin, desk, "Known desktop", map[string]any{
		"fields": map[string][]string{"Device": {"desktop"}, "Serial": {"SN-4711"}},
	})
	unknown := openTicket(t, admin, desk, "Unknown desktop", map[string]any{
		"fields": map[string][]string{"Device": {"desktop"}, "Serial": {"none yet"}},
	})
	bare := openTicket(t, admin, desk, "Nothing said", nil)

	var macro, job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Escalate", "actions": []map[string]any{
		{"type": "PrioritySet", "parameters": map[string]string{"priorityId": strconv.FormatUint(uint64(high), 10)}},
	}}), http.StatusCreated).Data(t, &macro)
	admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
		"name": "Escalate by device", "macroIds": []uint{macro.ID},
		"filter": map[string]any{"groups": []map[string]any{
			{"conditions": []map[string]any{{"field": "dynamic.Device", "operator": "in", "values": []string{"laptop"}}}},
			{"conditions": []map[string]any{
				{"field": "dynamic.Serial", "operator": "notContains", "values": []string{"sn-"}},
				{"field": "dynamic.Device", "operator": "notIn", "values": []string{"laptop"}},
			}},
		}},
	}), http.StatusCreated).Data(t, &job)

	var run struct {
		Tickets int `json:"tickets"`
	}

	admin.must(admin.api(http.MethodPost, "/jobs/"+strconv.FormatUint(uint64(job.ID), 10)+"/run", nil),
		http.StatusOK, http.StatusCreated).Data(t, &run)

	if run.Tickets != 3 {
		t.Errorf("the run took %d tickets; want the laptop, the unknown desktop and the ticket saying nothing", run.Tickets)
	}

	for _, want := range []struct {
		ticket ticketResponse
		taken  bool
	}{{laptop, true}, {known, false}, {unknown, true}, {bare, true}} {
		var read ticketResponse

		admin.must(admin.api(http.MethodGet, ticketPath(want.ticket.ID), nil), http.StatusOK).Data(t, &read)

		if taken := read.PriorityID == high; taken != want.taken {
			t.Errorf("%q is at priority %d; taken %v, want %v", read.Title, read.PriorityID, taken, want.taken)
		}
	}
}

// A macro's step sets a ticket's dynamic field, run by a job on every
// database: the value written as the field keeps it, into the history as the
// application's change, and a step setting nothing clears it.
func TestAMacroStepSetsATicketsFieldOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Rooms", "label": "Rooms", "object": "ticket", "type": "multiselect",
		"options": []map[string]string{{"key": "a1", "label": "A1"}, {"key": "b2", "label": "B2"}},
	}), http.StatusCreated)

	ticket := openTicket(t, admin, desk, "Lights out", nil)

	var setting, clearing, job struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "Both rooms", "actions": []map[string]any{
		{"type": "DynamicFieldSet", "parameters": map[string]string{"field": "Rooms", "value": "b2\na1"}},
	}}), http.StatusCreated).Data(t, &setting)
	admin.must(admin.api(http.MethodPost, "/macros", map[string]any{"name": "No room", "actions": []map[string]any{
		{"type": "DynamicFieldSet", "parameters": map[string]string{"field": "Rooms"}},
	}}), http.StatusCreated).Data(t, &clearing)

	run := func(macro uint, name string) {
		admin.must(admin.api(http.MethodPost, "/jobs", map[string]any{
			"name": name, "macroIds": []uint{macro},
			"filter": map[string]any{"groups": []map[string]any{{"conditions": []map[string]any{
				{"field": "queue", "operator": "in", "values": []string{strconv.FormatUint(uint64(desk), 10)}},
			}}}},
		}), http.StatusCreated).Data(t, &job)
		admin.must(admin.api(http.MethodPost, "/jobs/"+strconv.FormatUint(uint64(job.ID), 10)+"/run", nil),
			http.StatusOK, http.StatusCreated)
	}

	// Read afresh each time: a map decoded into keeps the keys an answer does
	// not name, so a field cleared would still read as it was.
	rooms := func() []string {
		var read struct {
			Fields map[string][]string `json:"fields"`
		}

		admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID), nil), http.StatusOK).Data(t, &read)

		return read.Fields["Rooms"]
	}

	run(setting.ID, "Set both rooms")

	if held := rooms(); !slices.Equal(held, []string{"b2", "a1"}) {
		t.Errorf("after the step the ticket holds the rooms %v; want both, as the step names them", held)
	}

	var history struct {
		Items []struct {
			Event    string `json:"event"`
			NewValue string `json:"newValue"`
			ByName   string `json:"byName"`
		} `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID)+"/history", nil), http.StatusOK).Data(t, &history)

	if last := history.Items[len(history.Items)-1]; last.Event != "field" || last.NewValue != "Rooms: B2, A1" {
		t.Errorf("the step's change reads %+v in the history; want the rooms in their words", last)
	}

	run(clearing.ID, "Clear the rooms")

	if held := rooms(); len(held) != 0 {
		t.Errorf("after the step setting nothing the ticket holds the rooms %v; want none", held)
	}
}

// A text module's placeholder for a dynamic field is filled with what the
// ticket holds of it - a list's values in their words, a day as the reader's
// language writes one - and one the ticket holds nothing of, or that names no
// field, with a dash.
func TestAPlaceholderWritesATicketsFieldOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Rooms", "label": "Rooms", "object": "ticket", "type": "multiselect",
		"options": []map[string]string{{"key": "a1", "label": "Hall A1"}, {"key": "b2", "label": "Hall B2"}},
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Due", "label": "Due", "object": "ticket", "type": "date",
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Serial", "label": "Serial", "object": "ticket", "type": "text",
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/response-templates", map[string]any{
		"name": "Rooms", "body": "Rooms <QBD_TICKET_DynamicField_Rooms>, due <qbd_ticket_dynamicfield_due>, " +
			"serial <QBD_TICKET_DynamicField_Serial>, colour <QBD_TICKET_DynamicField_Colour>.",
	}), http.StatusCreated)

	ticket := openTicket(t, admin, desk, "Lights out", map[string]any{
		"fields": map[string][]string{"Rooms": {"b2", "a1"}, "Due": {"2026-12-24"}},
	})

	type module struct {
		Name string `json:"name"`
		Body string `json:"body"`
	}

	var offered struct {
		Items []module `json:"items"`
	}

	admin.must(admin.api(http.MethodGet, ticketPath(ticket.ID)+"/templates", nil), http.StatusOK).Data(t, &offered)

	// By its name, because an installation offers the text modules it ships too.
	want := module{Name: "Rooms", Body: "Rooms Hall B2, Hall A1, due 2026-12-24, serial -, colour -."}
	if !slices.Contains(offered.Items, want) {
		t.Errorf("the text modules offered are %+v; want %+v among them", offered.Items, want)
	}
}

// The portal shows a customer the fields of their ticket that are said to be
// the customer's to see, by their labels and a list's values in their words,
// and no other field - neither one kept from them nor one the ticket holds
// nothing of.
func TestTheCustomerSeesTheFieldsMeantForThemOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)
	desk := theDesk(t, admin)

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Device", "label": "Your device", "object": "ticket", "type": "selection", "customer": true,
		"options": []map[string]string{{"key": "laptop", "label": "Laptop"}},
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Cost", "label": "Cost centre", "object": "ticket", "type": "text",
	}), http.StatusCreated)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Due", "label": "Due", "object": "ticket", "type": "date", "customer": true,
	}), http.StatusCreated)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{"name": "Carl", "email": "carl@example.com"}),
		http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")
	ticket := openTicket(t, agent, desk, "Laptop fan", map[string]any{
		"contactId": carl.ID, "fields": map[string][]string{"Device": {"laptop"}, "Cost": {"CC-7"}},
	})

	var shown struct {
		Fields []struct {
			Label  string   `json:"label"`
			Type   string   `json:"type"`
			Values []string `json:"values"`
		} `json:"fields"`
	}

	customer.must(customer.api(http.MethodGet, path("/portal/tickets/", ticket.ID, ""), nil), http.StatusOK).Data(t, &shown)

	if len(shown.Fields) != 1 || shown.Fields[0].Label != "Your device" || shown.Fields[0].Type != "selection" ||
		!slices.Equal(shown.Fields[0].Values, []string{"Laptop"}) {
		t.Errorf("the customer is shown the fields %+v; want their device alone, in its words", shown.Fields)
	}
}

// A contact and an organisation keep the values of their dynamic fields, on
// every database: read back by the field's name, changed, a field of tickets
// refused by its path - and taken with the record when it is deleted, after
// which nothing holds the field and it may go.
func TestAContactAndAnOrganisationKeepTheirFieldsOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var customerNo, level struct {
		ID uint `json:"id"`
	}

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "CustomerNo", "label": "Customer number", "object": "contact", "type": "text",
	}), http.StatusCreated).Data(t, &customerNo)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Level", "label": "Support level", "object": "organisation", "type": "selection",
		"options": []map[string]string{{"key": "gold", "label": "Gold"}, {"key": "silver", "label": "Silver"}},
	}), http.StatusCreated).Data(t, &level)
	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "Device", "label": "Device", "object": "ticket", "type": "text",
	}), http.StatusCreated)

	type held struct {
		ID     uint                `json:"id"`
		Fields map[string][]string `json:"fields"`
	}

	var acme, carl held

	admin.must(admin.api(http.MethodPost, "/organisations", map[string]any{
		"name": "Acme", "fields": map[string][]string{"Level": {"gold"}},
	}), http.StatusCreated, http.StatusOK).Data(t, &acme)
	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "organisationId": acme.ID, "fields": map[string][]string{"CustomerNo": {"C-1001"}},
	}), http.StatusCreated, http.StatusOK).Data(t, &carl)

	read := func(kind string, id uint) map[string][]string {
		var answer held

		admin.must(admin.api(http.MethodGet, path("/"+kind+"/", id, ""), nil), http.StatusOK).Data(t, &answer)

		return answer.Fields
	}

	if got := read("organisations", acme.ID); !slices.Equal(got["Level"], []string{"gold"}) {
		t.Errorf("the organisation reads the fields %v; want its support level", got)
	}

	if got := read("contacts", carl.ID); !slices.Equal(got["CustomerNo"], []string{"C-1001"}) {
		t.Errorf("the contact reads the fields %v; want its customer number", got)
	}

	admin.must(admin.api(http.MethodPut, path("/organisations/", acme.ID, ""), map[string]any{
		"fields": map[string][]string{"Level": {"silver"}},
	}), http.StatusOK)

	if got := read("organisations", acme.ID); !slices.Equal(got["Level"], []string{"silver"}) {
		t.Errorf("after the change the organisation reads %v; want silver", got)
	}

	if got := admin.api(http.MethodPut, path("/contacts/", carl.ID, ""), map[string]any{
		"fields": map[string][]string{"Device": {"laptop"}},
	}); got.Status != http.StatusBadRequest {
		t.Errorf("a ticket's field given to a contact answered %d, want 400", got.Status)
	}

	admin.must(admin.api(http.MethodDelete, path("/contacts/", carl.ID, ""), nil), http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodDelete, path("/dynamic-fields/", customerNo.ID, ""), nil),
		http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodDelete, path("/organisations/", acme.ID, ""), nil), http.StatusOK, http.StatusNoContent)
	admin.must(admin.api(http.MethodDelete, path("/dynamic-fields/", level.ID, ""), nil),
		http.StatusOK, http.StatusNoContent)
}

// A customer's export holds the values of the dynamic fields of the contact
// they sign in as, by the field's name.
func TestACustomersExportHoldsTheirContactsFieldsOverHTTP(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)

	admin.must(admin.api(http.MethodPost, "/dynamic-fields", map[string]any{
		"name": "CustomerNo", "label": "Customer number", "object": "contact", "type": "text",
	}), http.StatusCreated)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "email": "carl@example.com", "fields": map[string][]string{"CustomerNo": {"C-1001"}},
	}), http.StatusCreated, http.StatusOK).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")
	parts, _ := exportOf(t, customer)

	if rows := parts["contact-fields"]; len(rows) != 1 || rows[0]["field"] != "CustomerNo" || rows[0]["value"] != "C-1001" {
		t.Errorf("the export's contact fields read %v; want the customer number", rows)
	}
}
