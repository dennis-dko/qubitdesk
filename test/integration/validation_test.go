//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
)

// Validation is checked in several places already, one rule at a time and close
// to the rule. What none of those cover is the shape of the whole surface: that
// every endpoint which writes something refuses what it cannot use, and refuses
// it as the caller's mistake rather than as a server fault.
//
// The distinction is the point. A 400 tells the interface which field to mark
// and the caller what to change; a 500 tells them the application is broken, and
// a 201 tells them nothing at all while storing something nobody meant. So this
// walks the write endpoints with values a form should never have sent - and would
// not, which is exactly why the server has to be the one that says no.
//
// It is not a fuzz test. Every case here is a value somebody actually sends: an
// empty field, a pasted address with spaces, a negative number, a date typed the
// American way, an enum from an older version of the interface.

// badRequest is one call that must be refused.
type badRequest struct {
	what   string
	method string
	path   string
	body   any
}

// The statuses that count as a refusal the caller can act on. 422 is included
// because the framework answers a payload it cannot bind with one.
func refused(status int) bool {
	return status >= http.StatusBadRequest && status < http.StatusInternalServerError
}

// check runs the calls and reports the ones that were not refused, saying which
// way each failed - the two failures need different fixes.
func checkRefusals(t *testing.T, c *client, cases []badRequest) {
	t.Helper()

	for _, tc := range cases {
		response := c.api(tc.method, tc.path, tc.body)

		switch {
		case refused(response.Status):
			// Refused, and the caller is told which field. A refusal with no
			// message leaves the interface with nothing to show.
			if response.Message() == "" {
				t.Errorf("%s: refused with %d but said nothing", tc.what, response.Status)
			}
		case response.Status >= http.StatusInternalServerError:
			t.Errorf("%s: answered %d - the value reached something that could not handle it, "+
				"and the caller is told the application is broken rather than what to correct: %s",
				tc.what, response.Status, truncate(string(response.Body), 200))
		default:
			t.Errorf("%s: accepted with %d, storing something nobody meant: %s",
				tc.what, response.Status, truncate(string(response.Body), 200))
		}
	}
}

// tooLong is longer than any name, label or description is allowed to be.
var tooLong = strings.Repeat("x", 5000)

func TestCreatingAnAccountRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	checkRefusals(t, admin, []badRequest{
		{"an account with no name", http.MethodPost, "/users",
			map[string]any{"name": "", "email": "a@example.com", "role": "agent", "password": "a-password-1"}},
		{"an account with no address", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "", "role": "agent", "password": "a-password-1"}},
		{"an address that is not one", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "not-an-address", "role": "agent", "password": "a-password-1"}},
		{"an address with a space in it", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "a b@example.com", "role": "agent", "password": "a-password-1"}},
		{"a role nobody has", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "b@example.com", "role": "sorcerer", "password": "a-password-1"}},
		{"a password too short to be one", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "c@example.com", "role": "agent", "password": "x"}},
		{"a name longer than any column", http.MethodPost, "/users",
			map[string]any{"name": tooLong, "email": "d@example.com", "role": "agent", "password": "a-password-1"}},
	})
}

func TestChangingOwnSettingsRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	checkRefusals(t, worker, []badRequest{
		{"a new password too short to be one", http.MethodPut, "/me/password",
			map[string]any{"currentPassword": "a-much-better-password", "newPassword": "x"}},
		{"a language nobody speaks here", http.MethodPut, "/me/language",
			map[string]any{"language": "xx"}},
		{"a timezone that does not exist", http.MethodPut, "/me/timezone",
			map[string]any{"timezone": "Mars/Olympus_Mons"}},
		{"a token with no label", http.MethodPost, "/me/tokens",
			map[string]any{"name": ""}},
		{"a token label longer than any column", http.MethodPost, "/me/tokens",
			map[string]any{"name": tooLong}},
		{"a token that expires in the past", http.MethodPost, "/me/tokens",
			map[string]any{"name": "t", "expiresInDays": -5}},
	})
}

func TestAdministeringRolesRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	checkRefusals(t, admin, []badRequest{
		{"a role with no name", http.MethodPost, "/roles",
			map[string]any{"name": "", "permissions": []string{}}},
		{"a permission the server does not enforce", http.MethodPost, "/roles",
			map[string]any{"name": "auditor", "permissions": []string{"everything:always"}}},
		{"a name longer than any column", http.MethodPost, "/roles",
			map[string]any{"name": tooLong, "permissions": []string{}}},
	})
}

// The settings that decide where the data lives and who may sign in. These are
// the ones where a value that is merely stored, rather than refused, is only
// discovered at the next start - which is the worst moment to discover it.
func TestAdministeringTheInstanceRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	checkRefusals(t, admin, []badRequest{
		{"a database dialect nobody has", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "oracle", "name": "qubitdesk"}},
		{"a SQLite connection with no file", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "sqlite", "name": ""}},
		{"a PostgreSQL connection with no host", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "postgres", "name": "qubitdesk", "user": "qubitdesk"}},
		{"a database port that is a word", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "postgres", "name": "qubitdesk", "host": "db", "user": "u", "port": "prod"}},
		{"a directory enabled with no host", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 389, "defaultRole": "agent"}},
		{"a user filter with nothing to substitute", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=fixed)", "port": 389, "defaultRole": "agent"}},
		{"a directory port outside the range", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 70000, "defaultRole": "agent"}},
		{"a default role nobody has", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 389, "defaultRole": "sorcerer"}},
		{"an instance timezone that does not exist", http.MethodPut, "/settings/timezone",
			map[string]any{"timezone": "Mars/Olympus_Mons"}},

		// The labelling. Each of these carries a maxlength in the form and the
		// endpoint took whatever it was sent, so the limit applied to whoever used
		// the screen and to nobody else - and the title and the banner are in the
		// one response this application hands out before there is a session.
		{"a title longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": tooLong}},
		{"a banner longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "banner": tooLong}},
		{"a footer longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "footerText": tooLong}},
		{"a legal notice longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "legalNotice": tooLong}},
		{"a company name longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "companyName": tooLong}},
		// Bounded nowhere until it was: an address of any length was stored and
		// handed to every screen's footer.
		{"a company address longer than the form allows", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "companyUrl": "https://" + tooLong}},
	})

	// And what the form does allow is stored, so the limits are the form's rather
	// than something stricter nobody can reach.
	admin.must(admin.api(http.MethodPut, "/settings/branding", map[string]any{
		"title":       strings.Repeat("t", 80),
		"banner":      strings.Repeat("b", 300),
		"footerText":  strings.Repeat("f", 200),
		"legalNotice": strings.Repeat("l", 200),
		"companyName": strings.Repeat("c", 120),
		"companyUrl":  "https://" + strings.Repeat("u", 2000-len("https://")),
	}), http.StatusOK)
}
