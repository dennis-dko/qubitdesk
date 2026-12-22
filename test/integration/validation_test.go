//go:build integration

package integration

import (
	"net/http"
	"slices"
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

// badRequest is one call that must be refused, and what the refusal has to name:
// the field that is wrong, or the code of a refusal about the whole. Refused is
// not enough. Three cases about the directory's connection named a role that has
// not existed since the shipped roles were renamed, and went on passing because
// the role was refused rather than what they were about.
type badRequest struct {
	what   string
	about  string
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

			if said := refusalOf(t, response); said.Code != tc.about && !slices.Contains(said.Param, tc.about) {
				t.Errorf("%s: refused for %q about %v, want it about %q", tc.what, said.Code, said.Param, tc.about)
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
		{"an account with no name", "name", http.MethodPost, "/users",
			map[string]any{"name": "", "email": "a@example.com", "password": "a-password-1"}},
		{"an account with no address", "email", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "", "password": "a-password-1"}},
		{"an address that is not one", "email", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "not-an-address", "password": "a-password-1"}},
		{"an address with a space in it", "email", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "a b@example.com", "password": "a-password-1"}},
		{"a role nobody has", "role", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "b@example.com", "role": "sorcerer", "password": "a-password-1"}},
		{"a password too short to be one", "passwordTooShort", http.MethodPost, "/users",
			map[string]any{"name": "A", "email": "c@example.com", "password": "x"}},
		{"a name longer than any column", "name", http.MethodPost, "/users",
			map[string]any{"name": tooLong, "email": "d@example.com", "password": "a-password-1"}},
	})
}

func TestChangingOwnSettingsRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	_, _, worker := startWithWorker(t)

	checkRefusals(t, worker, []badRequest{
		{"a new password too short to be one", "passwordTooShort", http.MethodPut, "/me/password",
			map[string]any{"currentPassword": "another-password-1", "newPassword": "x"}},
		{"a language nobody speaks here", "language", http.MethodPut, "/me/language",
			map[string]any{"language": "xx"}},
		{"a timezone that does not exist", "timezone", http.MethodPut, "/me/timezone",
			map[string]any{"timezone": "Mars/Olympus_Mons"}},
		{"a token with no label", "name", http.MethodPost, "/me/tokens",
			map[string]any{"name": ""}},
		{"a token label longer than any column", "name", http.MethodPost, "/me/tokens",
			map[string]any{"name": tooLong}},
		{"a token that expires in the past", "expiresInDays", http.MethodPost, "/me/tokens",
			map[string]any{"name": "t", "expiresInDays": -5}},
	})
}

func TestAdministeringRolesRefusesWhatCannotBeStored(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	checkRefusals(t, admin, []badRequest{
		{"a role with no name", "name", http.MethodPost, "/roles",
			map[string]any{"name": "", "permissions": []string{}}},
		{"a permission the server does not enforce", "unknownPermissions", http.MethodPost, "/roles",
			map[string]any{"name": "auditor", "permissions": []string{"everything:always"}}},
		{"a name longer than any column", "name", http.MethodPost, "/roles",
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
		{"a database dialect nobody has", "unsupportedDialect", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "oracle", "name": "qubitdesk"}},
		{"a SQLite connection with no file", "name", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "sqlite", "name": ""}},
		{"a PostgreSQL connection with no host", "host", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "postgres", "name": "qubitdesk", "user": "qubitdesk"}},
		{"a database port that is a word", "port", http.MethodPut, "/settings/datasource",
			map[string]any{"dialect": "postgres", "name": "qubitdesk", "host": "db", "user": "u", "port": "prod"}},
		{"a directory enabled with no host", "host", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 389, "defaultRole": "Ticket Agent"}},
		{"a user filter with nothing to substitute", "userFilter", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=fixed)", "port": 389, "defaultRole": "Ticket Agent"}},
		{"a directory port outside the range", "port", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 70000, "defaultRole": "Ticket Agent"}},
		{"a default role nobody has", "defaultRole", http.MethodPut, "/settings/ldap",
			map[string]any{"enabled": true, "host": "ldap", "baseDn": "dc=example,dc=com",
				"userFilter": "(uid=%s)", "port": 389, "defaultRole": "sorcerer"}},
		{"an instance timezone that does not exist", "timezone", http.MethodPut, "/settings/timezone",
			map[string]any{"timezone": "Mars/Olympus_Mons"}},

		// The labelling. Each of these carries a maxlength in the form and the
		// endpoint took whatever it was sent, so the limit applied to whoever used
		// the screen and to nobody else - and the title and the banner are in the
		// one response this application hands out before there is a session.
		{"a title longer than the form allows", "title", http.MethodPut, "/settings/branding",
			map[string]any{"title": tooLong}},
		{"a banner longer than the form allows", "banner", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "banner": tooLong}},
		{"a footer longer than the form allows", "footerText", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "footerText": tooLong}},
		{"a legal notice longer than the form allows", "legalNotice", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "legalNotice": tooLong}},
		{"a company name longer than the form allows", "companyName", http.MethodPut, "/settings/branding",
			map[string]any{"title": "Fine", "companyName": tooLong}},
		// Bounded nowhere until it was: an address of any length was stored and
		// handed to every screen's footer.
		{"a company address longer than the form allows", "companyUrl", http.MethodPut, "/settings/branding",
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
