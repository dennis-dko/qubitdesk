//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// versioned is the id and the version of whatever a form opens.
type versioned struct {
	ID      uint   `json:"id"`
	Version string `json:"version"`
}

// changeTwice reads a version at read, saves a change with it at write, and
// then a second change with the version the first replaced: refused as
// changedMeanwhile, and made when sent again with no version. field is what
// the version is called, in the answer and in the change.
func changeTwice(t *testing.T, as *client, read, write, field string, first, second map[string]any) {
	t.Helper()

	var opened map[string]any
	as.must(as.api(http.MethodGet, read, nil), http.StatusOK).Data(t, &opened)

	version, _ := opened[field].(string)
	if version == "" {
		t.Fatalf("GET %s carries no %s", read, field)
	}

	first[field] = version

	var changed map[string]any
	as.must(as.api(http.MethodPut, write, first), http.StatusOK).Data(t, &changed)

	if now, _ := changed[field].(string); now == "" || now == version {
		t.Errorf("PUT %s answered %s %q after a change of %q", write, field, now, version)
	}

	second[field] = version

	if stale := as.api(http.MethodPut, write, second); stale.Status != http.StatusConflict ||
		codeOf(stale) != "changedMeanwhile" {
		t.Errorf("PUT %s with the version the first change replaced answered %d %q, want 409 changedMeanwhile",
			write, stale.Status, codeOf(stale))
	}

	delete(second, field)
	as.must(as.api(http.MethodPut, write, second), http.StatusOK)
}

// A change sent with the version a record was read with is refused once
// somebody else has changed the record, rather than written over that change,
// and made when sent with no version - an account, a role, an article of the
// knowledge base, an organisation and a contact, over HTTP, so the handlers are
// seen handing the version on as well as the services checking it.
func TestAChangeOfAnOlderVersionIsRefusedOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)

	var account versioned
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Ida", "email": "ida@example.com",
	}), http.StatusCreated, http.StatusOK).Data(t, &account)

	at := path("/users/", account.ID)
	changeTwice(t, admin, at, at, "version", map[string]any{"name": "Ida B."}, map[string]any{"email": "ida.b@example.com"})

	var role versioned
	admin.must(admin.api(http.MethodPost, "/roles", map[string]any{
		"name": "auditor", "permissions": []string{"tickets:read"},
	}), http.StatusCreated, http.StatusOK).Data(t, &role)

	at = path("/roles/", role.ID)
	changeTwice(t, admin, at, at, "version", map[string]any{"description": "First"}, map[string]any{"description": "Second"})

	var category, article versioned
	admin.must(admin.api(http.MethodPost, "/faq/categories", map[string]any{"name": "Printers"}),
		http.StatusCreated).Data(t, &category)
	admin.must(admin.api(http.MethodPost, "/faq/articles", map[string]any{
		"categoryId": category.ID, "title": "Toner", "body": "Shake it.",
	}), http.StatusCreated).Data(t, &article)

	at = path("/faq/articles/", article.ID)
	changeTwice(t, admin, at, at, "version", map[string]any{"body": "Clean it."}, map[string]any{"title": "Toner smudges"})

	var organisation, contact versioned
	admin.must(admin.api(http.MethodPost, "/organisations", map[string]any{"name": "Acme"}),
		http.StatusCreated).Data(t, &organisation)
	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{"lastName": "Archer"}),
		http.StatusCreated).Data(t, &contact)

	at = path("/organisations/", organisation.ID)
	changeTwice(t, admin, at, at, "version", map[string]any{"city": "Lima"}, map[string]any{"number": "K-100"})

	at = path("/contacts/", contact.ID)
	changeTwice(t, admin, at, at, "version", map[string]any{"organisationId": organisation.ID}, map[string]any{"firstName": "Ann"})
}

