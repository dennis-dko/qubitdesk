//go:build integration

package integration

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/smtptest"
)

// The server mail goes out through is set up and tried over HTTP by whoever
// may set communication up: its password is never handed out and is kept when
// the card is saved without one, trying it signs in and sends nothing, a wrong
// password and the clear on another machine are refused, and nobody else may
// read it or touch it.
func TestTheOutgoingServerIsSetUpAndTriedOverHTTP(t *testing.T) {
	t.Parallel()

	smtp := smtptest.Start(t, "desk@example.com", "desk-password")

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")
	agent := a.signInAsAgent(admin, "Wera", "wera@example.com")

	var none map[string]any

	admin.must(admin.api(http.MethodGet, "/mail-server", nil), http.StatusOK).Data(t, &none)

	if none["host"] != "" || none["passwordSet"] != false {
		t.Errorf("a new installation's outgoing server reads %v; want no host and no password", none)
	}

	body := map[string]any{
		"host": "127.0.0.1", "port": smtp.Port, "security": "none", "username": "desk@example.com",
		"password": "desk-password", "from": "desk@example.com",
	}
	with := func(key string, value any) map[string]any {
		changed := maps.Clone(body)
		changed[key] = value

		return changed
	}

	var kept map[string]any

	admin.must(admin.api(http.MethodPut, "/mail-server", body), http.StatusOK).Data(t, &kept)

	if _, handedOut := kept["password"]; handedOut || kept["passwordSet"] != true || kept["from"] != "desk@example.com" {
		t.Errorf("the outgoing server reads back as %v; want no password, one kept, and its address", kept)
	}

	admin.must(admin.api(http.MethodPut, "/mail-server", with("password", "")), http.StatusOK).Data(t, &kept)

	if kept["passwordSet"] != true {
		t.Errorf("saved without a password, the outgoing server reads %v; want the stored one kept", kept)
	}

	read := admin.must(admin.api(http.MethodGet, "/mail-server", nil), http.StatusOK)
	if strings.Contains(string(read.Body), "desk-password") {
		t.Errorf("the outgoing server hands out its password: %s", read.Body)
	}

	var checked struct {
		Checked bool `json:"checked"`
	}

	// GoFr answers a POST with 201, a try that keeps nothing included; with no
	// password typed, the stored one is tried.
	admin.must(admin.api(http.MethodPost, "/mail-server/check", with("password", "")),
		http.StatusCreated, http.StatusOK).Data(t, &checked)

	if !checked.Checked {
		t.Error("trying the outgoing server did not say it was signed in to")
	}

	if sent := smtp.Received(); len(sent) != 0 {
		t.Errorf("trying the outgoing server sent %d messages, want none", len(sent))
	}

	for name, tc := range map[string]struct {
		body map[string]any
		code string
	}{
		"a wrong password":             {with("password", "guessed"), "mailSignInRefused"},
		"the clear on another machine": {with("host", "smtp.example.com"), "mailPlainNotLocal"},
	} {
		got := admin.api(http.MethodPost, "/mail-server/check", tc.body)
		if got.Status != http.StatusBadRequest || errorCode(t, got) != tc.code {
			t.Errorf("trying %s answered %d %s, want 400 %s", name, got.Status, got.Body, tc.code)
		}
	}

	for method, route := range map[string]string{
		http.MethodGet: "/mail-server", http.MethodPut: "/mail-server",
	} {
		if got := agent.api(method, route, body); got.Status != http.StatusForbidden {
			t.Errorf("an agent's %s %s answered %d, want 403", method, route, got.Status)
		}
	}
}
