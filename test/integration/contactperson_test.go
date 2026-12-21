//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// A contact is kept as a person over HTTP: a title, a first and a last name, the
// addresses it writes from, the telephones and the address it is written to at,
// read back as sent with the name a listing sorts by joined from the two parts.
// A name sent whole, as an older caller sends it, is divided at its last space;
// a contact without a last name is refused by the field it was sent in, and one
// taking another contact's address by the address.
func TestAContactIsKeptAsAPersonOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	type person struct {
		ID         uint   `json:"id"`
		Title      string `json:"title"`
		FirstName  string `json:"firstName"`
		LastName   string `json:"lastName"`
		Name       string `json:"name"`
		Mobile     string `json:"mobile"`
		Fax        string `json:"fax"`
		Street     string `json:"street"`
		PostalCode string `json:"postalCode"`
		City       string `json:"city"`
		Country    string `json:"country"`
	}

	var jana person

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"title": "Dr.", "firstName": "Jana", "lastName": "Krüger", "mobile": "+49 170 1234567", "fax": "+49 40 7654321",
		"street": "Hafenstraße 12", "postalCode": "20459", "city": "Hamburg", "country": "Germany",
		"email": "jana@example.com", "otherEmails": []string{"J.Krueger@Example.org"},
	}), http.StatusCreated).Data(t, &jana)

	var addresses struct {
		Email       string   `json:"email"`
		OtherEmails []string `json:"otherEmails"`
	}

	admin.must(admin.api(http.MethodGet, contactPath(jana.ID), nil), http.StatusOK).Data(t, &addresses)

	if addresses.Email != "jana@example.com" || !slices.Equal(addresses.OtherEmails, []string{"j.krueger@example.org"}) {
		t.Errorf("Jana's addresses read as %+v", addresses)
	}

	taken := admin.api(http.MethodPost, "/contacts", map[string]any{"lastName": "Else", "email": "j.krueger@example.org"})
	if taken.Status != http.StatusConflict || errorCode(t, taken) != "contactEmailTaken" {
		t.Errorf("a contact taking Jana's other address was answered %d %s, want 409 contactEmailTaken",
			taken.Status, taken.Body)
	}

	var read person

	admin.must(admin.api(http.MethodGet, contactPath(jana.ID), nil), http.StatusOK).Data(t, &read)

	want := person{
		ID: jana.ID, Title: "Dr.", FirstName: "Jana", LastName: "Krüger", Name: "Jana Krüger",
		Mobile: "+49 170 1234567", Fax: "+49 40 7654321",
		Street: "Hafenstraße 12", PostalCode: "20459", City: "Hamburg", Country: "Germany",
	}
	if read != want {
		t.Errorf("the contact reads as %+v, want %+v", read, want)
	}

	var renamed person

	admin.must(admin.api(http.MethodPut, contactPath(jana.ID), map[string]any{"name": "Jana Maria Lindholm"}),
		http.StatusOK).Data(t, &renamed)

	if renamed.FirstName != "Jana Maria" || renamed.LastName != "Lindholm" || renamed.City != "Hamburg" {
		t.Errorf("a name sent whole left the contact as %+v", renamed)
	}

	status, fields := refusedFields(admin.api(http.MethodPost, "/contacts", map[string]any{"firstName": "Cher"}))
	if status != http.StatusBadRequest || !slices.Equal(fields, []string{"lastName"}) {
		t.Errorf("a contact without a last name was answered %d refusing %v, want 400 refusing lastName", status, fields)
	}
}