// The same for the settings cards that hold more than one value, each read
// where its card reads it: a save made on a card filled before somebody else
// saved it is refused rather than putting back every value they changed.
func TestASaveOfAnOlderVersionOfACardIsRefusedOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)

	for _, card := range []struct {
		read, write   string
		first, second map[string]any
	}{
		{"/maintenance", "/settings/maintenance",
			map[string]any{"enabled": false, "message": "Back at two"},
			map[string]any{"enabled": false, "message": "Back at three"}},
		{"/settings/operational", "/settings/operational",
			map[string]any{"rateLimit": 500}, map[string]any{"rateLimit": 600}},
		{"/settings/telemetry", "/settings/telemetry",
			map[string]any{"logLevel": "INFO"}, map[string]any{"logLevel": "WARN"}},
		{"/settings/openid", "/settings/openid",
			map[string]any{"enabled": false, "clientId": "first"},
			map[string]any{"enabled": false, "clientId": "second"}},
		{"/settings/ldap", "/settings/ldap",
			map[string]any{"enabled": false, "host": "first.example.com", "port": 389},
			map[string]any{"enabled": false, "host": "second.example.com", "port": 389}},
		{"/settings/backups", "/settings/backups/plan",
			map[string]any{"schedule": "", "keep": 7}, map[string]any{"schedule": "", "keep": 8}},
	} {
		changeTwice(t, admin, card.read, card.write, "version", card.first, card.second)
	}

	// The branding, whose answer keeps its version under a name of its own: the
	// answer's version is the application's.
	changeTwice(t, admin, "/branding", "/settings/branding", "brandingVersion",
		map[string]any{"title": "First"}, map[string]any{"title": "Second"})

	// The database connection, saved as it runs, so nothing is probed: the
	// card's version goes from nothing stored to what was stored.
	var shown struct {
		Running map[string]any `json:"running"`
	}

	admin.must(admin.api(http.MethodGet, "/settings/datasource", nil), http.StatusOK).Data(t, &shown)

	asItRuns := func() map[string]any {
		connection := map[string]any{}
		for key, value := range shown.Running {
			connection[key] = value
		}

		connection["password"] = ""

		return connection
	}

	changeTwice(t, admin, "/settings/datasource", "/settings/datasource", "version", asItRuns(), asItRuns())
}

// An asset is changed by its next version, which says everything about it. One written from a
// version that is no longer the newest is therefore refused: it would take back, without a word,
// whatever a colleague wrote in between. Of two written from one version at once the first stands
// and the other is refused, whichever comes first, and one that does not say what it was written
// from is written as it is.
func TestAnAssetsVersionWrittenFromAnOlderOneIsRefusedOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, _ := startWithWorker(t)
	office := itemOf(t, admin, "location", "Harbour office", nil)
	versions := path("/cmdb/items/", office.ID, "/versions")

	write := func(name string, basedOn uint) response {
		said := map[string]any{
			"name": name, "deploymentStateId": office.DeploymentStateID, "incidentStateId": office.IncidentStateID,
			"data": office.Version.Data,
		}

		if basedOn != 0 {
			said["basedOn"] = basedOn
		}

		return admin.api(http.MethodPost, versions, said)
	}

	stands := func(name string, count int) uint {
		t.Helper()

		var now configItem

		admin.must(admin.api(http.MethodGet, path("/cmdb/items/", office.ID), nil), http.StatusOK).Data(t, &now)

		if now.Name != name || now.VersionCount != count {
			t.Errorf("the office is %q at its version %d, want %q at %d", now.Name, now.VersionCount, name, count)
		}

		return now.Version.ID
	}

	admin.must(write("Harbour office, 2nd floor", office.Version.ID), http.StatusCreated)

	if late := write("Harbour office, closed", office.Version.ID); late.Status != http.StatusConflict || codeOf(late) != "changedMeanwhile" {
		t.Errorf("a version written from the one before the newest answered %d %q, want 409 changedMeanwhile", late.Status, codeOf(late))
	}

	newest := stands("Harbour office, 2nd floor", 2)

	answers := make(chan response, 2)
	for _, name := range []string{"Harbour office, north", "Harbour office, south"} {
		go func() { answers <- write(name, newest) }()
	}

	first, second := <-answers, <-answers
	if first.Status+second.Status != http.StatusCreated+http.StatusConflict {
		t.Errorf("two versions written from one at once were answered %d %q and %d %q, want one written and one refused",
			first.Status, codeOf(first), second.Status, codeOf(second))
	}

	admin.must(write("Harbour office", 0), http.StatusCreated)
	stands("Harbour office", 4)
}
