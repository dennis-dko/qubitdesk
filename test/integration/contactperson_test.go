//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// A contact is kept as a person over HTTP: a title, a first and a last name, the
// telephones and the address, read back as sent with the name a listing sorts by
// joined from the two parts. A name sent whole, as an older caller sends it, is
// divided at its last space; a contact without a last name is refused by the
// field it was sent in.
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
	}), http.StatusCreated).Data(t, &jana)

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
