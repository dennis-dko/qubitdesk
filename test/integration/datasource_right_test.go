//go:build integration

package integration

import (
	"fmt"
	"maps"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/dennis-dko/qubitdesk/test/harness"
)

// An account that may not create tables is refused where its connection is chosen, on the
// settings card as in the installer, on the test as on the save.
//
// Every start makes GoFr's own table if it is not there, and PostgreSQL asks for the right
// even where it is. Since version 15 only a database's owner has it as shipped, so an account
// given its database and nothing more connected, passed every check, and ended the next start
// - with no screen left to put it right on. Given the right, the same account is taken.
//
// PostgreSQL alone: SQLite knows no accounts, and MySQL has no question that counts what a
// role gives, so there the start is what says it.
func TestAnAccountThatMayNotCreateTablesIsRefused(t *testing.T) {
	t.Parallel()

	if !strings.HasPrefix(os.Getenv(harness.DSNEnv), "postgres") {
		t.Skip("an account that may connect and not create is PostgreSQL's; needs QUBITDESK_TEST_DSN on a PostgreSQL server")
	}

	database := harness.AnotherDatabase(t)
	account := fmt.Sprintf("%v_guest", database.Card["name"])

	holding(t, database.DB, fmt.Sprintf("CREATE ROLE %q LOGIN PASSWORD 'an-invented-password'", account))
	t.Cleanup(func() {
		holding(t, database.DB, fmt.Sprintf("DROP OWNED BY %q", account), fmt.Sprintf("DROP ROLE %q", account))
	})

	card := maps.Clone(database.Card)
	card["user"], card["password"] = account, "an-invented-password"

	admin := start(t).signInAsAdmin("a-much-better-password")
	installer := openInstaller(t)

	for _, path := range []string{"/install/test", "/install/save"} {
		status, body := installer.post(path, installer.token, card)

		if code, _ := body["code"].(string); status != http.StatusBadRequest || code != "datasourceMayNotCreate" {
			t.Errorf("%s answered %d %v, want it refused as datasourceMayNotCreate", path, status, body)
		}
	}

	if saved := admin.api(http.MethodPut, "/settings/datasource", confirmed(card)); saved.Status != http.StatusConflict ||
		refusalOf(t, saved).Code != "datasourceMayNotCreate" {
		t.Errorf("saving it on the settings card answered %d: %s", saved.Status, saved.Body)
	}

	holding(t, database.DB, fmt.Sprintf("GRANT CREATE ON SCHEMA public TO %q", account))

	if status, body := installer.post("/install/test", installer.token, card); status != http.StatusOK || body["contents"] != "empty" {
		t.Errorf("given the right, the account is answered with %d %v", status, body)
	}

	var made int
	if err := database.DB.QueryRow("SELECT COUNT(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&made); err != nil || made != 0 {
		t.Errorf("a connection that was only tried left %d tables behind (%v)", made, err)
	}
}
