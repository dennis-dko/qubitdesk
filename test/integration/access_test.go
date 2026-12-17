//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// accessOf is the access and the lock's last day an account answer carries.
func accessOf(t *testing.T, r response) (string, string) {
	t.Helper()

	var account struct {
		Access      string `json:"access"`
		LockedUntil string `json:"lockedUntil"`
	}

	r.Data(t, &account)

	return account.Access, account.LockedUntil
}

// codeOf is the code a refusal carries.
func codeOf(r response) string {
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}

	_ = json.Unmarshal(r.Body, &envelope)

	return envelope.Error.Code
}

// refusalValues is the values a refusal carries.
func refusalValues(r response) []any {
	var envelope struct {
		Error struct {
			Values []any `json:"values"`
		} `json:"error"`
	}

	_ = json.Unmarshal(r.Body, &envelope)

	return envelope.Error.Values
}

// An administrator takes an account out of use and puts it back, and everything
// the account had stops and starts with it: its open session, its personal
// token, its password - which is told how the account stands, where a wrong one
// is told nothing - and the administration log records each change.
//
// The maintainer's choice on 2026-12-06, so that somebody can be kept out
// without erasing the account and releasing the tickets it held.
func TestAnAccountTakenOutOfUseKeepsNobodyInAndComesBack(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	worker := a.signInAsAgent(admin, "Wera", "wera@example.com")

	var me struct {
		User userResponse `json:"user"`
	}

	worker.must(worker.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &me)

	var token struct {
		Secret string `json:"secret"`
	}

	worker.must(worker.api(http.MethodPost, "/me/tokens", map[string]any{"name": "ci", "expiresInDays": 0}),
		http.StatusCreated, http.StatusOK).Data(t, &token)

	byToken := func() int {
		req := rawRequest(t, http.MethodGet, a.BaseURL()+"/api/v1/tickets", "")
		req.Header.Set("Authorization", "Bearer "+token.Secret)

		return sendPlain(t, req).Status
	}

	access := path("/users/", me.User.ID) + "/access"

	if got, _ := accessOf(t, admin.must(admin.api(http.MethodPut, access,
		map[string]any{"access": "deactivated"}), http.StatusOK)); got != "deactivated" {
		t.Errorf("the account answers access %q after deactivating it", got)
	}

	if status := worker.api(http.MethodGet, "/me", nil).Status; status != http.StatusUnauthorized {
		t.Errorf("the deactivated account's open session answered %d, want 401", status)
	}

	if status := byToken(); status != http.StatusUnauthorized {
		t.Errorf("the deactivated account's token answered %d, want 401", status)
	}

	signIn := func(password string) response {
		return a.newClient().api(http.MethodPost, "/auth/login",
			map[string]string{"email": "wera@example.com", "password": password})
	}

	if r := signIn("another-password-1"); codeOf(r) != "accountDeactivated" {
		t.Errorf("signing in to the deactivated account with its password answered %d %s, want accountDeactivated",
			r.Status, r.Body)
	}

	// A wrong password learns what every wrong password learns, and nothing of
	// how the account stands.
	if r := signIn("not-the-password-at-all"); r.Status != http.StatusUnauthorized || codeOf(r) != "unauthenticated" {
		t.Errorf("a wrong password for the deactivated account answered %d %s, want 401 unauthenticated",
			r.Status, r.Body)
	}

	lastDay := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)

	got, until := accessOf(t, admin.must(admin.api(http.MethodPut, access,
		map[string]any{"access": "locked", "until": lastDay}), http.StatusOK))
	if got != "locked" || until != lastDay {
		t.Errorf("the account answers access %q until %q after locking it until %s", got, until, lastDay)
	}

	if r := signIn("another-password-1"); codeOf(r) != "accountLocked" ||
		len(refusalValues(r)) != 1 || refusalValues(r)[0] != lastDay {
		t.Errorf("signing in to the locked account answered %d %s, want accountLocked to %s", r.Status, r.Body, lastDay)
	}

	// Neither the built-in administrator nor one's own account.
	chief := a.signInAsGrantedAdministrator(admin, "Chief", "chief@example.com")

	var chiefSelf, builtIn struct {
		User userResponse `json:"user"`
	}

	chief.must(chief.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &chiefSelf)
	admin.must(admin.api(http.MethodGet, "/me", nil), http.StatusOK).Data(t, &builtIn)

	for _, c := range []struct {
		name string
		id   uint
		code string
	}{
		{"the built-in administrator", builtIn.User.ID, "cannotDeactivateBuiltInAdmin"},
		{"one's own account", chiefSelf.User.ID, "cannotDeactivateOwnAccount"},
	} {
		r := chief.api(http.MethodPut, path("/users/", c.id)+"/access", map[string]any{"access": "deactivated"})
		if r.Status != http.StatusConflict || codeOf(r) != c.code {
			t.Errorf("taking %s out of use answered %d %s, want 409 %s", c.name, r.Status, r.Body, c.code)
		}
	}

	if got, _ := accessOf(t, admin.must(admin.api(http.MethodPut, access,
		map[string]any{"access": "active"}), http.StatusOK)); got != "active" {
		t.Errorf("the account answers access %q after activating it again", got)
	}

	if r := signIn("another-password-1"); r.Status != http.StatusOK && r.Status != http.StatusCreated {
		t.Errorf("the account active again could not sign in: %d %s", r.Status, r.Body)
	}

	if status := byToken(); status != http.StatusOK {
		t.Errorf("the token of the account active again answered %d, want 200", status)
	}

	var changes struct {
		Entries []struct {
			Action string `json:"action"`
			Detail string `json:"detail"`
			Target *struct {
				ID uint `json:"id"`
			} `json:"target"`
		} `json:"entries"`
	}

	admin.must(admin.api(http.MethodGet, "/admin/changes", nil), http.StatusOK).Data(t, &changes)

	recorded := map[string]bool{}

	for _, entry := range changes.Entries {
		if entry.Action == "user.access" && entry.Target != nil && entry.Target.ID == me.User.ID {
			recorded[entry.Detail] = true
		}
	}

	for _, want := range []string{"deactivated", "locked", "active"} {
		if !recorded[want] {
			t.Errorf("the administration log does not record setting the account to %s: %v", want, recorded)
		}
	}
}
