//go:build integration

package integration

import (
	"net/http"
	"testing"
)

// The settings card refuses a connection the driver would read otherwise than
// it was typed, on save as on test, and writes nothing for the next start.
//
// Since GoFr v1.65.0 a value is quoted on its way into the connection string,
// unless it already reads as quoted or escaped: such a value GoFr passes on as it
// is, so that a .env written for the versions that quoted nothing keeps
// connecting, and PostgreSQL reads it without the quotes. Typed on the card, the
// quotes are part of the password, and the server would be sent another one.
func TestTheSettingsCardRefusesAConnectionTheDriverWouldReadOtherwise(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	// Nothing listens on port 1, so a probe let through would fail at once.
	connection := map[string]any{
		"dialect": "postgres", "name": "qubitdesk", "host": "127.0.0.1", "port": "1",
		"user": "qubitdesk", "password": "'secret'", "sslMode": "disable",
	}

	saved := admin.api(http.MethodPut, "/settings/datasource", connection)

	if got := refusalOf(t, saved); saved.Status != http.StatusBadRequest || got.Code != "postgresMisread" {
		t.Errorf("saving answered %d %q, want %d postgresMisread: %s",
			saved.Status, got.Code, http.StatusBadRequest, saved.Body)
	}

	var probed struct {
		OK    bool    `json:"ok"`
		Error refusal `json:"error"`
	}

	admin.must(admin.api(http.MethodPost, "/settings/datasource/test", connection),
		http.StatusOK, http.StatusCreated).Data(t, &probed)

	if probed.OK || probed.Error.Code != "postgresMisread" {
		t.Errorf("testing answered ok=%v %q, want the refusal postgresMisread: %s",
			probed.OK, probed.Error.Code, probed.Error.Message)
	}

	var shown struct {
		Stored bool `json:"stored"`
	}

	admin.must(admin.api(http.MethodGet, "/settings/datasource", nil), http.StatusOK).Data(t, &shown)

	if shown.Stored {
		t.Error("the refused connection was written for the next start to open")
	}
}

// The settings card names an SSL mode PostgreSQL's driver does not take, on save
// as on test, rather than blaming the user, the password or the database's name.
//
// The field is free text, and "Require" was answered with the sentence about
// quotes and backslashes, because the mode failed only when the whole connection
// string was read back. On save the refusal was a generic one besides, whatever
// it named.
func TestTheSettingsCardNamesAnSSLModePostgreSQLDoesNotKnow(t *testing.T) {
	t.Parallel()

	a := start(t)
	admin := a.signInAsAdmin("a-much-better-password")

	connection := map[string]any{
		"dialect": "postgres", "name": "qubitdesk", "host": "127.0.0.1", "port": "1",
		"user": "qubitdesk", "password": "secret", "sslMode": "Require",
	}

	saved := admin.api(http.MethodPut, "/settings/datasource", connection)

	if got := refusalOf(t, saved); saved.Status != http.StatusBadRequest || got.Code != "unsupportedSSLMode" {
		t.Errorf("saving answered %d %q, want %d unsupportedSSLMode: %s",
			saved.Status, got.Code, http.StatusBadRequest, saved.Body)
	}

	var probed struct {
		OK    bool    `json:"ok"`
		Error refusal `json:"error"`
	}

	admin.must(admin.api(http.MethodPost, "/settings/datasource/test", connection),
		http.StatusOK, http.StatusCreated).Data(t, &probed)

	if probed.OK || probed.Error.Code != "unsupportedSSLMode" {
		t.Errorf("testing answered ok=%v %q, want the refusal unsupportedSSLMode: %s",
			probed.OK, probed.Error.Code, probed.Error.Message)
	}
}
