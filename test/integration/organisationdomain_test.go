//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// An organisation names its mail domains over HTTP on every database: kept
// lower-cased and in their ASCII form, each one organisation's alone - the
// refusal saying whose - and a contact added without an organisation belongs
// to the one its address is at, while one added saying none belongs nowhere.
func TestAnOrganisationsDomainsFindItsContactsOverHTTP(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var acme struct {
		ID      uint     `json:"id"`
		Domains []string `json:"domains"`
	}

	admin.must(admin.api(http.MethodPost, "/organisations", map[string]any{
		"name": "Acme", "domains": []string{"Example.COM", "*.example.com", "müller.de"},
	}), http.StatusCreated).Data(t, &acme)

	if want := []string{"*.example.com", "example.com", "xn--mller-kva.de"}; !slices.Equal(acme.Domains, want) {
		t.Errorf("Acme's domains read %q, want %q", acme.Domains, want)
	}

	taken := admin.api(http.MethodPost, "/organisations", map[string]any{
		"name": "Globex", "domains": []string{"globex.example", "example.com"},
	})
	if taken.Status != http.StatusConflict || codeOf(taken) != "organisationDomainTaken" ||
		!slices.Equal(refusalValues(taken), []any{"example.com", "Acme"}) {
		t.Errorf("a second organisation naming example.com was answered %d %s", taken.Status, taken.Body)
	}

	if invalid := admin.api(http.MethodPost, "/organisations", map[string]any{
		"name": "Globex", "domains": []string{"*.com"},
	}); invalid.Status != http.StatusBadRequest {
		t.Errorf("a domain taking a whole top-level domain was answered %d, want 400", invalid.Status)
	}

	for address, wantAcme := range map[string]bool{
		"ann@example.com":      true,
		"bob@mail.example.com": true,
		"cy@example.org":       false,
	} {
		var contact contactResponse

		admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{"name": address, "email": address}),
			http.StatusCreated).Data(t, &contact)

		if got := contact.OrganisationID != nil && *contact.OrganisationID == acme.ID; got != wantAcme {
			t.Errorf("%s was given the organisation %v, want Acme: %v", address, contact.OrganisationID, wantAcme)
		}
	}

	var none contactResponse

	admin.must(admin.api(http.MethodPost, "/contacts", map[string]any{
		"name": "Di", "email": "di@example.com", "clearOrganisation": true,
	}), http.StatusCreated).Data(t, &none)

	if none.OrganisationID != nil {
		t.Errorf("a contact added saying no organisation was given %d", *none.OrganisationID)
	}

	var kept struct {
		Domains []string `json:"domains"`
	}

	admin.must(admin.api(http.MethodPut, organisationPath(acme.ID), map[string]any{"name": "Acme Ltd"}),
		http.StatusOK).Data(t, &kept)

	if !slices.Equal(kept.Domains, acme.Domains) {
		t.Errorf("a change saying nothing of the domains left %q", kept.Domains)
	}
}
