//go:build integration

package integration

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Organisations and contacts are listed as they are asked for, on every database: found by
// every word wherever they say it, whoever is called so first; by any column either way
// round, with what has nothing there last; and the contacts of the organisations a search
// finds. A contact says whether somebody signs in as it, to the portal or as an agent. What
// the listing does not know is refused by the name it was asked by.
func TestCustomersAreListedAsTheyAreAskedForOverHTTP(t *testing.T) {
	t.Parallel()

	_, admin, agent := startWithWorker(t)

	type customer struct {
		ID              uint   `json:"id"`
		Name            string `json:"name"`
		SignsInToPortal bool   `json:"signsInToPortal"`
		SignsInAsAgent  bool   `json:"signsInAsAgent"`
	}

	made := func(of string, says map[string]any) customer {
		t.Helper()

		var kept customer

		agent.must(agent.api(http.MethodPost, of, says), http.StatusCreated).Data(t, &kept)

		return kept
	}

	works := made("/organisations", map[string]any{"name": "Fischer Werke", "number": "K-9", "city": "Husum", "country": "Testland"})
	acme := made("/organisations", map[string]any{"name": "acme", "number": "K-100", "url": "https://acme.example",
		"street": "Seeweg 1", "country": "Testland"})
	made("/organisations", map[string]any{"name": "Zwei Äpfel", "postalCode": "20457", "country": "Testland",
		"validity": "invalid-temporarily"})

	tom := made("/contacts", map[string]any{"title": "Dr.", "firstName": "Tom", "lastName": "Fischer", "email": "tom@example.com",
		"phone": "+49 40 111", "city": "Altona", "country": "Testland", "note": "Calls back in the evening", "organisationId": acme.ID})
	ann := made("/contacts", map[string]any{"firstName": "Ann", "lastName": "Zander", "email": "ann@example.com", "city": "Bremen",
		"country": "Testland", "organisationIds": []uint{works.ID, acme.ID}})
	made("/contacts", map[string]any{"firstName": "Carl", "lastName": "adler", "phone": "+49 40 222", "country": "Testland",
		"validity": "invalid"})

	// Tom is given the portal, and an account of the staff's hangs on Ann, whose address it has.
	agent.must(agent.api(http.MethodPut, path("/contacts/", tom.ID, "/portal-access"),
		map[string]any{"password": "a-portal-password-1"}), http.StatusOK)
	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Ann Zander", "email": "ann@example.com", "role": "Ticket Agent", "password": "a-staff-password-1",
	}), http.StatusCreated, http.StatusOK)

	expect := func(asked string, total uint, want ...string) {
		t.Helper()

		var listed listOf[customer]

		agent.must(agent.api(http.MethodGet, asked, nil), http.StatusOK).Data(t, &listed)

		var found []string
		for _, entry := range listed.Items {
			found = append(found, entry.Name)
		}

		if !slices.Equal(found, want) || listed.TotalCount != total {
			t.Errorf("%s lists %q of %d, want %q of %d", asked, found, listed.TotalCount, want, total)
		}
	}

	expect("/organisations?q=TESTLAND", 3, "acme", "Fischer Werke", "Zwei Äpfel")
	expect("/organisations?q=testland&valid=true", 2, "acme", "Fischer Werke")
	expect("/organisations?q=testland&sort=number&order=desc", 3, "Fischer Werke", "acme", "Zwei Äpfel")
	expect("/organisations?q=testland&sort=city", 3, "Fischer Werke", "acme", "Zwei Äpfel")
	expect("/organisations?q=testland&sort=street&order=desc", 3, "acme", "Fischer Werke", "Zwei Äpfel")
	expect("/organisations?q=testland&sort=validity&order=desc", 3, "Zwei Äpfel", "acme", "Fischer Werke")
	expect("/organisations?q=testland&sort=name&limit=2&page=2", 3, "Zwei Äpfel")
	expect("/organisations?q=ÄPFEL+20457", 1, "Zwei Äpfel")
	expect("/organisations?q=acme.example", 1, "acme")
	expect("/organisations?q=w&sort=relevance", 3, "Fischer Werke", "Zwei Äpfel", "acme")

	expect(path("/organisations?contact=", ann.ID), 2, "acme", "Fischer Werke")
	expect(path("/organisations?q=husum&contact=", tom.ID), 0)
	expect(path("/organisations?id=", works.ID, ",", acme.ID), 2, "acme", "Fischer Werke")

	expect("/contacts?q=fischer+tom", 1, "Tom Fischer")
	expect("/contacts?q=fischer", 2, "Tom Fischer", "Ann Zander")
	expect("/contacts?q=k-9", 1, "Ann Zander")
	expect("/contacts?q=dr.+evening+111", 1, "Tom Fischer")
	expect("/contacts?q=even*altona", 0)
	expect("/contacts?q=alt*a", 1, "Tom Fischer")
	expect("/contacts?q=testland", 3, "Carl adler", "Tom Fischer", "Ann Zander")
	expect("/contacts?q=an&sort=relevance", 3, "Ann Zander", "Carl adler", "Tom Fischer")
	expect("/contacts?q=testland&sort=lastName&order=desc", 3, "Ann Zander", "Tom Fischer", "Carl adler")
	expect("/contacts?q=testland&sort=email&order=desc", 3, "Tom Fischer", "Ann Zander", "Carl adler")
	expect("/contacts?q=testland&sort=organisation", 3, "Tom Fischer", "Ann Zander", "Carl adler")
	expect("/contacts?q=testland&sort=organisation&order=desc", 3, "Ann Zander", "Tom Fischer", "Carl adler")
	expect("/contacts?q=testland&sort=portal", 3, "Tom Fischer", "Ann Zander", "Carl adler")
	expect("/contacts?q=testland&sort=agent&order=desc", 3, "Carl adler", "Tom Fischer", "Ann Zander")
	expect("/contacts?q=testland&sort=phone&order=desc", 3, "Carl adler", "Tom Fischer", "Ann Zander")
	expect("/contacts?q=testland&sort=validity&order=desc&limit=1", 3, "Carl adler")
	expect("/contacts?organisations=husum", 1, "Ann Zander")
	expect("/contacts?organisations=*&sort=name", 2, "Ann Zander", "Tom Fischer")
	expect("/contacts?organisations=acme&q=tom", 1, "Tom Fischer")
	expect("/contacts?organisations=husum+acme", 0)
	expect(path("/contacts?organisation=", works.ID), 1, "Ann Zander")
	expect(path("/contacts?organisation=", works.ID, ",", acme.ID), 2, "Tom Fischer", "Ann Zander")
	expect(path("/contacts?q=dr.&organisation=", works.ID, ",", acme.ID), 1, "Tom Fischer")
	expect(path("/contacts?id=", ann.ID, ",", tom.ID, "&sort=firstName"), 2, "Ann Zander", "Tom Fischer")
	expect(path("/contacts?organisation=", works.ID, "&id=", tom.ID), 0)

	for _, contact := range []struct {
		customer
		portal, agent bool
	}{{tom, true, false}, {ann, false, true}} {
		var read customer

		agent.must(agent.api(http.MethodGet, path("/contacts/", contact.ID), nil), http.StatusOK).Data(t, &read)

		if read.SignsInToPortal != contact.portal || read.SignsInAsAgent != contact.agent {
			t.Errorf("%s reads as %+v; want one who signs in to the portal: %t, and as an agent: %t",
				contact.Name, read, contact.portal, contact.agent)
		}
	}

	for asked, name := range map[string]string{
		"/organisations?sort=lastName": "sort", "/organisations?order=up": "order", "/organisations?limit=201": "limit",
		"/organisations?contact=ann": "contact", "/organisations?id=acme": "id", "/contacts?id=1,tom": "id",
		"/contacts?sort=number": "sort", "/contacts?order=down": "order", "/contacts?page=-1": "page",
		"/contacts?organisation=1,acme":                          "organisation",
		"/contacts?organisation=" + strings.Repeat("1,", 500):    "organisation",
		"/contacts?q=" + strings.Repeat("word+", 11):             "q",
		"/contacts?organisations=" + strings.Repeat("word+", 11): "organisations",
	} {
		answer := agent.api(http.MethodGet, asked, nil)
		if answer.Status != http.StatusBadRequest || !slices.Equal(refusalOf(t, answer).Param, []string{name}) {
			t.Errorf("%s was answered %d: %s", asked, answer.Status, answer.Body)
		}
	}
}
