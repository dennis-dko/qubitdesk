//go:build integration

package integration

import (
	"net/http"
	"slices"
	"testing"
)

// heldRoles is an account as far as its roles go.
type heldRoles struct {
	ID    uint     `json:"id"`
	Role  string   `json:"role"`
	Roles []string `json:"roles"`
}

// An account holds every role the API gives it, through the whole stack on
// every database: made with two, each named in the answer and the main one
// first; given them the other way round by the role route; corrected to one by
// the account's own route; and refused an empty list, because an account holds
// a role.
func TestAnAccountHoldsEveryRoleTheAPIGivesIt(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	var made heldRoles

	admin.must(admin.api(http.MethodPost, "/users", map[string]any{
		"name": "Bea", "email": "bea@example.com", "roles": []string{"Ticket Agent", "Superuser"}, "password": "bea-password-1",
	}), http.StatusCreated).Data(t, &made)

	if made.Role != "Ticket Agent" || !slices.Equal(made.Roles, []string{"Ticket Agent", "Superuser"}) {
		t.Errorf("made holding %v with %q as its main role; want Ticket Agent first, then Superuser", made.Roles, made.Role)
	}

	var turned heldRoles

	admin.must(admin.api(http.MethodPut, path("/users/", made.ID, "/role"), map[string]any{
		"roles": []string{"Superuser", "Ticket Agent"},
	}), http.StatusOK).Data(t, &turned)

	if turned.Role != "Superuser" || !slices.Equal(turned.Roles, []string{"Superuser", "Ticket Agent"}) {
		t.Errorf("given Superuser and Ticket Agent, the account holds %v with %q as its main role", turned.Roles, turned.Role)
	}

	admin.must(admin.api(http.MethodPut, path("/users/", made.ID), map[string]any{"roles": []string{"Ticket Agent"}}),
		http.StatusOK)

	if refused := admin.api(http.MethodPut, path("/users/", made.ID), map[string]any{"roles": []string{}}); refused.Status != http.StatusBadRequest {
		t.Errorf("an empty list of roles was answered %d %s, want 400", refused.Status, refused.Body)
	}

	var read heldRoles

	admin.must(admin.api(http.MethodGet, path("/users/", made.ID), nil), http.StatusOK).Data(t, &read)

	if read.Role != "Ticket Agent" || !slices.Equal(read.Roles, []string{"Ticket Agent"}) {
		t.Errorf("corrected to Ticket Agent, the account reads back holding %v with %q as its main role",
			read.Roles, read.Role)
	}
}
