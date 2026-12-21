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
		"name": "Bea", "email": "bea@example.com", "roles": []string{"agent", "admin"}, "password": "bea-password-1",
	}), http.StatusCreated).Data(t, &made)

	if made.Role != "agent" || !slices.Equal(made.Roles, []string{"agent", "admin"}) {
		t.Errorf("made holding %v with %q as its main role; want agent first, then admin", made.Roles, made.Role)
	}

	var turned heldRoles

	admin.must(admin.api(http.MethodPut, path("/users/", made.ID, "/role"), map[string]any{
		"roles": []string{"admin", "agent"},
	}), http.StatusOK).Data(t, &turned)

	if turned.Role != "admin" || !slices.Equal(turned.Roles, []string{"admin", "agent"}) {
		t.Errorf("given admin and agent, the account holds %v with %q as its main role", turned.Roles, turned.Role)
	}

	admin.must(admin.api(http.MethodPut, path("/users/", made.ID), map[string]any{"roles": []string{"agent"}}),
		http.StatusOK)

	if refused := admin.api(http.MethodPut, path("/users/", made.ID), map[string]any{"roles": []string{}}); refused.Status != http.StatusBadRequest {
		t.Errorf("an empty list of roles was answered %d %s, want 400", refused.Status, refused.Body)
	}

	var read heldRoles

	admin.must(admin.api(http.MethodGet, path("/users/", made.ID), nil), http.StatusOK).Data(t, &read)

	if read.Role != "agent" || !slices.Equal(read.Roles, []string{"agent"}) {
		t.Errorf("corrected to the agent role, the account reads back holding %v with %q as its main role",
			read.Roles, read.Role)
	}
}
