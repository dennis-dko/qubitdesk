//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

type iconResponse struct {
	Name    string `json:"name"`
	Tone    string `json:"tone"`
	Picture string `json:"picture"`
}

type drawnEntry struct {
	ID   uint          `json:"id"`
	Name string        `json:"name"`
	Icon *iconResponse `json:"icon"`
}

// iconOf reads the entry's icon out of the list it stands in, which is where
// every screen has it from, and is nil where it has none.
func iconOf(t *testing.T, c *client, list, name string) *iconResponse {
	t.Helper()

	var entries struct {
		Items []drawnEntry `json:"items"`
	}

	c.must(c.api(http.MethodGet, list, nil), http.StatusOK).Data(t, &entries)

	for _, entry := range entries.Items {
		if entry.Name == name {
			return entry.Icon
		}
	}

	t.Fatalf("%s holds no %q", list, name)

	return nil
}

// Everything that can have an icon takes one over HTTP and keeps it through the
// database, the same way everywhere: a drawing in its colour or a picture, kept
// by a change that does not mention it and by one that says null, taken away by
// one that says nothing, and refused where there is no such drawing.
func TestEveryEntryKeepsItsIconOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	for list, entry := range map[string]map[string]any{
		"/ticket-states":     {"name": "with the supplier", "type": "open"},
		"/ticket-priorities": {"name": "someday", "level": 9},
		"/ticket-types":      {"name": "question"},
		"/queues":            {"name": "Second level"},
		"/faq/categories":    {"name": "Working remotely"},
		"/general-catalog":   {"name": "Tablet", "class": "ITSM::ConfigItem::Computer::Type"},
	} {
		name := entry["name"].(string)
		entry["icon"] = map[string]string{"name": "truck", "tone": "violet"}

		var made drawnEntry

		admin.must(admin.api(http.MethodPost, list, entry), http.StatusCreated).Data(t, &made)

		if made.Icon == nil || *made.Icon != (iconResponse{Name: "truck", Tone: "violet"}) {
			t.Errorf("%s: a new entry was answered with the icon %+v, want the truck in violet", list, made.Icon)
		}

		one := path(list, "/", made.ID)

		for what, body := range map[string]map[string]any{
			"says nothing of the icon": {"name": name}, "says null": {"name": name, "icon": nil},
		} {
			admin.must(admin.api(http.MethodPut, one, body), http.StatusOK)

			if got := iconOf(t, admin, list, name); got == nil || *got != (iconResponse{Name: "truck", Tone: "violet"}) {
				t.Errorf("%s: a change that %s left the icon %+v, want the truck in violet", list, what, got)
			}
		}

		unknown := admin.api(http.MethodPut, one, map[string]any{"icon": map[string]string{"name": "unicorn"}})
		if unknown.Status != http.StatusBadRequest || !strings.Contains(string(unknown.Body), `"icon"`) {
			t.Errorf("%s: a drawing there is not was answered %d %s, want 400 naming the icon",
				list, unknown.Status, unknown.Body)
		}

		admin.must(admin.api(http.MethodPut, one,
			map[string]any{"icon": map[string]string{"picture": pictureOf(t, 300, 200)}}), http.StatusOK)

		if got := iconOf(t, admin, list, name); got == nil || got.Name != "" || got.Tone != "" ||
			!strings.HasPrefix(got.Picture, "data:image/") || len(got.Picture) >= len(pictureOf(t, 300, 200)) {
			t.Errorf("%s: a picture was kept as %+v, want it alone and made smaller", list, got)
		}

		admin.must(admin.api(http.MethodPut, one, map[string]any{"icon": map[string]string{}}), http.StatusOK)

		if got := iconOf(t, admin, list, name); got != nil {
			t.Errorf("%s: an icon taken away is still %+v", list, got)
		}
	}
}

// What the application ships with is drawn from the first start - a class of
// configuration items in the list the assets' screen reads, too - and a shipped
// state takes another icon although nothing else about it can be changed. A
// customer is shown the one it has, on their ticket and on a category of the
// knowledge base.
func TestAShippedStateIsDrawnAsTheInstallationChooses(t *testing.T) {
	t.Parallel()

	a, admin, agent := startWithWorker(t)

	if got := iconOf(t, admin, "/ticket-states", "new"); got == nil || got.Name != "letter" || got.Tone != "green" {
		t.Fatalf("a fresh installation draws the state new with %+v, want the letter in green", got)
	}

	if got := iconOf(t, admin, "/cmdb/classes", "computer"); got == nil || *got != (iconResponse{Name: "tower"}) {
		t.Errorf("the class computer is listed with the icon %+v, want the tower in the colour of the text", got)
	}

	var states catalogList

	admin.must(admin.api(http.MethodGet, "/ticket-states", nil), http.StatusOK).Data(t, &states)

	var fresh uint

	for _, state := range states.Items {
		if state.Name == "new" {
			fresh = state.ID
		}
	}

	star := map[string]string{"name": "star", "tone": "yellow"}

	both := admin.api(http.MethodPut, path("/ticket-states/", fresh), map[string]any{"name": "unread", "icon": star})
	if both.Status != http.StatusConflict {
		t.Errorf("a shipped state renamed beside its icon was answered %d %s, want 409", both.Status, both.Body)
	}

	if got := iconOf(t, admin, "/ticket-states", "new"); got == nil || got.Name != "letter" {
		t.Errorf("the refused change left the icon %+v, want the letter", got)
	}

	admin.must(admin.api(http.MethodPut, path("/ticket-states/", fresh), map[string]any{"icon": star}), http.StatusOK)

	var carl struct {
		ID uint `json:"id"`
	}

	agent.must(agent.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Carl", "email": "carl@example.com",
	}), http.StatusCreated).Data(t, &carl)

	customer := portalCustomer(t, a, agent, carl.ID, "carl@example.com")

	var opened struct {
		State     string        `json:"state"`
		StateIcon *iconResponse `json:"stateIcon"`
	}

	customer.must(customer.api(http.MethodPost, "/portal/tickets", map[string]any{
		"title": "Screen flickers", "body": "Since this morning.",
	}), http.StatusCreated).Data(t, &opened)

	if opened.State != "new" || opened.StateIcon == nil || *opened.StateIcon != (iconResponse{Name: "star", Tone: "yellow"}) {
		t.Errorf("the customer's ticket is %q with the icon %+v, want new with the star in yellow",
			opened.State, opened.StateIcon)
	}

	var category drawnEntry

	admin.must(admin.api(http.MethodPost, "/faq/categories", map[string]any{
		"name": "Screens", "icon": map[string]string{"name": "screen"},
	}), http.StatusCreated).Data(t, &category)
	admin.must(admin.api(http.MethodPost, "/faq/articles", map[string]any{
		"categoryId": category.ID, "title": "It flickers", "body": "Try another cable.", "visibility": "external",
	}), http.StatusCreated)

	if got := iconOf(t, customer, "/portal/faq/categories", "Screens"); got == nil || *got != (iconResponse{Name: "screen"}) {
		t.Errorf("the category is published with the icon %+v, want the screen in the colour of the text", got)
	}
}
