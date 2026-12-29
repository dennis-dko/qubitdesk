//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

// Choosing the demo on the installer fills the new database: signed in, the
// built-in administrator finds the demo's tickets, written in the language the
// installer was read in, and somebody signed in to nothing finds the knowledge
// base's public article.
//
// Asked of the binary as somebody meets it - the installer answered over HTTP,
// the application starting in the same process, the database migrated - because
// the demo is put in during that start, after the built-in administrator is
// made, and only a real start has those in that order.
func TestTheInstallerCanFillTheNewDatabaseWithDemoData(t *testing.T) {
	t.Parallel()

	c := openInstaller(t)

	answer := map[string]any{"dialect": "sqlite", "name": "chosen", "demo": true, "language": "de"}
	if status, body := c.post("/install/save", c.token, answer); status != http.StatusOK {
		t.Fatalf("saving a working connection with demo data: got %d, %v", status, body)
	}

	c.app.AwaitTheApplication(t)

	a := &app{App: c.app, t: t}
	admin := a.signInAsAdmin("a-much-better-password")

	var tickets listOf[ticketResponse]

	admin.must(admin.api(http.MethodGet, "/tickets", nil), http.StatusOK).Data(t, &tickets)

	titles := map[string]bool{}

	var certificate, printer uint

	for _, ticket := range tickets.Items {
		titles[ticket.Title] = true

		switch ticket.Title {
		case "Das Kundenportal warnt vor einem abgelaufenen Zertifikat":
			certificate = ticket.ID
		case "Der Drucker im zweiten Stock druckt leere Seiten":
			printer = ticket.ID
		}
	}

	if tickets.TotalCount != 9 || !titles["Der Drucker im zweiten Stock druckt leere Seiten"] {
		t.Fatalf("the administrator finds the tickets %v, want the demo's nine in German\n%s",
			titles, c.app.Log())
	}

	// Two customers wrote as the demo was put in, after the account was made it
	// is read with: one of the messages is in a ticket of the administrator's.
	var unread listOf[ticketResponse]

	admin.must(admin.api(http.MethodGet, "/tickets?unread=true&owner=me", nil), http.StatusOK).Data(t, &unread)

	if unread.TotalCount != 1 || unread.Items[0].Title != "Die VPN-Verbindung bricht alle paar Minuten ab" {
		t.Errorf("of the administrator's tickets %+v hold something unread, want the VPN's alone", unread.Items)
	}

	admin.must(admin.api(http.MethodGet, "/tickets?unread=true", nil), http.StatusOK).Data(t, &unread)

	if unread.TotalCount != 2 {
		t.Errorf("%d tickets hold something unread, want the VPN's and the one a customer opened", unread.TotalCount)
	}

	var items listOf[configItem]

	admin.must(admin.api(http.MethodGet, "/cmdb/items", nil), http.StatusOK).Data(t, &items)

	named := map[string]bool{}
	for _, item := range items.Items {
		named[item.Name] = true
	}

	if items.TotalCount != 4 || !named["Laptop von Anna Becker"] {
		t.Errorf("the administrator finds the items %v, want the demo's four in German\n%s", named, c.app.Log())
	}

	// What the assets open on: the ones a ticket tells of something wrong with.
	admin.must(admin.api(http.MethodGet, "/cmdb/items?critical=true&inUse=true", nil), http.StatusOK).Data(t, &items)

	stands := map[string]uint{}
	for _, item := range items.Items {
		stands[item.Name] = item.IncidentStateID
	}

	if len(stands) != 2 || stands["Webserver von Harbourline"] != catalogValue(t, admin, "ITSM::Core::IncidentState", "incident") ||
		stands["Drucker im zweiten Stock"] != catalogValue(t, admin, "ITSM::Core::IncidentState", "warning") {
		t.Errorf("the assets open on %v, want the server's incident and the printer's warning", stands)
	}

	var linked listOf[linkedRecord]

	endsOf := func(ticket uint) map[string]string {
		admin.must(admin.api(http.MethodGet, "/links?object=ticket&record="+path(ticket), nil),
			http.StatusOK).Data(t, &linked)

		ends := map[string]string{}
		for _, link := range linked.Items {
			ends[link.Object] = link.Label
		}

		return ends
	}

	if ends := endsOf(printer); len(linked.Items) != 1 || ends["configitem"] != "00000004 Drucker im zweiten Stock" {
		t.Errorf("the printer's ticket is linked to %+v, want the printer alone", linked.Items)
	}

	ends := endsOf(certificate)

	if len(linked.Items) != 2 || ends["configitem"] != "00000003 Webserver von Harbourline" ||
		!strings.HasSuffix(ends["change"], " Das Zertifikat des Webservers von Harbourline erneuern") {
		t.Errorf("the certificate's ticket is linked to %+v, want Harbourline's web server and its change",
			linked.Items)
	}

	var changes listOf[changeResponse]

	admin.must(admin.api(http.MethodGet, "/changes", nil), http.StatusOK).Data(t, &changes)

	var renewal changeResponse

	for _, change := range changes.Items {
		if change.Title == "Das Zertifikat des Webservers von Harbourline erneuern" {
			renewal = change
		}
	}

	if changes.TotalCount != 2 || renewal.WorkOrders != 3 || renewal.PlannedStartAt != nil ||
		renewal.StateID != catalogValue(t, admin, "ITSM::ChangeManagement::Change::State", "in-progress") {
		t.Errorf("the administrator finds the changes %+v, want the demo's two in German, the renewal in progress "+
			"with three work orders, one of them unplanned", changes.Items)
	}

	var published listOf[faqArticleResponse]

	nobody := a.newClient()
	nobody.must(nobody.api(http.MethodGet, "/portal/faq/articles", nil), http.StatusOK).Data(t, &published)

	if len(published.Items) != 1 || published.Items[0].Title != "Wie setze ich mein Passwort zurück?" {
		t.Errorf("somebody signed in to nothing reads %+v, want the demo's one public article", published.Items)
	}
}

// Without the demo chosen the new database is as empty as it ever was.
func TestTheInstallerFillsNothingUnasked(t *testing.T) {
	t.Parallel()

	c := openInstaller(t)

	if status, body := c.post("/install/save", c.token, sqliteDatasource()); status != http.StatusOK {
		t.Fatalf("saving a working connection: got %d, %v", status, body)
	}

	c.app.AwaitTheApplication(t)

	admin := (&app{App: c.app, t: t}).signInAsAdmin("a-much-better-password")

	var tickets listOf[ticketResponse]

	admin.must(admin.api(http.MethodGet, "/tickets", nil), http.StatusOK).Data(t, &tickets)

	if tickets.TotalCount != 0 {
		t.Errorf("an installation that asked for nothing holds %d tickets", tickets.TotalCount)
	}
}
