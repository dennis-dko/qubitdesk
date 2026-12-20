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
